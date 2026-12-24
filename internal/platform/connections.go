package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// Sockets, addresses the administrator sets, and people's credentials
// (docs/platform-apps.md "leafen_socket"): as a page plugin's, by the same
// boundary (internal/outbound). A worker opens a TCP or TLS address its
// manifest lists in network.sockets; one each server has its own of — a mail
// server — it names {{setting:KEY}}, which opens once the administrator set
// it in Server admin › Apps. A credential — a mail account's user name and
// password — a person types into a window Leafen draws outside the app's
// screen, once the administrator lets people give the app theirs; Leafen
// seals it, fills {{credential:KEY.FIELD}} where the worker writes it to an
// entry that names it in a run for that person, and masks its secret fields
// in what comes back. The app never sees one.

const (
	maxSocketEntries   = 20
	credentialFieldMax = 4
	// credentialUseEvery is how often a credential's last use is kept.
	credentialUseEvery = time.Minute
)

var (
	errCredentialsOff     = errors.New("the administrator hasn't let people give this app credentials")
	errCredentialNotGiven = errors.New("the person hasn't given this credential")
)

// socketEntry is a TCP or TLS address the worker opens through Leafen; a
// host {{setting:KEY}} is the address the administrator sets.
type socketEntry struct {
	Host           string   `json:"host"`
	Port           int      `json:"port,omitzero"`
	TLS            bool     `json:"tls"`
	PrivateNetwork bool     `json:"privateNetwork,omitzero"`
	Credentials    []string `json:"credentials,omitempty"`
	// Login has Leafen log in with one of them before the app has the socket (socketLogins).
	Login string `json:"login,omitempty"`
}

// settingPart is an address the administrator sets: a host and port a socket
// names, or a site's a relay entry does (settingAddress, settingURL).
type settingPart struct {
	Key  string            `json:"key"`
	Type string            `json:"type"`
	Name map[string]string `json:"name"`
	Help map[string]string `json:"help,omitempty"`
	// DefaultPort is the port an address without one uses.
	DefaultPort int `json:"defaultPort,omitzero"`
}

// credentialPart is what an app asks each person to give it, field by
// field; a secret field is masked wherever it comes back.
type credentialPart struct {
	Key  string            `json:"key"`
	Name map[string]string `json:"name"`
	Help map[string]string `json:"help,omitempty"`
	// Owner is ownerApp for one the administrator gives, once for the app.
	Owner  string            `json:"owner,omitempty"`
	Fields []credentialField `json:"fields"`
}

// credentialField is one of the values a credential is given by.
type credentialField struct {
	Key    string            `json:"key"`
	Name   map[string]string `json:"name"`
	Secret bool              `json:"secret,omitempty"`
}

// checkConnections holds sockets, settings and credentials to the rules a
// page plugin's meet, in the same words.
func (manifest Manifest) checkConnections() error {
	problems := []string{}
	add := func(format string, values ...any) { problems = append(problems, fmt.Sprintf(format, values...)) }
	settings := map[string]settingPart{}
	for _, setting := range manifest.Settings {
		if !seatKeyPattern.MatchString(setting.Key) || settings[setting.Key].Key != "" {
			add("settings key %q is invalid or repeated", setting.Key)
		}
		if problem := setting.checkType(); problem != "" {
			add("%s", problem)
		}
		if checkNames("settings "+setting.Key, setting.Name) != nil {
			add("settings %q needs a name", setting.Key)
		}
		settings[setting.Key] = setting
	}
	credentials := map[string]bool{}
	for _, credential := range manifest.Credentials {
		if !seatKeyPattern.MatchString(credential.Key) || credentials[credential.Key] {
			add("credentials key %q is invalid or repeated", credential.Key)
		}
		credentials[credential.Key] = true
		if checkNames("credentials "+credential.Key, credential.Name) != nil {
			add("credentials %q needs a name", credential.Key)
		}
		if len(credential.Fields) == 0 || len(credential.Fields) > credentialFieldMax {
			add("credentials %q has 1-%d fields", credential.Key, credentialFieldMax)
		}
		fields := map[string]bool{}
		for _, field := range credential.Fields {
			if !seatKeyPattern.MatchString(field.Key) || fields[field.Key] || checkNames("credentials field", field.Name) != nil {
				add("credentials %q field %q is invalid, repeated or unnamed", credential.Key, field.Key)
			}
			fields[field.Key] = true
		}
	}
	carries := func(where string, names []string) {
		for _, name := range names {
			if !credentials[name] {
				add("%s carries credential %q, which credentials doesn't declare", where, name)
			}
		}
	}
	if manifest.Network != nil {
		if len(manifest.Network.Sockets) > maxSocketEntries {
			add("network.sockets may list at most %d addresses", maxSocketEntries)
		}
		for _, socket := range manifest.Network.Sockets {
			problems = append(problems, outbound.CheckSocket(socket.Host, socket.Port)...)
			if key, named := outbound.SettingName(socket.Host); named {
				if settings[key].Key == "" {
					add("network.sockets names setting %q, which settings doesn't declare", key)
				}
				if socket.Port != 0 {
					add("network.sockets with {{setting:%s}} takes its port from the setting; leave port out", key)
				}
			}
			carries("network.sockets "+socket.Host, socket.Credentials)
		}
		for _, relay := range manifest.Network.Relay {
			carries("network.relay "+relay.URL, relay.Credentials)
		}
	}
	if len(problems) > 0 {
		return errors.New(problems[0])
	}
	return nil
}

