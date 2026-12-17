package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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
	credentialBytes    = 1024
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
}

// settingPart is an address the administrator sets, which a socket names.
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
	Key    string            `json:"key"`
	Name   map[string]string `json:"name"`
	Help   map[string]string `json:"help,omitempty"`
	Fields []struct {
		Key    string            `json:"key"`
		Name   map[string]string `json:"name"`
		Secret bool              `json:"secret,omitempty"`
	} `json:"fields"`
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
		if setting.Type != "address" {
			add("settings %q type is address", setting.Key)
		}
		if checkNames("settings "+setting.Key, setting.Name) != nil {
			add("settings %q needs a name", setting.Key)
		}
		if setting.DefaultPort < 1 || setting.DefaultPort > 65535 {
			add("settings %q needs a defaultPort 1-65535", setting.Key)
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
			Credentials: socket.Credentials}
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

// credentials fills a run's credentials for its person, nil for a run for no one.
func (service *Service) credentials(app *installed, person account.Identity) *outbound.Credentials {
	if person.UserID == "" || len(app.manifest.Credentials) == 0 {
		return nil
	}
	return &outbound.Credentials{
		Open: func(key string) (map[string]string, error) {
			ctx := context.Background()
			if _, declared := app.manifest.credential(key); !declared {
				return nil, fmt.Errorf("%w: the app doesn't declare the %s credential", outbound.ErrCredentialRefused, key)
			}
			if on, err := service.credentialsOn(ctx, app.manifest.ID); err != nil || !on {
				return nil, errors.Join(errCredentialsOff, err)
			}
			sealed := ""
			err := service.db.QueryRowContext(ctx, `SELECT sealed FROM person_credentials WHERE app_id = ? AND user_id = ? AND key = ?`,
				app.manifest.ID, person.UserID, key).Scan(&sealed)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, errCredentialNotGiven
			}
			if err != nil || service.checks.Unseal == nil {
				return nil, errors.Join(errors.New("the credential couldn't be read"), err)
			}
			plain, err := service.checks.Unseal(sealed)
			if err != nil {
				return nil, fmt.Errorf("%w: give it again (it was encrypted on another server)", errCredentialNotGiven)
			}
			values := map[string]string{}
			if err := json.Unmarshal([]byte(plain), &values); err != nil {
				return nil, errCredentialNotGiven
			}
			now := time.Now().UTC()
			_, _ = service.db.ExecContext(ctx, `UPDATE person_credentials SET used_at = ? WHERE app_id = ? AND user_id = ? AND key = ? AND used_at < ?`,
				now.Format(time.RFC3339), app.manifest.ID, person.UserID, key, now.Add(-credentialUseEvery).Format(time.RFC3339))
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
	}
}

// sockets are a run's sockets, closed with it; an action that only reads
// opens none, as a socket's writes can change what is there.
func (service *Service) sockets(ctx context.Context, app *installed, person account.Identity, filler *outbound.Credentials,
	reads bool) (*outbound.Sockets, map[string]appengine.HostFunc) {
	run := &outbound.Sockets{Entries: service.socketEntries(ctx, app), Credentials: filler,
		SettingName: func(key string) string { return app.manifest.setting(key).Name["en"] },
		Record: func(record outbound.SocketRecord) {
			service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, person, outbound.Record{Method: "SOCKET", Host: record.Address,
				Outcome: socketOutcome(record.Outcome), RequestBytes: int(record.Sent), ResponseBytes: int(record.Received), Took: time.Since(record.Opened)})
		}}
	hosts := map[string]appengine.HostFunc{}
	for _, name := range []string{"leafen_socket_open", "leafen_socket_write", "leafen_socket_read", "leafen_socket_close"} {
		hosts[name] = func(ctx context.Context, payload []byte) ([]byte, error) {
			if reads {
				return json.Marshal(map[string]string{"error": "the manifest says this action only reads (reads): it opens no sockets"})
			}
			return run.Call(ctx, name, payload)
		}
	}
	return run, hosts
}

// settingView is an address the administrator sets, as they see it.
type settingView struct {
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
		settings = append(settings, settingView{Key: setting.Key, Name: nameIn(setting.Name, language), Help: nameIn(setting.Help, language),
			Value: values[setting.Key], DefaultPort: setting.DefaultPort})
	}
	if len(app.manifest.Credentials) == 0 {
		return settings, nil
	}
	view := &credentialsView{}
	for _, credential := range app.manifest.Credentials {
		view.Names = append(view.Names, nameIn(credential.Name, language))
	}
	view.Enabled, _ = service.credentialsOn(ctx, app.manifest.ID)
	_ = service.db.QueryRowContext(ctx, `SELECT count(DISTINCT user_id) FROM person_credentials WHERE app_id = ?`, app.manifest.ID).Scan(&view.Given)
	return settings, view
}

