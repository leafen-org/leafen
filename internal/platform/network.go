package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// Reaching outside (docs/platform-apps.md "Reaching outside"): an app's
// worker reaches an outside address through Leafen — leafen_relay — under
// one of the entries its manifest lists in network.relay, as a page plugin's
// does and by the same boundary (internal/outbound): the address it
// actually reaches is public, or on the private network for an entry that
// says so, never this machine, a link-local or a cloud's metadata address;
// secrets an administrator gives go into headers alone, by name, and come
// back masked. The administrator approves the entries with the app — they
// are what installing it shows — and sets its secrets in Server admin ›
// Apps. Each call is recorded: when, for whom, where and how it ended.

// The relay's bounds a minute and at once, as a page plugin's.
const (
	relayPerMinute  = 120
	relayConcurrent = 8
	maxRelayEntries = 50
	// relayRecordDays is how long the record of each call is kept.
	relayRecordDays = 30
)

var (
	errRelayDenied  = errors.New("the relay refused the call")
	errRelayFailed  = errors.New("the call through the relay failed")
	errRelayLimited = errors.New("the app called out too often: at most 120 calls a minute for each person, and 8 at once")

	relayErrors = outbound.Errors{Denied: errRelayDenied, Failed: errRelayFailed, Limited: errRelayLimited}
	relayLimits = outbound.NewLimits(relayPerMinute, relayConcurrent)
)

// networkPart is what an app reaches outside Leafen.
type networkPart struct {
	Relay   []relayEntry  `json:"relay,omitempty"`
	Sockets []socketEntry `json:"sockets,omitempty"`
	// OAuth are the outside logins its relay entries carry (oauth.go).
	OAuth []outbound.Provider `json:"oauth,omitempty"`
	// Direct are addresses its screen reaches itself (direct.go).
	Direct []directEntry `json:"direct,omitempty"`
	// Web lets it read any public address, and Outside is where its screen opens new tabs (outside_doors.go).
	Web     bool         `json:"web,omitzero"`
	Outside outsidePages `json:"outside,omitzero"`
	// Mail lets it send mail (mail.go).
	Mail *mailPart `json:"mail,omitempty"`
}

// relayEntry is an address the worker reaches through Leafen: scheme, host
// ("*." and a domain for a service that gives each customer a site of its
// own), port and a path prefix; the secrets it carries in headers; and
// whether it reaches the private network, which the administrator sees as
// such.
type relayEntry struct {
	URL            string   `json:"url"`
	Secrets        []string `json:"secrets,omitempty"`
	PrivateNetwork bool     `json:"privateNetwork,omitzero"`
	// Credentials are those of the people's credentials it may carry (connections.go).
	Credentials []string `json:"credentials,omitempty"`
	// OAuth are the outside logins whose tokens may go to it (oauth.go).
	OAuth []string `json:"oauth,omitempty"`
}

// checkNetwork holds network to the rules every app's entries meet.
func (manifest Manifest) checkNetwork() error {
	if manifest.Network == nil {
		return nil
	}
	if len(manifest.Network.Relay) > maxRelayEntries {
		return fmt.Errorf("network.relay may list at most %d addresses", maxRelayEntries)
	}
	relays := []string{}
	for _, entry := range manifest.relayEntries() {
		if problems := outbound.CheckEntry(entry); len(problems) > 0 {
			return errors.New(problems[0])
		}
		relays = append(relays, entry.URL)
	}
	logins := map[string]bool{}
	for _, provider := range manifest.Network.OAuth {
		if !seatKeyPattern.MatchString(provider.Key) || logins[provider.Key] {
			return fmt.Errorf("network.oauth key %q is invalid or repeated", provider.Key)
		}
		logins[provider.Key] = true
		if problems := outbound.CheckProvider(provider, relays); len(problems) > 0 {
			return errors.New(problems[0])
		}
	}
	for _, entry := range manifest.Network.Relay {
		for _, key := range entry.OAuth {
			if !logins[key] {
				return fmt.Errorf("network.relay %q carries login %q, which network.oauth doesn't declare", entry.URL, key)
			}
		}
	}
	return manifest.checkDirect()
}