// socketEntries are the app's sockets as a run opens them: one naming a
// setting at the address the administrator set, or marked unset.
func (service *Service) socketEntries(ctx context.Context, app *installed) []outbound.SocketEntry {
	if app.manifest.Network == nil || len(app.manifest.Network.Sockets) == 0 {
		return nil
	}
	values, _ := service.settingValues(ctx, app.manifest.ID)
	entries := []outbound.SocketEntry{}
	for _, socket := range app.manifest.Network.Sockets {
		entry := outbound.SocketEntry{Host: socket.Host, Port: socket.Port, TLS: socket.TLS, PrivateNetwork: socket.PrivateNetwork,
			Credentials: socket.Credentials, Login: socket.Login}
		if key, named := outbound.SettingName(socket.Host); named {
			entry.Setting = key
			setting := app.manifest.setting(key)
			if host, port, err := outbound.ParseSettingAddress(values[key], setting.DefaultPort); err == nil {
				entry.Host, entry.Port = host, port
			} else {
				entry.Host, entry.Port, entry.Unset = "", 0, true
			}
		}
		entries = append(entries, entry)
	}
	return entries
}

func (manifest Manifest) setting(key string) settingPart {
	for _, setting := range manifest.Settings {
		if setting.Key == key {
			return setting
		}
	}
	return settingPart{}
}

// given are the credentials it asks each person for, those of the app's own left out.
func (manifest Manifest) given() []credentialPart {
	return slices.DeleteFunc(slices.Clone(manifest.Credentials), func(each credentialPart) bool { return each.Owner == ownerApp })
}

// asksPerson is a credential among those, false for one it doesn't ask a person for.
func (manifest Manifest) asksPerson(key string) (credentialPart, bool) {
	credential, declared := manifest.credential(key)
	return credential, declared && credential.Owner != ownerApp
}

func (manifest Manifest) credential(key string) (credentialPart, bool) {
	for _, credential := range manifest.Credentials {
		if credential.Key == key {
			return credential, true
		}
	}
	return credentialPart{}, false
}

