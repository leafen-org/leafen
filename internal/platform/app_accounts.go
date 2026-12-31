package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// What an administrator gives an app itself, beside its secrets: an account
// of its own at a mail server (credentials, owner "app"), which Leafen logs a
// socket in with and which no one gives by themselves, and the addresses it
// is for. An account is kept as a person's is, sealed, with no person: "" in
// person_credentials. One given for an address goes to that address alone:
// once the administrator gives another, what went to the first is asked for
// again.

// noOne is the person an app's own account is kept under.
const noOne = ""

// accountView is one of an app's own accounts as its administrator sees it: never a value.
type accountView struct {
	personCredential
	// Unread is one given, then sealed under another key: give it again.
	Unread bool `json:"unread,omitempty"`
	// Idle says only parts the administrator keeps shut carry it: nothing waits for it now.
	Idle bool `json:"idle,omitempty"`
}

// accounts are the credentials an app asks its administrator for, once for itself.
func (manifest Manifest) accounts() []credentialPart {
	return slices.DeleteFunc(slices.Clone(manifest.Credentials), func(each credentialPart) bool { return each.Owner != ownerApp })
}

// view is a credential as a window asks for it, in a language.
func (credential credentialPart) view(language string) personCredential {
	view := personCredential{Key: credential.named(), Name: nameIn(credential.Name, language), Help: nameIn(credential.Help, language)}
	for _, field := range credential.Fields {
		view.Fields = append(view.Fields, struct {
			Key    string `json:"key"`
			Name   string `json:"name"`
			Secret bool   `json:"secret,omitempty"`
		}{field.Key, nameIn(field.Name, language), field.Secret})
	}
	return view
}

// accountsOf are an app's own accounts, and which are given.
func (service *Service) accountsOf(ctx context.Context, app *installed, language string) []accountView {
	views := []accountView{}
	for _, credential := range app.manifest.accounts() {
		view := accountView{personCredential: credential.view(language), Idle: app.whole.carries(credential.Key) && !app.manifest.carries(credential.Key)}
		_, err := service.credentialKept(ctx, app.manifest.ID, noOne, credential.Key)
		view.Given, view.Unread = err == nil, errors.Is(err, errCredentialElsewhere)
		views = append(views, view)
	}
	return views
}

var errCredentialElsewhere = fmt.Errorf("%w: give it again (it was encrypted on another server)", errCredentialNotGiven)

// credentialKept is a credential's values as given, by a person or for the app itself (noOne).
func (service *Service) credentialKept(ctx context.Context, appID, userID, key string) (map[string]string, error) {
	sealed := ""
	err := service.db.QueryRowContext(ctx, `SELECT sealed FROM person_credentials WHERE app_id = ? AND user_id = ? AND key = ?`, appID, userID, key).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errCredentialNotGiven
	}
	if err != nil || service.checks.Unseal == nil {
		return nil, outbound.Named(reasonFailed, errors.Join(errors.New("the credential couldn't be read"), err))
	}
	plain, err := service.checks.Unseal(sealed)
	if err != nil {
		return nil, errCredentialElsewhere
	}
	values := map[string]string{}
	if err := json.Unmarshal([]byte(plain), &values); err != nil {
		return nil, errCredentialNotGiven
	}
	return values, nil
}

// keepCredential seals what was typed for a credential, every field and
// nothing else; refused is why it isn't one, for the window to say.
func (service *Service) keepCredential(ctx context.Context, app *installed, userID string, credential credentialPart, values map[string]string) (refused *account.AppRefusal) {
	if wrong := credentialRefusal(credential, values); wrong != nil {
		return &account.AppRefusal{Status: http.StatusBadRequest, Body: wrong}
	}
	if service.checks.Seal == nil {
		return &account.AppRefusal{Status: http.StatusServiceUnavailable, Body: refusalBody("credential_unsaved", "This server can't keep credentials for apps.")}
	}
	plain, _ := json.Marshal(values)
	sealed, err := service.checks.Seal(string(plain))
	if err == nil {
		_, err = service.db.ExecContext(ctx, `INSERT INTO person_credentials (app_id, user_id, key, sealed, set_at, used_at) VALUES (?, ?, ?, ?, ?, '')
			ON CONFLICT (app_id, user_id, key) DO UPDATE SET sealed = excluded.sealed, set_at = excluded.set_at`,
			app.manifest.ID, userID, credential.named(), sealed, appNow().UTC().Format(time.RFC3339))
	}
	if err != nil {
		return &account.AppRefusal{Status: http.StatusInternalServerError, Body: refusalBody("credential_unsaved", "It wasn't saved.")}
	}
	return nil
}

