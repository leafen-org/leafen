package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Apps the administrators look at first: where only they install apps, a member
// asks for one, and they approve it — for everyone, as long as it asks for no
// more than it did — or restrict it, which keeps it out even where everyone
// installs apps.

func (w *web) registerAppApprovals(api *slackapi.API) {
	api.Handle(appsRequestsAddMethod, changing(w.appAsked))
	api.Handle("admin.apps.requests.list", reading(w.appPolicies("requested")))
	api.Handle("admin.apps.approved.list", reading(w.appPolicies("approved")))
	api.Handle("admin.apps.restricted.list", reading(w.appPolicies("restricted")))
	api.Handle("admin.apps.requests.cancel", changing(w.appAskCanceled))
	api.Handle("admin.apps.approve", changing(w.appDecided("approved")))
	api.Handle("admin.apps.restrict", changing(w.appDecided("restricted")))
	api.Handle("admin.apps.clearResolution", changing(w.appDecided("")))
	api.Handle("admin.apps.uninstall", changing(w.adminUninstall))
	w.registerOrgApps(api)
	w.registerAppAccess(api)
}

// mayInstall refuses whoever may not install an app that asks for scopes, for
// its bot and for people, in their workspace.
func (w *web) mayInstall(ctx context.Context, me caller, app string, bot, user []string) error {
	if err := w.mayGiveMore(ctx, me, app, bot); err != nil {
		return err
	}
	scopes := slices.Concat(bot, user)
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil || isAdmin(person.Role) {
		return err
	}
	said, err := me.data.AppPolicyOf(ctx, me.workspace.ID, app)
	if err != nil {
		return err
	}
	switch {
	case said.Status == "restricted":
		return slackapi.Refuse("app_restricted")
	case said.Status == "approved" && within(scopes, said.Scopes):
		return nil
	}
	if err := w.allowed(ctx, me, false, func(set rules) string { return set.Apps }); err != nil {
		refusal := &slackapi.Error{}
		if errors.As(err, &refusal) && refusal.Code == "restricted_action" {
			return slackapi.Refuse("app_approval_required")
		}
		return err
	}
	return nil
}

// askedScopes are all a manifest asks for, for its bot and for people.
func askedScopes(manifest appdoc.Manifest) []string {
	return slices.Concat(manifest.OAuth.Scopes.Bot, manifest.OAuth.Scopes.User)
}

// appHere is an app of the caller's organization, whoever looks after it.
func (w *web) appHere(ctx context.Context, me caller, id string) (store.App, appdoc.Manifest, error) {
	manifest := appdoc.Manifest{}
	app, err := me.data.AppByID(ctx, id)
	if err == nil && (app.Deleted || app.Org != me.workspace.Org) {
		err = store.ErrNotFound
	}
	if err != nil {
		return app, manifest, found(err, "invalid_app_id")
	}
	return app, manifest, json.Unmarshal([]byte(app.Manifest), &manifest)
}

// appAsked is a member asking the administrators for an app.
func (w *web) appAsked(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return nil, err
	}
	app, manifest, err := w.appHere(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, err
	}
	scopes := askedScopes(manifest)
	refusal := &slackapi.Error{}
	if err := w.mayInstall(ctx, me, app.ID, manifest.OAuth.Scopes.Bot, manifest.OAuth.Scopes.User); err == nil {
		return nil, slackapi.Refuse("already_allowed")
	} else if !errors.As(err, &refusal) || refusal.Code != "app_approval_required" {
		return nil, err
	}
	reason := strings.TrimSpace(arg(call, "message"))
	if len([]rune(reason)) > 1000 {
		return nil, slackapi.Refuse("message_too_long")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.AskApp(store.AppPolicy{Org: me.workspace.Org, Workspace: me.workspace.ID, App: app.ID, Scopes: scopes,
			RequestedBy: me.user.PK, Reason: reason, CreatedAt: w.now().Unix()})
	}); err != nil {
		return nil, err
	}
	w.toAdministrators(ctx, me, realtime.Event{"type": "app_requested", "app_request": map[string]any{"app": map[string]any{"id": app.ID, "name": app.Name}}})
	return slackapi.Result{}, nil
}

// appRequestID is a request's ID as the Web API writes one, and back.
func appRequestID(id int64) string { return "Ar" + strconv.FormatInt(id, 10) }

func appRequestArg(call *slackapi.Call) (int64, bool) {
	number, found := strings.CutPrefix(arg(call, "request_id"), "Ar")
	id, err := strconv.ParseInt(number, 10, 64)
	return id, found && err == nil
}

