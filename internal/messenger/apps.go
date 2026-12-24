package messenger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Apps: made from a manifest — one written for Slack is taken as it is —,
// installed into a workspace with a bot of their own, and calling the
// messenger's Web API with the tokens they are given. The Web API's
// apps.manifest.* are here under their names; looking after an app is by
// methods whose names and shapes are ours.
func (w *web) registerApps(api *slackapi.API) {
	api.Tokens = w.tokenCaller
	api.Address = w.service.clientAddress
	api.Handle(appsManifestValidateMethod, reading(w.manifestValidate))
	api.Handle(appsManifestCreateMethod, changing(w.manifestCreate))
	api.Handle(appsManifestUpdateMethod, changing(w.manifestUpdate))
	api.Handle(appsManifestExportMethod, reading(w.manifestExport))
	api.Handle(appsManifestDeleteMethod, changing(w.manifestDelete))
	api.Handle(appsIconSetMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: photoMost + 1<<20, Run: w.appsIconSet})
	api.Handle(appsConnectManagerMethod, changing(w.connectManager))
	api.Handle(appsManagedInstallMethod, changing(w.managedInstall))
	api.Handle(appsManagedTeamAccessRevokeMethod, changing(w.managedRevoke))
	api.Handle(appsManagedPermissionsSetMethod, changing(w.managedPermissions))
	api.Handle(appsDisconnectManagerMethod, changing(w.disconnectManager))
	api.Handle(appsListMethod, reading(w.appsList))
	api.Handle(appsInfoMethod, reading(w.appsInfo))
	api.Handle(appsInstallMethod, changing(w.appsInstall))
	api.Handle(appsRemoveMethod, changing(w.appsRemove))
	api.Handle(appsSecretsRenewMethod, changing(w.appsSecretsRenew))
	w.registerAppLevelTokens(api)
	api.Handle(appsWebhooksCreateMethod, changing(w.appsWebhooksCreate))
	api.Handle(appsWebhooksDeleteMethod, changing(w.appsWebhooksDelete))
	api.Handle(appsCollaboratorsListMethod, reading(w.appsCollaborators))
	api.Handle(appsCollaboratorsAddMethod, changing(w.appsCollaborator(true)))
	api.Handle(appsCollaboratorsRemoveMethod, changing(w.appsCollaborator(false)))
	api.Handle(appsCollaboratorsSetMethod, changing(w.appsCollaboratorsSet))
}

// newSecret is a secret no one can guess, after what it begins with.
func newSecret(prefix string, bytes int) string {
	raw := make([]byte, bytes)
	_, _ = rand.Read(raw)
	return prefix + hex.EncodeToString(raw)
}

// tokenCaller finds who an app's token calls as: its bot, or the person it
// acts for, in the workspace it was installed into and of what is there.
func (w *web) tokenCaller(ctx context.Context, token string) (*slackapi.Token, error) {
	data := w.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	kept, err := data.TokenByValue(ctx, token)
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("invalid_auth")
	} else if err != nil {
		return nil, err
	}
	if kept.Revoked {
		return nil, slackapi.Refuse("token_revoked")
	}
	if kept.Expires != 0 && kept.Expires <= w.now().Unix() {
		return nil, slackapi.Refuse("token_expired")
	}
	if kept.Kind == "config" {
		return w.configCaller(ctx, data, kept)
	}
	// A refresh token is for its own method, where its app proves itself: it
	// calls as nobody.
	if kept.Kind != "bot" && kept.Kind != "user" && kept.Kind != "app" {
		return nil, slackapi.Refuse("invalid_auth")
	}
	found := &slackapi.Token{Bot: kept.Kind == "bot", Scopes: map[string]bool{}, App: kept.Kind == "app"}
	for _, scope := range kept.Scopes {
		found.Scopes[scope] = true
	}
	if found.App {
		return w.appLevelCaller(ctx, data, token, kept, found)
	}
	installation, err := data.InstallationByID(ctx, kept.Installation)
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("account_inactive")
	} else if err != nil {
		return nil, err
	}
	// An app kept to some addresses is used from them alone (app_token_ips.go).
	if err := w.tokenFrom(ctx, data, installation.App); err != nil {
		return nil, err
	}
	reaches := installation
	if !found.Bot {
		if reaches, err = reachesFor(ctx, data, installation, kept.User); err != nil {
			return nil, err
		}
	}
	workspace, err := w.workspaceOf(ctx, data, reaches)
	if err != nil {
		return nil, err
	}
	me := caller{data: data.WithinInstallation(reaches), workspace: workspace, app: installation.App, installation: installation, function: kept.Function}
	if found.Bot {
		people, err := data.PeopleByPK(ctx, workspace, []int64{installation.BotUser})
		if err != nil {
			return nil, err
		}
		me.user, me.bot = store.User{PK: installation.BotUser, ID: people[installation.BotUser].ID}, installation.Bot
	} else {
		// Whom it acts for may still act.
		as, err := w.callerOf(ctx, data, workspace.ID, kept.User)
		if err != nil {
			return nil, err
		}
		me.user, me.account = as.user, as.account
		if paused, err := data.AccessPaused(ctx, workspace.Org, kept.User); err != nil || paused {
			return nil, errors.Join(err, slackapi.Refuse("access_paused"))
		}
	}
	found.As = me
	// One over a whole organization is placed where each call names.
	w.placeOrgCalls(ctx, found, me, reaches)
	return found, nil
}