// relayEntries are the manifest's entries as the relay reads them.
func (manifest Manifest) relayEntries() []outbound.Entry {
	return relayedTo(partOf(manifest.Network).Relay)
}

func relayedTo(relays []relayEntry) []outbound.Entry {
	entries := []outbound.Entry{}
	for _, entry := range relays {
		// One at an address the administrator gives is none of these until it is given.
		if _, named := outbound.SettingName(entry.URL); named {
			continue
		}
		entries = append(entries, outbound.Entry{URL: entry.URL, Secrets: entry.Secrets, PrivateNetwork: entry.PrivateNetwork,
			Credentials: entry.Credentials, OAuth: entry.OAuth})
	}
	return entries
}

// secretNames are the secrets the app's entries carry, each once.
func (manifest Manifest) secretNames() []string {
	names := []string{}
	if manifest.Network != nil {
		for _, entry := range manifest.Network.Relay {
			for _, name := range entry.Secrets {
				if !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}
		// A login's client is given as two of the app's secrets.
		for _, provider := range manifest.Network.OAuth {
			id, secret := outbound.ClientNames(provider.Key)
			names = append(names, id, secret)
		}
	}
	slices.Sort(names)
	return names
}

// recordRelay keeps what a call through the relay did, for the
// administrator, and lets the records past their days go.
func (service *Service) recordRelay(ctx context.Context, appID string, person account.Identity, record outbound.Record) {
	now := time.Now().UTC()
	_, _ = service.db.ExecContext(ctx, `INSERT INTO relay_calls (app_id, user_id, user_name, method, host, path, status, outcome,
		request_bytes, response_bytes, took_ms, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, appID, person.UserID, person.Name, record.Method,
		record.Host, record.Path, record.Status, record.Outcome, record.RequestBytes, record.ResponseBytes, record.Took.Milliseconds(),
		now.Format(time.RFC3339Nano))
	_, _ = service.db.ExecContext(ctx, `DELETE FROM relay_calls WHERE rowid IN (SELECT rowid FROM relay_calls WHERE at < ? LIMIT 100)`,
		now.AddDate(0, 0, -relayRecordDays).Format(time.RFC3339Nano))
}

// secretValues are an app's secrets, opened; one sealed under another key
// (a restore on another server) is left out, as not set.
func (service *Service) secretValues(ctx context.Context, appID string) (map[string]string, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT name, sealed FROM app_secrets WHERE app_id = ?`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var name, sealed string
		if err := rows.Scan(&name, &sealed); err != nil {
			return nil, err
		}
		if service.checks.Unseal == nil {
			continue
		}
		if plain, err := service.checks.Unseal(sealed); err == nil {
			values[name] = plain
		}
	}
	return values, rows.Err()
}

// secretView is a secret as the administrator sees it: set or not, and its
// last four characters; never the rest.
type secretView struct {
	Name  string `json:"name"`
	Set   bool   `json:"set"`
	Last4 string `json:"last4,omitempty"`
	// Unread is one set, then sealed under another key: give it again.
	Unread bool `json:"unread,omitempty"`
}

// relayView is an approved address as the administrator sees it.
type relayView struct {
	URL            string       `json:"url"`
	PrivateNetwork bool         `json:"privateNetwork,omitempty"`
	Secrets        []secretView `json:"secrets,omitempty"`
	// Setting names the address the administrator gives, for an entry at one: URL is it once given.
	Setting string `json:"setting,omitempty"`
}

// networkOf is what an app reaches outside, with its secrets as set.
func (service *Service) networkOf(ctx context.Context, app *installed, language string) []relayView {
	if app.manifest.Network == nil {
		return nil
	}
	// dropped read: unread, an address the administrator gave shows as its setting
	settings, _ := service.settingValues(ctx, app.manifest.ID)
	kept := map[string]secretView{}
	rows, err := service.db.QueryContext(ctx, `SELECT name, sealed, last4 FROM app_secrets WHERE app_id = ?`, app.manifest.ID)
	if err == nil {
		for rows.Next() {
			var name, sealed, last4 string
			if rows.Scan(&name, &sealed, &last4) == nil {
				view := secretView{Name: name, Set: true, Last4: last4}
				if service.checks.Unseal == nil {
					view.Unread = true
				} else if _, err := service.checks.Unseal(sealed); err != nil {
					view.Unread = true
				}
				kept[name] = view
			}
		}
		rows.Close()
	}
	// A login's client goes with the entry its token address is under.
	clients := map[int][]string{}
	for _, provider := range app.manifest.Network.OAuth {
		if target, err := url.Parse(provider.TokenURL); err == nil {
			for index, entry := range app.manifest.Network.Relay {
				if _, under := outbound.EntryFor([]outbound.Entry{{URL: entry.URL}}, target); under {
					id, secret := outbound.ClientNames(provider.Key)
					clients[index] = append(clients[index], id, secret)
					break
				}
			}
		}
	}
	views := []relayView{}
	for index, entry := range app.manifest.Network.Relay {
		view := relayView{URL: entry.URL, PrivateNetwork: entry.PrivateNetwork}
		if key, named := outbound.SettingName(entry.URL); named {
			view.Setting = nameIn(app.manifest.setting(key).Name, language)
			if settings[key] != "" {
				view.URL = settings[key]
			}
		}
		for _, name := range append(slices.Clone(entry.Secrets), clients[index]...) {
			secret, set := kept[name]
			if !set {
				secret = secretView{Name: name}
			}
			view.Secrets = append(view.Secrets, secret)
		}
		views = append(views, view)
	}
	return views
}

// withoutEnds puts dots in place of the last characters of the secrets an
// app's addresses carry, for someone whose secrets they aren't: a window from
// before apps were passed on says them of each secret that is set.
func withoutEnds(views []relayView) {
	for _, view := range views {
		for index := range view.Secrets {
			if view.Secrets[index].Last4 != "" {
				view.Secrets[index].Last4 = "····"
			}
		}
	}
}

// setSecret seals a secret the app's entries carry; an empty value clears it.
func (service *Service) setSecret(ctx context.Context, app *installed, name, value, by string) error {
	if !slices.Contains(app.manifest.secretNames(), name) {
		return fmt.Errorf("the app's addresses carry no secret %s", name)
	}
	if value == "" {
		_, err := service.db.ExecContext(ctx, `DELETE FROM app_secrets WHERE app_id = ? AND name = ?`, app.manifest.ID, name)
		return err
	}
	if !utf8.ValidString(value) || strings.ContainsAny(value, "\r\n") {
		return errors.New("a secret is one line of text")
	}
	if service.checks.Seal == nil {
		return errors.New("this server can't keep secrets for apps")
	}
	sealed, err := service.checks.Seal(value)
	if err != nil {
		return err
	}
	runes := []rune(value)
	last4 := string(runes[max(0, len(runes)-4):])
	_, err = service.db.ExecContext(ctx, `INSERT INTO app_secrets (app_id, name, sealed, last4, set_by, set_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (app_id, name) DO UPDATE SET sealed = excluded.sealed, last4 = excluded.last4, set_by = excluded.set_by,
		set_at = excluded.set_at`, app.manifest.ID, name, sealed, last4, by, time.Now().UTC().Format(time.RFC3339))
	return err
}

// adminSecret sets or clears one of an installed app's secrets, as whoever manages it does:
// {"app": "app:<slug>", "name": "API_KEY", "value": "…"}, "" to clear.
func (service *Service) adminSecret(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.manager(response, request)
	if !ok {
		return
	}
	asked := struct {
		App   string `json:"app"`
		Name  string `json:"name"`
		Value string `json:"value"`
	}{}
	if err := readJSON(request, &asked); err != nil || !outbound.SecretName.MatchString(asked.Name) || len(asked.Value) > 8192 {
		refuse(response, http.StatusBadRequest, "secret_invalid", `A secret takes {"app": "app:<slug>", "name": "UPPER_CASE", "value": "…"} of at most 8 KB, "" to clear it.`)
		return
	}
	service.installing.Lock()
	defer service.installing.Unlock()
	app, ok := service.managed(response, request.Context(), asked.App, identity, dutySecrets)
	if !ok {
		return
	}
	was := service.stood(request.Context(), `SELECT 1 FROM app_secrets WHERE app_id = ? AND name = ?`, app.manifest.ID, asked.Name)
	if err := service.setSecret(request.Context(), app, asked.Name, asked.Value, identity.UserID); err != nil {
		refuse(response, http.StatusBadRequest, "secret_refused", err.Error())
		return
	}
	service.notedGiven(request.Context(), identity.UserID, account.AppSecret, app, calledIn(nil, asked.Name), was, asked.Value != "")
	answer(response, map[string]any{"ok": true, "network": service.networkOf(request.Context(), app, service.language(request.Context(), identity.UserID))})
}

// dropSecrets forgets an app's secrets as it is removed: a later install
// asks for them again.
func dropSecrets(ctx context.Context, tx *sql.Tx, appID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM app_secrets WHERE app_id = ?`, appID)
	return err
}

// relayCall is one call through the relay as the administrator sees it.
type relayCall struct {
	ID       int64  `json:"id"`
	At       string `json:"at"`
	Person   string `json:"userName,omitempty"`
	Method   string `json:"method"`
	Host     string `json:"host"`
	Path     string `json:"path"`
	Status   int    `json:"status,omitempty"`
	Outcome  string `json:"outcome"`
	Sent     int    `json:"sent"`
	Received int    `json:"received"`
	TookMS   int64  `json:"tookMs"`
}

// adminRelay reads an app's calls through the relay, newest first, 100 at a
// time: ?app=app:<slug>, and ?before=<id> for the ones before.
func (service *Service) adminRelay(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.administrator(response, request); !ok {
		return
	}
	query := request.URL.Query()
	slug, _ := appSlug(query.Get("app"))
	appID := ""
	if held, found := service.app(slug); found {
		appID = held.manifest.ID
	} else if gone, found, err := service.removedApp(request.Context(), slug); err == nil && found {
		appID = gone.AppID
	} else {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	before := int64(1) << 62
	if from := query.Get("before"); from != "" {
		if _, err := fmt.Sscan(from, &before); err != nil || before <= 0 {
			refuse(response, http.StatusBadRequest, "before_invalid", "before is the next of the window before.")
			return
		}
	}
	rows, err := service.db.QueryContext(request.Context(), `SELECT rowid, at, user_name, method, host, path, status, outcome,
		request_bytes, response_bytes, took_ms FROM relay_calls WHERE app_id = ? AND rowid < ? ORDER BY rowid DESC LIMIT 101`, appID, before)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "relay_unread", "The record of calls out couldn't be read.")
		return
	}
	defer rows.Close()
	calls := []relayCall{}
	for rows.Next() {
		call := relayCall{}
		if err := rows.Scan(&call.ID, &call.At, &call.Person, &call.Method, &call.Host, &call.Path, &call.Status, &call.Outcome,
			&call.Sent, &call.Received, &call.TookMS); err != nil {
			refuse(response, http.StatusInternalServerError, "relay_unread", "The record of calls out couldn't be read.")
			return
		}
		calls = append(calls, call)
	}
	body := map[string]any{"calls": calls, "keepsDays": relayRecordDays}
	if len(calls) > 100 {
		body["calls"], body["next"] = calls[:100], calls[99].ID
	}
	answer(response, body)
}
