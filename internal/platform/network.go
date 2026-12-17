package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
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
	if manifest.Network == nil {
		return nil
	}
	entries := []outbound.Entry{}
	for _, entry := range manifest.Network.Relay {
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

// relayer is leafen_relay for a run: one request to an approved address,
// answered masked. An action that only reads (reads) sends only GET and
// HEAD, which change nothing there either.
func (service *Service) relayer(app *installed, person account.Identity, filler *outbound.Credentials, reads bool) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		request := outbound.Request{}
		if err := json.Unmarshal(payload, &request); err != nil {
			return nil, fmt.Errorf(`%w: it takes {"method", "url", "headers", "body", "bodyBase64"}`, errRelayDenied)
		}
		if method := strings.ToUpper(request.Method); reads && method != "GET" && method != "HEAD" {
			return nil, fmt.Errorf("%w: the manifest says this action only reads (reads): it sends GET and HEAD alone", errRelayDenied)
		}
		secrets, err := service.secretValues(ctx, app.manifest.ID)
		if err != nil {
			return nil, fmt.Errorf("%w: the app's secrets couldn't be read", errRelayFailed)
		}
		call := outbound.Call{
			Entries: app.manifest.relayEntries(), Errors: relayErrors, Secrets: secrets, SignIn: service.signIn(app, person),
			Admit: func() (func(), bool) { return relayLimits.Admit(app.manifest.ID, person.UserID, time.Now()) },
		}
		// A person's credentials go only where an entry names them, in a run for them.
		call.Mentions, call.Credential, call.Credentials = outbound.Mentions, filler.Fill, filler.Values
		response, record, err := outbound.Do(ctx, call, request)
		service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, person, record)
		if err != nil {
			return nil, err
		}
		return json.Marshal(response)
	}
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
}

// networkOf is what an app reaches outside, with its secrets as set.
func (service *Service) networkOf(ctx context.Context, app *installed) []relayView {
	if app.manifest.Network == nil {
		return nil
	}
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
			for index, entry := range app.manifest.relayEntries() {
				if _, under := outbound.EntryFor([]outbound.Entry{entry}, target); under {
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

// adminSecret sets or clears one of an installed app's secrets:
// {"app": "app:<slug>", "name": "API_KEY", "value": "…"}, "" to clear.
func (service *Service) adminSecret(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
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
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	if err := service.setSecret(request.Context(), app, asked.Name, asked.Value, identity.UserID); err != nil {
		refuse(response, http.StatusBadRequest, "secret_refused", err.Error())
		return
	}
	answer(response, map[string]any{"ok": true, "network": service.networkOf(request.Context(), app)})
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

// reachView is an address an app reaches outside, as its review shows it
// before the administrator installs it: where, the secrets it carries, and
// whether it reaches the private network.
type reachView struct {
	URL            string   `json:"url"`
	PrivateNetwork bool     `json:"privateNetwork,omitempty"`
	Secrets        []string `json:"secrets,omitempty"`
	// Setting names the address the administrator sets, for a socket that opens there.
	Setting string `json:"setting,omitempty"`
}

// reach is what installing the app lets it reach outside.
func (manifest Manifest) reach() []reachView {
	views := []reachView{}
	if manifest.Network != nil {
		for _, entry := range manifest.Network.Relay {
			views = append(views, reachView{URL: entry.URL, PrivateNetwork: entry.PrivateNetwork, Secrets: entry.Secrets})
		}
	}
	return views
}

// socketReach are the TCP and TLS addresses an app opens, as its review and
// the administration show them: host and port, or the setting the
// administrator gives the address in.
func (manifest Manifest) socketReach(language string) []reachView {
	views := []reachView{}
	if manifest.Network != nil {
		for _, socket := range manifest.Network.Sockets {
			kind := "tcp://"
			if socket.TLS {
				kind = "tls://"
			}
			view := reachView{URL: kind + net.JoinHostPort(socket.Host, strconv.Itoa(socket.Port)), PrivateNetwork: socket.PrivateNetwork}
			if key, named := outbound.SettingName(socket.Host); named {
				view.URL, view.Setting = kind+key, nameIn(manifest.setting(key).Name, language)
			}
			views = append(views, view)
		}
	}
	return views
}

// credentialNames are what the app asks each person to give it, by name.
func (manifest Manifest) credentialNames(language string) []string {
	names := []string{}
	for _, credential := range manifest.Credentials {
		names = append(names, nameIn(credential.Name, language))
	}
	return names
}

// CatalogReaches is what else an app reaches past Leafen, and lets in, as a
// catalog's entry names it (leafen app publish) for the review before it is
// installed from the list: its sockets, the credentials it asks people
// for, its outside logins, its screen's own addresses, its webhooks and
// endpoints, what its screen asks the browser for and whether it keeps
// peer connections — with their names in every language, nil for none.
func (manifest Manifest) CatalogReaches() map[string]any {
	reaches := map[string]any{}
	sockets := []map[string]any{}
	for index, view := range manifest.socketReach("") {
		socket := map[string]any{"url": view.URL}
		if view.PrivateNetwork {
			socket["privateNetwork"] = true
		}
		if key, named := outbound.SettingName(manifest.Network.Sockets[index].Host); named {
			socket["setting"] = manifest.setting(key).Name
		}
		sockets = append(sockets, socket)
	}
	credentials := []map[string]string{}
	for _, credential := range manifest.Credentials {
		credentials = append(credentials, credential.Name)
	}
	webhooks := []map[string]string{}
	for _, hook := range manifest.Webhooks {
		name := hook.Name
		if len(name) == 0 {
			name = map[string]string{"en": hook.Key}
		}
		webhooks = append(webhooks, name)
	}
	endpoints := []map[string]any{}
	for _, endpoint := range manifest.Endpoints {
		entry := map[string]any{"name": endpoint.Name}
		if endpoint.Public {
			entry["public"] = true
		}
		endpoints = append(endpoints, entry)
	}
	keep := func(key string, value any, count int) {
		if count > 0 {
			reaches[key] = value
		}
	}
	logins, direct, device := manifest.loginNames(), manifest.directReach(), manifest.deviceAllowed()
	keep("sockets", sockets, len(sockets))
	keep("credentials", credentials, len(credentials))
	keep("logins", logins, len(logins))
	keep("direct", direct, len(direct))
	keep("webhooks", webhooks, len(webhooks))
	keep("endpoints", endpoints, len(endpoints))
	keep("device", device, len(device))
	if manifest.keepsWebRTC() {
		reaches["webrtc"] = true
	}
	if len(reaches) == 0 {
		return nil
	}
	return reaches
}