// settingValues are the addresses the administrator set for an app.
func (service *Service) settingValues(ctx context.Context, appID string) (map[string]string, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT key, value FROM app_settings WHERE app_id = ?`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, rows.Err()
}

// credentialsOn says the administrator lets people give the app their credentials.
func (service *Service) credentialsOn(ctx context.Context, appID string) (bool, error) {
	on := false
	err := service.db.QueryRowContext(ctx, `SELECT enabled FROM app_credential_policy WHERE app_id = ?`, appID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return on, err
}

// credentials fills a run's credentials — its person's, and the app's own a
// socket is logged in with —, nil for a run for no one of an app that has none.
func (service *Service) credentials(app *installed, person account.Identity) *outbound.Credentials {
	if person.UserID == "" && len(app.manifest.accounts()) == 0 || len(app.manifest.Credentials) == 0 {
		return nil
	}
	return &outbound.Credentials{
		Open: func(key string) (map[string]string, error) {
			ctx := context.Background()
			credential, declared := app.manifest.credential(key)
			if !declared {
				return nil, fmt.Errorf("%w: the app doesn't declare the %s credential", outbound.ErrCredentialRefused, key)
			}
			whose := person.UserID
			if credential.Owner == ownerApp {
				whose = noOne
			} else if on, err := service.credentialsOn(ctx, app.manifest.ID); err != nil || !on {
				return nil, errors.Join(errCredentialsOff, err)
			} else if whose == "" {
				return nil, fmt.Errorf("%w: only a run for a person carries their credentials", outbound.ErrCredentialRefused)
			}
			values, err := service.credentialKept(ctx, app.manifest.ID, whose, key)
			switch {
			case errors.Is(err, errCredentialNotGiven) && whose == noOne:
				return nil, fmt.Errorf("the administrator hasn't given the app's %q yet (Server admin › Apps › the app's outside connections)", credential.Name["en"])
			case err != nil:
				return nil, err
			}
			now := time.Now().UTC()
			_, _ = service.db.ExecContext(ctx, `UPDATE person_credentials SET used_at = ? WHERE app_id = ? AND user_id = ? AND key = ? AND used_at < ?`,
				now.Format(time.RFC3339), app.manifest.ID, whose, key, now.Add(-credentialUseEvery).Format(time.RFC3339))
			return values, nil
		},
		Secret: func(key, field string) bool {
			credential, _ := app.manifest.credential(key)
			for _, each := range credential.Fields {
				if each.Key == field {
					return each.Secret
				}
			}
			return false
		},
		// The app's own account is the app's to name — a mail server takes a mail
		// from whom it is —, unless the manifest marks its user secret. Whom a
		// person logs in as is theirs.
		Told: func(key string) bool {
			credential, _ := app.manifest.credential(key)
			return credential.Owner == ownerApp && slices.ContainsFunc(credential.Fields, func(each credentialField) bool { return each.Key == "user" && !each.Secret })
		},
	}
}

// sockets are a run's sockets, closed with it; an action that only reads
// opens none, as a socket's writes can change what is there.
func (service *Service) sockets(ctx context.Context, run performance, filler *outbound.Credentials,
	reads bool) (*outbound.Sockets, map[string]appengine.HostFunc) {
	app, person, held := run.app, run.person, run.heldAsGuests()
	opened := &outbound.Sockets{Entries: service.socketEntries(ctx, app), Credentials: filler,
		SettingName: func(key string) string { return app.manifest.setting(key).Name["en"] },
		Owner:       outsideOwner(app.manifest.ID), Closed: service.waysOut(ctx),
		Record: func(record outbound.SocketRecord) {
			service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, person, outbound.Record{Method: "SOCKET", Host: record.Address,
				Outcome: socketOutcome(record.Outcome), RequestBytes: int(record.Sent), ResponseBytes: int(record.Received), Took: time.Since(record.Opened)})
		}}
	hosts := map[string]appengine.HostFunc{}
	for _, name := range []string{"leafen_socket_open", "leafen_socket_write", "leafen_socket_read", "leafen_socket_close"} {
		hosts[name] = func(ctx context.Context, payload []byte) ([]byte, error) {
			if reads {
				return nil, saysNo(reasonChanges, "the manifest says this action only reads (reads): it opens no sockets")
			}
			// A socket Leafen logs in is held to whose run it is in every version, as anything new is.
			if held || name == "leafen_socket_open" && run.kind() == runOfGuest && namesLogin(payload) {
				return nil, saysNo(reasonGuests, "What someone with no account sets going opens no sockets.")
			}
			if no := app.keptShut("network.sockets"); no != nil {
				return nil, no
			}
			return opened.Call(ctx, name, payload)
		}
	}
	return opened, hosts
}

// namesLogin says a socket is asked for logged in.
func namesLogin(payload []byte) bool {
	asked := struct {
		Login string `json:"login"`
	}{}
	return json.Unmarshal(payload, &asked) != nil || asked.Login != ""
}

// settingView is an address the administrator sets, as they see it.
type settingView struct {
	// Type is "url" for a site's address, "" for a host and a port.
	Type        string `json:"type,omitempty"`
	Key         string `json:"key"`
	Name        string `json:"name"`
	Help        string `json:"help,omitempty"`
	Value       string `json:"value"`
	DefaultPort int    `json:"defaultPort"`
}

// credentialsView is whether people may give an app their credentials, and how many have.
type credentialsView struct {
	Names   []string `json:"names"`
	Enabled bool     `json:"enabled"`
	Given   int      `json:"given"`
}

// connectionsOf is what the administrator sets for an app beside its secrets.
func (service *Service) connectionsOf(ctx context.Context, app *installed, language string) ([]settingView, *credentialsView) {
	values, _ := service.settingValues(ctx, app.manifest.ID)
	settings := []settingView{}
	for _, setting := range app.manifest.Settings {
		view := settingView{Key: setting.Key, Name: nameIn(setting.Name, language), Help: nameIn(setting.Help, language),
			Value: values[setting.Key], DefaultPort: setting.DefaultPort}
		if setting.Type == settingURL {
			view.Type = settingURL
		}
		settings = append(settings, view)
	}
	if len(app.manifest.given()) == 0 {
		return settings, nil
	}
	view := &credentialsView{}
	for _, credential := range app.manifest.given() {
		view.Names = append(view.Names, nameIn(credential.Name, language))
	}
	view.Enabled, _ = service.credentialsOn(ctx, app.manifest.ID)
	_ = service.db.QueryRowContext(ctx, `SELECT count(DISTINCT user_id) FROM person_credentials WHERE app_id = ? AND user_id <> ?`, app.manifest.ID, noOne).Scan(&view.Given)
	return settings, view
}
