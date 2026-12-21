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

// Apps, the same as Slack's: made from a manifest — one written for Slack is
// taken as it is —, installed into a workspace with a bot of their own, and
// calling the messenger's Web API with the tokens they are given. Slack's
// apps.manifest.* are here under their names; looking after an app, which
// Slack does on a site of its own, is by methods whose names and shapes are
// ours.
func (w *web) registerApps(api *slackapi.API) {
	api.Tokens = w.tokenCaller
	api.Handle("apps.manifest.validate", reading(w.manifestValidate))
	api.Handle("apps.manifest.create", changing(w.manifestCreate))
	api.Handle("apps.manifest.update", changing(w.manifestUpdate))
	api.Handle("apps.manifest.export", reading(w.manifestExport))
	api.Handle("apps.manifest.delete", changing(w.manifestDelete))
	api.Handle("apps.icon.set", slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: photoMost + 1<<20, Run: w.appsIconSet})
	api.Handle("apps.connectManager", changing(w.connectManager))
	api.Handle("apps.managedInstall", changing(w.managedInstall))
	api.Handle("apps.managed.teamAccess.revoke", changing(w.managedRevoke))
	api.Handle("apps.managed.permissions.set", changing(w.managedPermissions))
	api.Handle("apps.disconnectManager", changing(w.disconnectManager))
	api.Handle("apps.list", reading(w.appsList))
	api.Handle("apps.info", reading(w.appsInfo))
	api.Handle("apps.install", changing(w.appsInstall))
	api.Handle("apps.remove", changing(w.appsRemove))
	api.Handle("apps.secrets.renew", changing(w.appsSecretsRenew))
	w.registerAppLevelTokens(api)
	api.Handle("apps.webhooks.create", changing(w.appsWebhooksCreate))
	api.Handle("apps.webhooks.delete", changing(w.appsWebhooksDelete))
	api.Handle("apps.collaborators.list", reading(w.appsCollaborators))
	api.Handle("apps.collaborators.add", changing(w.appsCollaborator(true)))
	api.Handle("apps.collaborators.remove", changing(w.appsCollaborator(false)))
	api.Handle("apps.collaborators.set", changing(w.appsCollaboratorsSet))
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
	workspace, err := w.workspaceOf(ctx, data, installation)
	if err != nil {
		return nil, err
	}
	me := caller{data: data.WithinInstallation(installation), workspace: workspace, app: installation.App, installation: installation, function: kept.Function}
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
	w.placeOrgCalls(ctx, found, me)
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

// badManifest is a manifest refused with everything wrong in it.
func badManifest(problems []appdoc.Problem) (slackapi.Result, error) {
	return slackapi.Result{"errors": problems}, slackapi.Refuse("invalid_manifest")
}

func (w *web) manifestValidate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.people.member(ctx, call); err != nil {
		return nil, err
	}
	_, problems, err := manifestArg(call)
	if err == nil && len(problems) > 0 {
		return badManifest(problems)
	}
	return slackapi.Result{"errors": []appdoc.Problem{}}, err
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
	if team := arg(call, "team_id"); team != "" && team != me.workspace.ID && me.app == "" && me.bot == "" {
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
		return badManifest(problems)
	}
	app := store.App{Org: me.workspace.Org, CreatedBy: me.user.PK, CreatedAt: w.now().Unix()}
	credentials, err := newCredentials(me.data, &app)
	if err != nil {
		return nil, err
	}
	if err := w.saveApp(ctx, me, app, manifest); err != nil {
		return nil, err
	}
	return slackapi.Result{"app_id": app.ID, "credentials": credentials, "oauth_authorize_url": Prefix + "oauth/v2/authorize?client_id=" + app.ClientID}, nil
}

// app is the app a call names, as someone who looks after it or an admin.
func (w *web) app(ctx context.Context, call *slackapi.Call) (caller, store.App, appdoc.Manifest, error) {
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
	look, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return me, app, manifest, err
	}
	if !admin && !slices.Contains(look, me.user.PK) {
		return me, app, manifest, slackapi.Refuse("no_permission")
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
	if len(problems) > 0 {
		return badManifest(problems)
	}
	if manifest.Settings.Events.URL != was.Settings.Events.URL {
		app.VerifiedURL = ""
	}
	if err := w.saveApp(ctx, me, app, manifest); err != nil {
		return nil, err
	}
	more := !within(manifest.OAuth.Scopes.Bot, was.OAuth.Scopes.Bot) || !within(manifest.OAuth.Scopes.User, was.OAuth.Scopes.User)
	return slackapi.Result{"app_id": app.ID, "permissions_updated": more}, nil
}

// within says whether every word of a list is in another.
func within(list, other []string) bool {
	return !slices.ContainsFunc(list, func(one string) bool { return !slices.Contains(other, one) })
}

func (w *web) manifestExport(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	_, _, manifest, err := w.app(ctx, call)
	return slackapi.Result{"manifest": manifest}, err
}

func (w *web) manifestDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	// The organization's other apps hear of it while it is still listed, and
	// the app that manages it.
	w.tellAppDeleted(ctx, me, app)
	w.tellManagerDeleted(ctx, me.data, app)
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return w.deleteApp(ctx, writer, me, app.ID) }); err != nil {
		return nil, err
	}
	w.apps.forget()
	w.apps.dropSockets(app.ID)
	return slackapi.Result{}, w.appsChanged(ctx, me)
}