// adminSetting sets an address the administrator sets, or clears it with "":
// {"app": "app:<slug>", "key": "…", "value": "mail.example.com:993"}.
func (service *Service) adminSetting(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App   string `json:"app"`
		Key   string `json:"key"`
		Value string `json:"value"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "setting_invalid", `A setting takes {"app": "app:<slug>", "key": "…", "value": "host:port"}, "" to clear it.`)
		return
	}
	service.installing.Lock()
	defer service.installing.Unlock()
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	setting := app.manifest.setting(asked.Key)
	if setting.Key == "" {
		refuse(response, http.StatusBadRequest, "setting_invalid", "The app declares no such setting.")
		return
	}
	ctx, value := request.Context(), strings.TrimSpace(asked.Value)
	var err error
	if value == "" {
		_, err = service.db.ExecContext(ctx, `DELETE FROM app_settings WHERE app_id = ? AND key = ?`, app.manifest.ID, setting.Key)
	} else if _, _, parsed := outbound.ParseSettingAddress(value, setting.DefaultPort); parsed != nil {
		refuse(response, http.StatusBadRequest, "setting_invalid", parsed.Error())
		return
	} else {
		_, err = service.db.ExecContext(ctx, `INSERT INTO app_settings (app_id, key, value, set_by, set_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (app_id, key) DO UPDATE SET value = excluded.value, set_by = excluded.set_by, set_at = excluded.set_at`,
			app.manifest.ID, setting.Key, value, identity.UserID, time.Now().UTC().Format(time.RFC3339))
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "setting_unsaved", "The setting wasn't saved.")
		return
	}
	settings, credentials := service.connectionsOf(ctx, app, service.language(ctx, identity.UserID))
	answer(response, map[string]any{"ok": true, "settings": settings, "credentials": credentials})
}

// adminCredentials lets people give an app their credentials or not —
// {"app", "enabled": true} — or takes back every one given: {"app", "takeBack": true}.
func (service *Service) adminCredentials(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App      string `json:"app"`
		Enabled  *bool  `json:"enabled"`
		TakeBack bool   `json:"takeBack"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Enabled == nil && !asked.TakeBack {
		refuse(response, http.StatusBadRequest, "credentials_invalid", `This takes {"app": "app:<slug>", "enabled": true} or {"app", "takeBack": true}.`)
		return
	}
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held || len(app.manifest.Credentials) == 0 {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app that takes credentials.")
		return
	}
	ctx := request.Context()
	var err error
	if asked.TakeBack {
		_, err = service.db.ExecContext(ctx, `DELETE FROM person_credentials WHERE app_id = ?`, app.manifest.ID)
	} else {
		_, err = service.db.ExecContext(ctx, `INSERT INTO app_credential_policy (app_id, enabled, set_by, set_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (app_id) DO UPDATE SET enabled = excluded.enabled, set_by = excluded.set_by, set_at = excluded.set_at`,
			app.manifest.ID, *asked.Enabled, identity.UserID, time.Now().UTC().Format(time.RFC3339))
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "credentials_unsaved", "It wasn't saved.")
		return
	}
	settings, credentials := service.connectionsOf(ctx, app, service.language(ctx, identity.UserID))
	answer(response, map[string]any{"ok": true, "settings": settings, "credentials": credentials})
}

// personCredential is one the app asks its person for, as Leafen's window
// draws it, and whether they gave it.
type personCredential struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Help   string `json:"help,omitempty"`
	Fields []struct {
		Key    string `json:"key"`
		Name   string `json:"name"`
		Secret bool   `json:"secret,omitempty"`
	} `json:"fields"`
	Given bool `json:"given"`
}

// listCredentials answers what the app asks its person for, whether the
// administrator lets them give it, and which they gave.
func (service *Service) listCredentials(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	language := service.language(ctx, identity.UserID)
	given := map[string]bool{}
	if rows, err := service.db.QueryContext(ctx, `SELECT key FROM person_credentials WHERE app_id = ? AND user_id = ?`, app.manifest.ID, identity.UserID); err == nil {
		for rows.Next() {
			var key string
			if rows.Scan(&key) == nil {
				given[key] = true
			}
		}
		rows.Close()
	}
	list := []personCredential{}
	for _, credential := range app.manifest.Credentials {
		view := personCredential{Key: credential.Key, Name: nameIn(credential.Name, language), Help: nameIn(credential.Help, language), Given: given[credential.Key]}
		for _, field := range credential.Fields {
			view.Fields = append(view.Fields, struct {
				Key    string `json:"key"`
				Name   string `json:"name"`
				Secret bool   `json:"secret,omitempty"`
			}{field.Key, nameIn(field.Name, language), field.Secret})
		}
		list = append(list, view)
	}
	on, _ := service.credentialsOn(ctx, app.manifest.ID)
	answer(response, map[string]any{"credentials": list, "enabled": on})
}