// adminAccount gives an app an account of its own, as whoever manages it does, or takes it back with no
// values: {"app": "app:<slug>", "key": "desk", "values": {"user": "…", "password": "…"}}.
func (service *Service) adminAccount(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.manager(response, request)
	if !ok {
		return
	}
	asked := struct {
		App    string            `json:"app"`
		Key    string            `json:"key"`
		Values map[string]string `json:"values"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "credential_invalid", `This takes {"app": "app:<slug>", "key": "…", "values": {"<field>": "…"}}, with no values to take it back.`)
		return
	}
	service.installing.Lock()
	defer service.installing.Unlock()
	app, ok := service.managed(response, request.Context(), asked.App, identity, dutySecrets)
	if !ok {
		return
	}
	credential, declared := app.manifest.credential(asked.Key)
	if !declared || credential.Owner != ownerApp {
		refuse(response, http.StatusNotFound, "credential_not_found", "The app has no such account of its own.")
		return
	}
	ctx := request.Context()
	was := service.stood(ctx, `SELECT 1 FROM person_credentials WHERE app_id = ? AND user_id = ? AND key = ?`, app.manifest.ID, noOne, credential.Key)
	if len(asked.Values) == 0 {
		if _, err := service.db.ExecContext(ctx, `DELETE FROM person_credentials WHERE app_id = ? AND user_id = ? AND key = ?`, app.manifest.ID, noOne, credential.Key); err != nil {
			refuse(response, http.StatusInternalServerError, "credential_unsaved", "It wasn't removed.")
			return
		}
	} else if refused := service.keepCredential(ctx, app, noOne, credential, asked.Values); refused != nil {
		refuseAs(response, refused)
		return
	}
	service.notedGiven(ctx, identity.UserID, account.AppAccount, app, calledIn(credential.Name, credential.Key), was, len(asked.Values) > 0)
	service.answerConnections(response, ctx, app, identity, nil)
}

// answerConnections answers what the administrator set for an app, as it stands now.
func (service *Service) answerConnections(response http.ResponseWriter, ctx context.Context, app *installed, identity account.Identity, more map[string]any) {
	// What went to an address, or by an account, that isn't the app's any more.
	cutShut(app.manifest.ID)
	service.doorsAnswered(context.WithoutCancel(ctx), app, identity.UserID)
	language := service.language(ctx, identity.UserID)
	settings, credentials := service.connectionsOf(ctx, app, language)
	// dropped read: what was asked is done; the window reads the list again as it opens
	hooks, _ := service.hooksOverviewed(ctx, app, identity.UserID, language)
	body := map[string]any{"ok": true, "settings": settings, "credentials": credentials, "accounts": service.accountsOf(ctx, app, language),
		"network": service.networkOf(ctx, app, language), "hookAddresses": hooks}
	for name, value := range more {
		body[name] = value
	}
	answer(response, body)
}

// settingProblem is why a value isn't the address a setting takes, "" for one it does.
func (manifest Manifest) settingProblem(setting settingPart, value string) string {
	if setting.Type != settingURL {
		if _, _, err := outbound.ParseSettingAddress(value, setting.DefaultPort); err != nil {
			return err.Error()
		}
		return ""
	}
	if strings.Contains(value, "*") || len(value) > outbound.WebAddress {
		return "an address is one site's, such as https://git.example.com/"
	}
	for _, entry := range partOf(manifest.Network).Relay {
		if goesTo(entry.URL, setting.Key) {
			if problems := outbound.CheckEntry(outbound.Entry{URL: value, PrivateNetwork: entry.PrivateNetwork}); len(problems) > 0 {
				return strings.TrimPrefix(problems[0], "network.relay ")
			}
		}
	}
	return ""
}

// whereOf is the place an address names: what was given for one goes to no other.
func whereOf(setting settingPart, value string) string {
	if setting.Type != settingURL {
		host, _, _ := outbound.ParseSettingAddress(value, setting.DefaultPort)
		return host
	}
	at, err := url.Parse(value)
	if err != nil {
		return ""
	}
	return strings.ToLower(at.Scheme + "://" + at.Hostname() + ":" + outbound.Port(at))
}

// keepSetting writes an address the administrator gives, "" to take it back,
// and lets go of what was given for the one before where it names another
// place: the secrets a call there carries, and the accounts a socket there is
// logged in with — a person's too. An address in an app's older way, whose
// worker writes people's credentials itself, keeps them, as it did. The
// certificate given for the one before goes too. A part shut meanwhile counts
// as an open one: opened again, it would take them to the new place.
func (service *Service) keepSetting(ctx context.Context, app *installed, setting settingPart, value, by string) (dropped bool, err error) {
	values, err := service.settingValues(ctx, app.manifest.ID)
	if err != nil {
		return false, err
	}
	secrets, accounts, moved := []string{}, []string{}, false
	if before := values[setting.Key]; before != "" && whereOf(setting, before) != whereOf(setting, value) {
		moved = true
		network := partOf(app.whole.Network)
		for _, entry := range network.Relay {
			if goesTo(entry.URL, setting.Key) {
				secrets, accounts = append(secrets, entry.Secrets...), append(accounts, entry.Credentials...)
			}
		}
		for _, socket := range network.Sockets {
			if goesTo(socket.Host, setting.Key) && socket.Login != "" {
				accounts = append(accounts, socket.Credentials...)
			}
		}
	}
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if value == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM app_settings WHERE app_id = ? AND key = ?`, app.manifest.ID, setting.Key)
	} else {
		err = keepAdministered(ctx, tx, app.manifest.ID, setting.Key, value, by)
	}
	if err != nil {
		return false, err
	}
	if moved {
		if _, err = tx.ExecContext(ctx, `DELETE FROM app_settings WHERE app_id = ? AND key = ?`, app.manifest.ID, setting.Key+certificateAt); err != nil {
			return false, err
		}
	}
	for statement, names := range map[string][]string{
		`DELETE FROM app_secrets WHERE app_id = ? AND name = ?`:                                secrets,
		`DELETE FROM person_credentials WHERE app_id = ? AND ` + accountsOfCredential + ` = ?`: accounts,
	} {
		for _, name := range names {
			gone, err := tx.ExecContext(ctx, statement, app.manifest.ID, name)
			if err != nil {
				return false, err
			}
			count, _ := gone.RowsAffected()
			dropped = dropped || count > 0
		}
	}
	return dropped, tx.Commit()
}

// keepAdministered writes one thing the administrator sets for an app (app_settings).
func keepAdministered(ctx context.Context, db executor, appID, key, value, by string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO app_settings (app_id, key, value, set_by, set_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (app_id, key) DO UPDATE SET value = excluded.value, set_by = excluded.set_by, set_at = excluded.set_at`,
		appID, key, value, by, appNow().UTC().Format(time.RFC3339))
	return err
}

// mails says a socket hands mail in: SMTP by its login, or by one of its
// ports. Such a socket is counted as mail to anyone (network.mail) is.
func (manifest Manifest) mails(socket socketEntry) bool {
	port := socket.Port
	if key, named := outbound.SettingName(socket.Host); named {
		port = manifest.setting(key).DefaultPort
	}
	return socket.Login == "smtp" || slices.Contains([]int{25, 465, 587}, port)
}
