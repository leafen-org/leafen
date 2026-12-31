package platform

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// What the administrator and each person give an app for the addresses it
// opens (connections.go): the routes that take it, and take it back.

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
	if setting.Key == "" || setting.Type == settingAddresses {
		refuse(response, http.StatusBadRequest, "setting_invalid", "The app declares no such setting of one address.")
		return
	}
	ctx, value := request.Context(), strings.TrimSpace(asked.Value)
	if value != "" {
		if problem := app.whole.settingProblem(setting, value); problem != "" {
			code := "setting_invalid"
			if setting.Type == settingURL {
				code = "setting_url_invalid"
			}
			refuse(response, http.StatusBadRequest, code, problem)
			return
		}
	}
	// dropped read: unread, the change is said though the address may be the same
	before, _ := service.settingValues(ctx, app.manifest.ID)
	dropped, err := service.keepSetting(ctx, app, setting, value, identity.UserID)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "setting_unsaved", "The setting wasn't saved.")
		return
	}
	if before[setting.Key] == value {
		nothingChanged(ctx)
	} else {
		service.notedGiven(ctx, identity.UserID, account.AppSetting, app, calledIn(setting.Name, setting.Key), before[setting.Key] != "", value != "")
		service.didWithHanded(ctx, managedAs(app), didAddress, identity.UserID, managedNote{Dropped: dropped})
	}
	was := before[setting.Key]
	uncertified := len(app.manifest.trusted(setting.Key, before)) > 0 && whereOf(setting, was) != whereOf(setting, value)
	if uncertified {
		endTrusted(app, hostOf(setting, was))
	}
	service.answerConnections(response, ctx, app, identity, map[string]any{"dropped": dropped, "certificateDropped": uncertified})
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
	if !ok || !held || len(app.manifest.given()) == 0 {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app that takes credentials.")
		return
	}
	ctx := request.Context()
	was, err := service.credentialsOn(ctx, app.manifest.ID)
	line := account.Administered{What: account.AppCredentials, App: app.audited(), From: onOff(was)}
	if asked.TakeBack {
		// The app's own accounts are the administrator's, not given by anyone.
		gone, unkept := service.db.ExecContext(ctx, `DELETE FROM person_credentials WHERE app_id = ? AND user_id <> ?`, app.manifest.ID, noOne)
		if err = unkept; err == nil {
			count, _ := gone.RowsAffected()
			line.What, line.From, line.To = account.AppCredentialsTakenBack, "0", strconv.FormatInt(count, 10)
		}
	} else {
		line.To = onOff(*asked.Enabled)
		err = letPeopleGive(ctx, service.db, app.manifest.ID, asked.Enabled, identity.UserID)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "credentials_unsaved", "It wasn't saved.")
		return
	}
	service.turned(ctx, identity.UserID, line)
	service.answerConnections(response, ctx, app, identity, nil)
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
	// Account is whose account the one given is, as its person typed it
	// (givenAs): Leafen's window alone is told, and never the app.
	Account string `json:"account,omitempty"`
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
	list := service.credentialsOf(ctx, app, identity.UserID, language)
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
	credential, declared := app.manifest.credentialNamed(request.PathValue("key"))
	if !declared || credential.Owner == ownerApp {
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
	if refused := service.anotherCredential(ctx, app, credential, identity.UserID); refused != nil {
		refuseAs(response, refused)
		return
	}
	if refused := service.keepCredential(ctx, app, identity.UserID, credential, given.Values); refused != nil {
		refuseAs(response, refused)
		return
	}
	cutShut(app.manifest.ID)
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
	cutShut(app.manifest.ID)
	answer(response, map[string]any{"ok": true})
}

// credentialRefusal is the answer to what a person typed that isn't the
// credential's every field and nothing else: which field, why in a word the
// window says in their language (outbound.WhyNotCredential), and never what was
// typed. Nil for one that is.
func credentialRefusal(credential credentialPart, values map[string]string) map[string]any {
	keys := []string{}
	for _, field := range credential.Fields {
		keys = append(keys, field.Key)
		if why, says := outbound.WhyNotCredential(values[field.Key], field.Secret); why != "" {
			refused := refusalBody("credential_invalid", "values."+field.Key+" "+says)
			refused["field"], refused["why"] = field.Key, why
			return refused
		}
	}
	for key := range values {
		if !slices.Contains(keys, key) {
			return refusalBody("credential_invalid", fmt.Sprintf("values.%s isn't one of the fields %s takes: %s", key, credential.Key, strings.Join(keys, ", ")))
		}
	}
	return nil
}

// dropConnections forgets what was set and given for an app as it is
// removed: a later install asks for them again. The last number each list of
// addresses gave stays with the app's data, which may hold it (keepLine).
func dropConnections(ctx context.Context, tx *sql.Tx, appID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM app_settings WHERE app_id = ? AND substr(key, -1) <> '`+listAt+`'`, appID); err != nil {
		return err
	}
	for _, table := range []string{"app_credential_policy", "person_credentials", "hook_addresses", "hook_policy"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE app_id = ?`, appID); err != nil {
			return err
		}
	}
	return nil
}

// socketOutcome is how a connection ended, in the kinds a call through the
// relay ends in, for the administrator's record: one that opened is
// "connected" however it closed, one refused before it opened "denied" (or
// "unset", an address the administrator hasn't set), one whose server turned
// the account away "login", one whose certificate isn't one to trust
// "certificate", one that broke "failed".
func socketOutcome(outcome string) string {
	switch {
	case outcome == "not approved":
		return "denied"
	case outcome == "not set":
		return "unset"
	case outcome == "login refused":
		return "login"
	case outcome == outbound.OutcomeCertificate:
		return outbound.OutcomeCertificate
	case strings.HasPrefix(outcome, "closed"):
		return "connected"
	}
	return "failed"
}