func (w *web) appPolicies(status string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		after, _ := strconv.Atoi(arg(call, "cursor"))
		limit, err := number(call, "limit", 100)
		if err != nil || limit < 1 || limit > 1000 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		list, err := me.data.AppPolicies(ctx, me.workspace.ID, status, max(0, after), limit+1)
		if err != nil {
			return nil, err
		}
		next := ""
		if len(list) > limit {
			list, next = list[:limit], strconv.Itoa(max(0, after)+limit)
		}
		objects := []map[string]any{}
		for _, one := range list {
			app, manifest, err := w.appHere(ctx, me, one.App)
			refusal := &slackapi.Error{}
			if errors.As(err, &refusal) {
				continue // deleted since
			}
			if err != nil {
				return nil, err
			}
			scopes := []map[string]any{}
			for _, name := range one.Scopes {
				kind := "user"
				if slices.Contains(manifest.OAuth.Scopes.Bot, name) {
					kind = "bot"
				}
				scopes = append(scopes, map[string]any{"name": name, "token_type": kind})
			}
			object := map[string]any{"app": appObject(app, manifest), "scopes": scopes}
			people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.RequestedBy, one.DecidedBy})
			if err != nil {
				return nil, err
			}
			if status == "requested" {
				object["id"], object["message"], object["date_created"] = appRequestID(one.ID), one.Reason, one.CreatedAt
				object["team"] = map[string]any{"id": me.workspace.ID, "name": me.workspace.Name, "domain": me.workspace.Domain}
				object["user"] = map[string]any{"id": people[one.RequestedBy].ID, "name": people[one.RequestedBy].RealName}
				if said, err := me.data.AppPolicyOf(ctx, me.workspace.ID, one.App); err != nil {
					return nil, err
				} else if said.Status != "" {
					object["previous_resolution"] = map[string]any{"status": said.Status, "scopes": said.Scopes}
				}
			} else {
				object["date_updated"] = one.DecidedAt
				object["last_resolved_by"] = map[string]any{"actor_type": "user", "actor_id": people[one.DecidedBy].ID}
			}
			objects = append(objects, object)
		}
		name := map[string]string{"requested": "app_requests", "approved": "approved_apps", "restricted": "restricted_apps"}[status]
		return slackapi.Result{name: objects, "response_metadata": map[string]any{"next_cursor": next}}, nil
	}
}

// appDecided says yes to an app or keeps it out, named itself or by a
// request for it; "" takes back what was said.
func (w *web) appDecided(status string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		one := store.AppPolicy{App: arg(call, "app_id")}
		if arg(call, "request_id") != "" {
			id, ok := appRequestArg(call)
			if !ok {
				return nil, slackapi.Refuse("request_not_found")
			}
			if one, err = me.data.AppRequest(ctx, me.workspace.ID, id); err != nil {
				return nil, found(err, "request_not_found")
			}
		}
		app, manifest, err := w.appHere(ctx, me, one.App)
		if err != nil {
			return nil, err
		}
		if len(one.Scopes) == 0 {
			one.Scopes = askedScopes(manifest)
		}
		one.Org, one.Workspace, one.App, one.Status = me.workspace.Org, me.workspace.ID, app.ID, status
		one.DecidedBy, one.DecidedAt = me.user.PK, w.now().Unix()
		action := map[string]string{"approved": "app_approved", "restricted": "app_restricted", "": "app_resolution_cleared"}[status]
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.DecideApp(one); err != nil {
				return err
			}
			return w.audit(writer, me, action, map[string]any{"type": "app", "app": map[string]any{"id": app.ID, "name": app.Name}}, nil)
		}); err != nil {
			return nil, err
		}
		w.sendToWorkspace(ctx, me, appsChangedTold())
		return slackapi.Result{}, nil
	}
}

func (w *web) appAskCanceled(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	id, ok := appRequestArg(call)
	if !ok {
		return nil, slackapi.Refuse("request_not_found")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.CancelApp(me.workspace.ID, id, me.user.PK, w.now())
	}); err != nil {
		return nil, found(err, "request_not_found")
	}
	w.sendToWorkspace(ctx, me, appsChangedTold())
	return slackapi.Result{}, nil
}

// adminUninstall takes an app out of the workspace — one installed over the
// whole organization out of it alone, or, as its administrators name the
// organization (enterprise_id), out of the whole of it.
func (w *web) adminUninstall(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	installation, err := installationOf(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, found(err, "app_not_installed")
	}
	if installation.Workspace == "" && arg(call, "enterprise_id") != me.workspace.Org {
		if !installation.Covers(me.workspace.ID) {
			return nil, slackapi.Refuse("app_not_installed")
		}
		return slackapi.Result{}, w.changeTeams(ctx, me, installation, []store.Workspace{me.workspace}, false)
	}
	if installation.Workspace == "" {
		if me, err = w.orgAdmin(ctx, call); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{}, w.uninstall(ctx, me, uninstalledByUser, mayTakeOut, installation)
}