// appCaller is a call made with an app's own token (xapp-…), which only
// opens its connection.
type appCaller struct {
	data *store.Store
	app  string
}

// manifestArg reads a call's manifest, in JSON or YAML.
func manifestArg(call *slackapi.Call) (appdoc.Manifest, []appdoc.Problem, error) {
	text := arg(call, "manifest")
	if text == "" {
		if given, ok := call.Args["manifest"].(map[string]any); ok {
			encoded, err := json.Marshal(given)
			if err != nil {
				return appdoc.Manifest{}, nil, slackapi.Refuse("invalid_manifest")
			}
			text = string(encoded)
		}
	}
	if text == "" {
		return appdoc.Manifest{}, nil, slackapi.Refuse("invalid_arguments")
	}
	manifest, problems := appdoc.Read(text)
	return manifest, problems, nil
}

// badManifest is a manifest refused with everything wrong in it, and what
// Slack's manifest editor warns of in it where that is said too.
func badManifest(problems, warnings []appdoc.Problem) (slackapi.Result, error) {
	return slackapi.Answer(manifestProblemsWire{Errors: problems, Warnings: warnings}), slackapi.Refuse("invalid_manifest")
}

func (w *web) manifestValidate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.people.member(ctx, call); err != nil {
		return nil, err
	}
	manifest, problems, err := manifestArg(call)
	if err == nil && arg(call, "app_id") != "" {
		// Read as the next of an app named, as the Web API's validate does.
		_, _, was, err := w.app(ctx, call)
		if err != nil {
			return nil, err
		}
		problems = asNext(manifest, problems, was)
	}
	if err == nil && len(problems) > 0 {
		return badManifest(problems, manifest.Warnings())
	}
	// What was read is said back as the app would be made of it — a manifest
	// pasted in YAML reviewed as JSON, before it is made — with what Slack's
	// manifest editor warns of in it without refusing it.
	return slackapi.Answer(manifestValidateAnswer{Errors: []appdoc.Problem{}, Manifest: manifest, Warnings: manifest.Warnings()}), err
}

// appMaker is a call's caller as someone who may make and install apps: any
// member (guests never come this far — guests.go).
func (w *web) appMaker(ctx context.Context, call *slackapi.Call) (caller, bool, error) {
	me, role, err := w.inviter(ctx, call)
	if err != nil {
		return me, false, err
	}
	// One of the person's workspaces named (team_id): the app is made,
	// installed and looked after there, by their role there.
	if team := arg(call, "team_id"); team != "" && team != me.workspace.ID && me.app == "" && me.bot == "" && !overOrg(me, call) {
		place, in := me.in(team)
		if !in {
			return me, false, slackapi.Refuse("team_access_not_granted")
		}
		me.workspace = place
		person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
		if err != nil {
			return me, false, err
		}
		if person.Role == "" {
			return me, false, slackapi.Refuse("user_is_restricted")
		}
		role = person.Role
	}
	return me, isAdmin(role), nil
}

func (w *web) manifestCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return nil, err
	}
	manifest, problems, err := manifestArg(call)
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return badManifest(problems, nil)
	}
	app := store.App{Org: me.workspace.Org, CreatedBy: me.user.PK, CreatedAt: w.now().Unix()}
	credentials, err := newCredentials(me.data, &app)
	if err != nil {
		return nil, err
	}
	if err := w.saveApp(ctx, me, app, manifest); err != nil {
		return nil, err
	}
	return slackapi.Answer(manifestCreateAnswer{AppID: app.ID, Credentials: credentials, OAuthAuthorizeURL: Prefix + "oauth/v2/authorize?client_id=" + app.ClientID,
		Warnings: manifest.Warnings()}), nil
}

// app is the app a call names, by someone who may see how it is made and change
// it (mayTend).
func (w *web) app(ctx context.Context, call *slackapi.Call) (caller, store.App, appdoc.Manifest, error) {
	return w.appNamed(ctx, call, func(all []store.Standing, _ bool) error { return mayTend(all, nil) })
}

// appOverseen is the app a call names, by someone who may see and end whom it is
// open to (mayOversee).
func (w *web) appOverseen(ctx context.Context, call *slackapi.Call) (caller, store.App, appdoc.Manifest, error) {
	return w.appNamed(ctx, call, func(all []store.Standing, _ bool) error { return mayOversee(all, nil) })
}

// appLeaving is the app a call takes out of somewhere: whoever looks after it,
// whatever they are now, an administrator of its organization and one of the
// workspace the call is made in may name it, each place it is then asked of saying whether they may there
// (mayTakeOut).
func (w *web) appLeaving(ctx context.Context, call *slackapi.Call) (caller, store.App, appdoc.Manifest, error) {
	return w.appNamed(ctx, call, func(all []store.Standing, admin bool) error {
		if admin || slices.ContainsFunc(all, func(at store.Standing) bool { return at.LooksAfter }) {
			return nil
		}
		return mayOversee(all, nil)
	})
}