// appObject is an app as its line in a list shows it.
func appObject(app store.App, manifest appdoc.Manifest) map[string]any {
	object := map[string]any{"id": app.ID, "name": app.Name, "description": manifest.Display.Description, "long_description": manifest.Display.LongDescription,
		"background_color": manifest.Display.BackgroundColor, "created": app.CreatedAt, "updated": app.UpdatedAt,
		"home": manifest.Features.AppHome.Home, "messages": manifest.Features.AppHome.Messages, "messages_read_only": manifest.Features.AppHome.ReadOnly, "assistant": manifest.Features.Assistant != nil,
		"user_connections": manifest.Features.UserConnections != nil && manifest.Features.UserConnections.Enabled, "code_channels": codeChannelsOn(manifest)}
	// An agent's Messages tab says what it is, what to ask it and what it does.
	if agent := manifest.Features.Agent; agent != nil {
		tasks := manifest.Features.AppHome.Tasks == nil || *manifest.Features.AppHome.Tasks
		object["agent"] = map[string]any{"description": agent.Description, "suggested_prompts": agent.Prompts, "actions": agent.Actions, "tasks": tasks}
	}
	return object
}

// appsList are the organization's apps: each with where it is installed and
// whether the caller looks after it, and what those here offer people.
func (w *web) appsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	apps, err := me.data.Apps(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	installations, err := me.data.Installations(ctx, me.workspace.Org, "")
	if err != nil {
		return nil, err
	}
	bots := []int64{}
	for _, one := range installations {
		bots = append(bots, one.BotUser)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, bots)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, app := range apps {
		manifest := appdoc.Manifest{}
		_ = json.Unmarshal([]byte(app.Manifest), &manifest)
		object := appObject(app, manifest)
		look, err := me.data.Collaborators(ctx, app.ID)
		if err != nil {
			return nil, err
		}
		manages := isAdmin(person.Role) || slices.Contains(look, me.user.PK)
		object["can_manage"] = manages
		for _, one := range installations {
			if one.App == app.ID && one.Covers(me.workspace.ID) {
				object["is_installed"] = true
				if bot, ok := people[one.BotUser]; ok {
					object["bot_user"], object["image"] = bot.ID, photoURL(bot.Profile)
				}
			}
		}
		// One nobody here uses is its makers' alone.
		if manages || object["is_installed"] == true {
			objects = append(objects, object)
		}
	}
	commands, shortcuts, err := me.data.Commands(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	offered, entries := []map[string]any{}, []map[string]any{}
	for _, one := range commands {
		offered = append(offered, map[string]any{"app_id": one.App, "command": one.Command, "description": one.Description, "usage_hint": one.UsageHint})
	}
	for _, one := range shortcuts {
		entries = append(entries, map[string]any{"app_id": one.App, "callback_id": one.Callback, "type": one.Kind, "name": one.Name, "description": one.Description})
	}
	steps, err := w.appStepObjects(ctx, me)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"apps": objects, "commands": offered, "shortcuts": entries, "steps": steps}, nil
}

// appsInfo is an app as whoever looks after it sees it, its secrets with it.
func (w *web) appsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if result, guest, err := w.guestAppInfo(ctx, call); guest || err != nil {
		return result, err
	}
	me, app, manifest, err := w.app(ctx, call)
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) && refusal.Code == "no_permission" {
		// Whoever uses it reads what it is, nothing of how it is made.
		if one, err := w.used(ctx, me, app.ID); err == nil {
			return slackapi.Result{"app": appObject(one.app, one.manifest)}, nil
		}
	}
	if err != nil {
		return nil, err
	}
	object := appObject(app, manifest)
	object["manifest"], object["can_manage"], object["bot_default_name"] = manifest, true, appdoc.Username(manifest.BotName())
	if err := keptAgent(ctx, me, app, manifest, object); err != nil {
		return nil, err
	}
	object["credentials"] = w.credentials(app)
	object["is_verified"] = app.VerifiedURL != "" && app.VerifiedURL == manifest.Settings.Events.URL
	if err := w.appLevelInfo(ctx, me, app, object); err != nil {
		return nil, err
	}
	look, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, look)
	if err != nil {
		return nil, err
	}
	after := []string{}
	for _, user := range look {
		if person, ok := people[user]; ok {
			after = append(after, person.ID)
		}
	}
	object["collaborators"] = after
	refusal = &slackapi.Error{}
	if err := w.mayInstall(ctx, me, app.ID, askedScopes(manifest)); errors.As(err, &refusal) {
		object["may_not_install"] = refusal.Code
		if object["is_requested"], err = me.data.AppRequestOf(ctx, me.workspace.ID, app.ID, me.user.PK); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	w.orgInstallInfo(ctx, me, manifest, object)
	installation, err := installationOf(ctx, me, app.ID)
	if errors.Is(err, store.ErrNotFound) {
		return slackapi.Result{"app": object}, nil
	} else if err != nil {
		return nil, err
	}
	place := map[string]any{"id": installation.ID, "installed": installation.InstalledAt, "bot_id": installation.Bot, "bot_scopes": installation.BotScopes, "user_scopes": installation.UserScopes,
		"is_org": installation.Workspace == "", "team_ids": installation.Places(), "is_behind": !within(manifest.OAuth.Scopes.Bot, installation.BotScopes) || !within(manifest.OAuth.Scopes.User, installation.UserScopes)}
	bots, err := me.data.PeopleByPK(ctx, me.workspace, []int64{installation.BotUser})
	if err != nil {
		return nil, err
	}
	if bot, ok := bots[installation.BotUser]; ok {
		place["bot_user"], object["image"] = bot.ID, photoURL(bot.Profile)
	}
	hooks, err := w.hookLines(ctx, me, installation.ID)
	if err != nil {
		return nil, err
	}
	place["webhooks"] = hooks
	object["installation"] = place
	return slackapi.Result{"app": object}, nil
}

// deliveryLife is how long what an app was told is remembered.
const deliveryLife = 3 * 24 * time.Hour