// giveCredential seals what the person typed for one of the app's
// credentials, every field and nothing else: {"values": {"user": "…", "password": "…"}}.
func (service *Service) giveCredential(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	credential, declared := app.manifest.credential(request.PathValue("key"))
	if !declared {
		refuse(response, http.StatusNotFound, "credential_not_found", "The app asks for no such credential.")
		return
	}
	if on, err := service.credentialsOn(ctx, app.manifest.ID); err != nil || !on {
		refuse(response, http.StatusForbidden, "credentials_off", errCredentialsOff.Error()+".")
		return
	}
	given := struct {
		Values map[string]string `json:"values"`
	}{}
	if err := readJSON(request, &given); err != nil {
		refuse(response, http.StatusBadRequest, "credential_invalid", `This takes {"values": {"<field>": "…"}}.`)
		return
	}
	if why := credentialRefusal(credential, given.Values); why != "" {
		refuse(response, http.StatusBadRequest, "credential_invalid", why)
		return
	}
	plain, _ := json.Marshal(given.Values)
	if service.checks.Seal == nil {
		refuse(response, http.StatusServiceUnavailable, "credential_unsaved", "This server can't keep credentials for apps.")
		return
	}
	sealed, err := service.checks.Seal(string(plain))
	if err == nil {
		_, err = service.db.ExecContext(ctx, `INSERT INTO person_credentials (app_id, user_id, key, sealed, set_at, used_at) VALUES (?, ?, ?, ?, ?, '')
			ON CONFLICT (app_id, user_id, key) DO UPDATE SET sealed = excluded.sealed, set_at = excluded.set_at`,
			app.manifest.ID, identity.UserID, credential.Key, sealed, time.Now().UTC().Format(time.RFC3339))
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "credential_unsaved", "It wasn't saved.")
		return
	}
	answer(response, map[string]any{"ok": true})
}

// dropCredential removes what the person gave for one of the app's credentials.
func (service *Service) dropCredential(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	if _, err := service.db.ExecContext(request.Context(), `DELETE FROM person_credentials WHERE app_id = ? AND user_id = ? AND key = ?`,
		app.manifest.ID, identity.UserID, request.PathValue("key")); err != nil {
		refuse(response, http.StatusInternalServerError, "credential_unsaved", "It wasn't removed.")
		return
	}
	answer(response, map[string]any{"ok": true})
}

// credentialRefusal is why what a person typed isn't the credential's every
// field and nothing else, naming the field and never what was typed.
func credentialRefusal(credential credentialPart, values map[string]string) string {
	keys := []string{}
	for _, field := range credential.Fields {
		keys = append(keys, field.Key)
		value, given := values[field.Key]
		switch {
		case !given || value == "":
			return fmt.Sprintf("values.%s is empty", field.Key)
		case len(value) > credentialBytes:
			return fmt.Sprintf("values.%s is at most %d bytes", field.Key, credentialBytes)
		case !utf8.ValidString(value) || strings.ContainsAny(value, "\r\n\x00"):
			return fmt.Sprintf("values.%s is one line of text", field.Key)
		case field.Secret && len(value) < outbound.SecretMin:
			return fmt.Sprintf("values.%s is at least %d characters", field.Key, outbound.SecretMin)
		}
	}
	for key := range values {
		if !slices.Contains(keys, key) {
			return fmt.Sprintf("values.%s isn't one of the fields %s takes: %s", key, credential.Key, strings.Join(keys, ", "))
		}
	}
	return ""
}

// dropConnections forgets what was set and given for an app as it is
// removed: a later install asks for them again.
func dropConnections(ctx context.Context, tx *sql.Tx, appID string) error {
	for _, table := range []string{"app_settings", "app_credential_policy", "person_credentials"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE app_id = ?`, appID); err != nil {
			return err
		}
	}
	return nil
}

// socketOutcome is how a connection ended, in the kinds a call through the
// relay ends in, for the administrator's record: one that opened is
// "connected" however it closed, one refused before it opened "denied" (or
// "unset", an address the administrator hasn't set), one that broke "failed".
func socketOutcome(outcome string) string {
	switch {
	case outcome == "not approved":
		return "denied"
	case outcome == "not set":
		return "unset"
	case strings.HasPrefix(outcome, "closed"):
		return "connected"
	}
	return "failed"
}