// appNamed is the app a call names, by someone who may, by what they are where
// it is installed and whether they administer the workspace the call is made in.
func (w *web) appNamed(ctx context.Context, call *slackapi.Call, may func(all []store.Standing, admin bool) error) (caller, store.App, appdoc.Manifest, error) {
	// An app's token: the apps it manages (app_managers.go); a configuration token is its person.
	if call.Token != nil && !call.Token.Config {
		return w.managedApp(ctx, call)
	}
	manifest := appdoc.Manifest{}
	me, admin, err := w.appMaker(ctx, call)
	if err != nil {
		return me, store.App{}, manifest, err
	}
	app, err := me.data.AppByID(ctx, arg(call, "app_id"))
	if err == nil && (app.Deleted || app.Org != me.workspace.Org) {
		err = store.ErrNotFound
	}
	if err != nil {
		return me, app, manifest, found(err, "invalid_app_id")
	}
	all, err := me.data.Standings(ctx, app.ID, me.user.PK)
	if err == nil {
		err = may(all, admin)
	}
	if err != nil {
		return me, app, manifest, err
	}
	if overOrg(me, call) {
		if me, err = w.whereInstalled(ctx, me, app.ID, slices.ContainsFunc(all, func(at store.Standing) bool { return at.LooksAfter })); err != nil {
			return me, app, manifest, err
		}
	}
	return me, app, manifest, json.Unmarshal([]byte(app.Manifest), &manifest)
}

func (w *web) manifestUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, was, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	manifest, problems, err := manifestArg(call)
	if err != nil {
		return nil, err
	}
	if problems = asNext(manifest, problems, was); len(problems) > 0 {
		return badManifest(problems, nil)
	}
	if manifest.Settings.Events.URL != was.Settings.Events.URL {
		app.VerifiedURL = ""
	}
	if err := w.saveApp(ctx, me, app, manifest); err != nil {
		return nil, err
	}
	more := !within(manifest.OAuth.Scopes.Bot, was.OAuth.Scopes.Bot) || !within(manifest.OAuth.Scopes.User, was.OAuth.Scopes.User)
	return slackapi.Answer(manifestUpdateAnswer{AppID: app.ID, PermissionsUpdated: more, Warnings: manifest.Warnings()}), nil
}

// asNext is what is wrong with a manifest read as an app's next, given its
// last: what it may no longer change, and the rest read as it stays — its
// PKCE on. One that couldn't be read at all is only that.
func asNext(manifest appdoc.Manifest, problems []appdoc.Problem, was appdoc.Manifest) []appdoc.Problem {
	if len(problems) == 1 && problems[0].Pointer == "/" {
		return problems
	}
	changed := manifest.Changed(was)
	if len(changed) > 0 {
		kept := manifest
		kept.OAuth.PKCE = true
		problems = kept.Check()
	}
	// A built-in function that lacks a scope, and functions without the settings they need, are refused
	// as they are put in: what the app had so before doesn't keep the rest of it from being changed.
	if had := was.Check(); len(had) > 0 {
		problems = slices.DeleteFunc(problems, func(one appdoc.Problem) bool {
			later := one.Code == appdoc.MissingBuiltinScopes || one.Pointer == appdoc.FunctionEventAt || one.Pointer == appdoc.FunctionOrgAt
			return later && slices.Contains(had, one)
		})
	}
	return append(problems, changed...)
}

// within says whether every word of a list is in another.
func within(list, other []string) bool {
	return !slices.ContainsFunc(list, func(one string) bool { return !slices.Contains(other, one) })
}

func (w *web) manifestExport(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	_, _, manifest, err := w.app(ctx, call)
	return slackapi.Answer(manifestExportAnswer{Manifest: manifest}), err
}

func (w *web) manifestDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	// An app that manages it deletes it with a token of its own (managedApp).
	if err == nil && me.app == "" {
		err = mayTend(me.data.Standings(ctx, app.ID, me.user.PK))
	}
	if err != nil {
		return nil, err
	}
	// The organization's other apps hear of it while it is still listed, and
	// the app that manages it.
	w.tellAppDeleted(ctx, me, app)
	w.tellManagerDeleted(ctx, me.data, app)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		// Asked again as it is written: it may be in another place by now.
		if me.app == "" {
			if err := mayTend(writer.Standings(app.ID, me.user.PK)); err != nil {
				return err
			}
		}
		if err := w.deleteApp(ctx, writer, me, app.ID); err != nil {
			return err
		}
		return w.auditApp(writer, me, app, "app_deleted", nil)
	}); err != nil {
		return nil, err
	}
	w.apps.forget()
	w.apps.dropSockets(app.ID, "link_disabled")
	return slackapi.Result{}, w.appsChanged(ctx, me)
}

// deliveryLife is how long what an app was told is remembered.
const deliveryLife = 3 * 24 * time.Hour
