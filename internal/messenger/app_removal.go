package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who may see how an app is made and change it (mayTend), who may see whom it is
// open to and end that (mayOversee), who may say for its whole organization who
// uses it and how it connects (maySayForAll), who may take it out of a place it is
// in (mayTakeOut), and taking it out.
//
// What an app hears in every workspace it is in goes where its settings say, and
// whoever reads its secrets or gives it a token hears it too: so its settings are
// for whoever looks after it, and for the administrators of a place it is in only
// while they administer each of them. The organization's administrators see and
// end what it is open to, and take it over once nobody looks after it
// (app_access.go), but don't read its secrets before that. Taking it out is asked
// of each installation by itself, in the write that ends it, whichever way it is
// taken out — from the app's settings or the administrators' pages, by the Slack
// CLI, or with the app as it is deleted. One that may not be keeps them all.

// looksNow says whether someone looks after an app now: one of those who do, while
// they are a member, not a guest, of a workspace it is in, or administer its
// organization.
func looksNow(at store.Standing) bool {
	return at.LooksAfter && (at.Member || isAdmin(at.OrgRole))
}

// mayTend refuses whoever may not see an app's settings, secrets, tokens and
// logs, nor change it or end it everywhere: those who look after it now may
// (looksNow), and an administrator of each place it is installed in — over the
// organization, of that, and in workspaces, of every one. One installed nowhere is also its maker's,
// while they are a member, and its organization's administrators'.
func mayTend(all []store.Standing, err error) error {
	if err != nil {
		return err
	}
	each := len(all) > 0
	for _, at := range all {
		if looksNow(at) || at.Installation == "" && at.Made && at.Member {
			return nil
		}
		if at.Workspace == "" {
			each = each && isAdmin(at.OrgRole)
		} else {
			each = each && isAdmin(at.Role)
		}
	}
	if !each {
		return slackapi.Refuse("no_permission")
	}
	return nil
}

// mayOversee refuses whoever may not see whom an app is open to and end it:
// whoever may change it may, and an administrator of its organization.
func mayOversee(all []store.Standing, err error) error {
	if err == nil && len(all) > 0 && isAdmin(all[0].OrgRole) {
		return nil
	}
	return mayTend(all, err)
}

// maySayForAll refuses whoever may not say, once for every workspace of an app's
// organization, who may use it, in which channels, and how it connects: whoever may
// see whom it is open to and end that may (mayOversee), and an administrator of
// every workspace the organization has — of the one, where there is one.
func maySayForAll(ctx context.Context, me caller, app store.App) error {
	err := mayOversee(me.data.Standings(ctx, app.ID, me.user.PK))
	if refusal := (*slackapi.Error)(nil); !errors.As(err, &refusal) {
		return err
	}
	every, unread := me.data.AdministersEvery(ctx, app.Org, me.user.PK)
	if unread != nil || every {
		return unread
	}
	return err
}

// tends says whether someone may (mayTend).
func tends(all []store.Standing) bool { return mayTend(all, nil) == nil }

// administers says whether an app is one an administrator of the caller's
// workspace sees in its pages: one that is there, or one they may change.
func administers(ctx context.Context, me caller, app string) (bool, error) {
	if _, err := me.data.InstallationIn(ctx, app, me.workspace); err == nil || !errors.Is(err, store.ErrNotFound) {
		return err == nil, err
	}
	all, err := me.data.Standings(ctx, app, me.user.PK)
	return err == nil && tends(all), err
}

// keptSettings says to an administrator of a workspace an app is in, and to
// someone who looked after it, who may not open its settings, that they may not
// and whom of their workspace to ask: those who look after it.
func (w *web) keptSettings(ctx context.Context, me caller, object *appObjectWire) error {
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return err
	}
	look, err := me.data.Collaborators(ctx, object.ID)
	if err != nil || !isAdmin(person.Role) && !slices.Contains(look, me.user.PK) {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, look)
	object.SettingsKept, object.Collaborators = true, []string{}
	for _, pk := range look {
		if one, ok := people[pk]; ok && one.Here() && !one.Deactivated && !isGuest(one.Role) && pk != me.user.PK {
			object.Collaborators = append(object.Collaborators, one.ID)
		}
	}
	return err
}

// mayTakeOut refuses whoever may not take one installation of an app out: one
// over a whole organization is its administrators' to take out, as it is theirs
// to install; one of a workspace, of the administrators there and of those who
// look after the app and are members there, not guests — unless the workspace
// keeps its apps to its administrators.
func mayTakeOut(at store.Standing) error {
	if at.Workspace == "" {
		if isAdmin(at.OrgRole) {
			return nil
		}
		return slackapi.Refuse("not_an_admin")
	}
	switch {
	case isAdmin(at.Role):
		return nil
	case !at.LooksAfter || at.Role == "" || isGuest(at.Role):
		return slackapi.Refuse("no_permission")
	}
	set := firstRules()
	if at.Rules != "" {
		if err := json.Unmarshal([]byte(at.Rules), &set); err != nil {
			return err
		}
	}
	if set.Apps == "admins" {
		return slackapi.Refuse("restricted_action")
	}
	return nil
}

// overseesOrg refuses whoever isn't an administrator of an organization.
func overseesOrg(ctx context.Context, me caller, org string) error {
	role, err := me.data.OrgRole(ctx, org, me.user.PK)
	if err == nil && !isAdmin(role) {
		err = slackapi.Refuse("not_an_admin")
	}
	return err
}

// mayGiveMore refuses whoever isn't an administrator of the organization giving
// the bot of an app installed over it, by installing the app again in a
// workspace it is added to, a scope it wasn't given.
func (w *web) mayGiveMore(ctx context.Context, me caller, app string, bot []string) error {
	one, err := me.data.InstallationIn(ctx, app, me.workspace)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil || one.Workspace != "" || within(bot, one.BotScopes) {
		return err
	}
	return overseesOrg(ctx, me, one.Org)
}

// appsRemove takes an app out of the workspace, or of the whole organization
// where it is installed over that.
func (w *web) appsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.appLeaving(ctx, call)
	if err != nil {
		return nil, err
	}
	installation, err := installationOf(ctx, me, app.ID)
	if err != nil {
		return nil, found(err, "app_not_installed")
	}
	return slackapi.Result{}, w.uninstall(ctx, me, uninstalledByDeveloper, mayTakeOut, installation)
}

// developerUninstall takes an app out as the Slack CLI does: out of the
// workspace it names, or, naming the whole organization it is logged in to, out
// of the organization and of each workspace of the caller's there. One in a
// workspace the caller isn't in is neither taken out nor told of.
func (w *web) developerUninstall(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.appLeaving(ctx, call)
	if err != nil {
		return nil, err
	}
	if !overOrg(me, call) {
		return w.appsRemove(ctx, call)
	}
	installations, err := seenInstallations(ctx, me, app.ID)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.uninstall(ctx, me, uninstalledByDeveloper, mayTakeOut, installations...)
}

// seenInstallations are those of an app the caller may know of: over their
// organization, and in the workspaces of it they are in.
func seenInstallations(ctx context.Context, me caller, app string) ([]store.Installation, error) {
	installations, err := me.data.Installations(ctx, me.workspace.Org, app)
	return slices.DeleteFunc(installations, func(one store.Installation) bool {
		_, in := me.in(one.Workspace)
		return one.Workspace != "" && !in
	}), err
}

// Why an app was taken out, as the Web API's integration logs say it: by those
// who look after the app, or by someone of the workspace.
const (
	uninstalledByDeveloper = "developer_uninstalled_app"
	uninstalledByUser      = "user_uninstalled_app"
)

// uninstall takes installations of an app out, for a reason its integration log
// keeps: all of them in one write, or, one of them refused, none. may says which
// the caller may take out, by what they are as it is written; nil is for a call
// that goes by something else.
func (w *web) uninstall(ctx context.Context, me caller, reason string, may func(store.Standing) error, leaving ...store.Installation) error {
	if len(leaving) == 0 {
		return slackapi.Refuse("app_not_installed")
	}
	// The record names the app as the others do, so the audit log says which.
	app, err := me.data.AppByID(ctx, leaving[0].App)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	tells := w.farewells(ctx, me, leaving)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if may != nil {
			if err := w.mayAll(ctx, writer, me, may, leaving); err != nil {
				return err
			}
		}
		for _, one := range leaving {
			if err := writer.Uninstall(one.ID, w.now()); err != nil {
				return err
			}
			if err := w.audit(writer, placed(me, one), "app_uninstalled", map[string]any{"type": "app", "app": map[string]any{"id": one.App, "name": app.Name}},
				map[string]any{"reason": reason}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, tell := range tells {
		tell()
	}
	w.apps.forget()
	for _, one := range leaving {
		// One over the whole organization goes from all of it.
		if one.Workspace == "" {
			w.sendToOrg(ctx, me, appsChangedTold())
		} else {
			w.sendToWorkspace(ctx, placed(me, one), appsChangedTold())
		}
	}
	return nil
}

// placed is the caller in the workspace an installation is in: where they are,
// for one over the organization or in a workspace they aren't in.
func placed(me caller, one store.Installation) caller {
	if place, in := me.in(one.Workspace); in {
		me.workspace = place
	}
	return me
}

// mayAll refuses taking installations out when the caller may not take one of
// them out, saying which those are, or when none stands any more.
func (w *web) mayAll(ctx context.Context, writer *store.Writer, me caller, may func(store.Standing) error, leaving []store.Installation) error {
	all, err := writer.Standings(leaving[0].App, me.user.PK)
	if err != nil {
		return err
	}
	code, messages, standing := "", []string{}, false
	for _, one := range leaving {
		at := slices.IndexFunc(all, func(at store.Standing) bool { return at.Installation == one.ID })
		if at < 0 {
			continue
		}
		standing = true
		no := (*slackapi.Error)(nil)
		if err := may(all[at]); err == nil {
			continue
		} else if !errors.As(err, &no) {
			return err
		}
		if code == "" || one.Workspace != "" {
			code = no.Code
		}
		messages = append(messages, "[ERROR] You may not take this app out of "+w.placeSaid(ctx, me, one))
	}
	if code != "" {
		return &slackapi.Error{Code: code, Messages: messages}
	}
	if !standing {
		return slackapi.Refuse("app_not_installed")
	}
	return nil
}

// placeSaid is where an installation is, by name and ID: a workspace the caller
// is in, or their organization.
func (w *web) placeSaid(ctx context.Context, me caller, one store.Installation) string {
	if one.Workspace == "" {
		return fmt.Sprintf("the organization %s (%s)", w.orgNamed(ctx, me), one.Org)
	}
	if place, in := me.in(one.Workspace); in {
		return fmt.Sprintf("the workspace %s (%s)", cmp.Or(place.Name, place.Domain), place.ID)
	}
	return "a workspace you aren't in"
}

// farewells are what an app hears of installations of it that go, made while
// they stand and told once they are gone, each after the one before it: its
// tokens are revoked, then it is uninstalled. Taken out of one workspace of an
// organization it stays in elsewhere, it hears so (Slack's app_uninstalled_team,
// an org-wide app's) — and no app_uninstalled, which says it is gone everywhere
// —, and where it stays that its access to that workspace is gone (Slack's
// team_access_revoked).
func (w *web) farewells(ctx context.Context, me caller, leaving []store.Installation) []func() {
	// dropped read: what stays only words what an app is told.
	staying, _ := me.data.Installations(ctx, leaving[0].Org, leaving[0].App)
	tells := []func(){}
	for _, one := range leaving {
		staying = slices.DeleteFunc(staying, func(other store.Installation) bool { return other.ID == one.ID })
		tell, revoked := w.appTeller(ctx, one), w.revokedEvent(ctx, placed(me, one), one, true, nil)
		uninstalled := realtime.Event{"type": "app_uninstalled"}
		access := func() {}
		if len(staying) > 0 && one.Workspace != "" {
			uninstalled = realtime.Event{"type": "app_uninstalled_team", "team_id": one.Workspace}
			other := w.appTeller(ctx, staying[0])
			access = func() { other(realtime.Event{"type": "team_access_revoked", "team_ids": []string{one.Workspace}}) }
		}
		tells = append(tells, func() {
			if revoked != nil {
				tell(revoked)
			}
			tell(uninstalled)
			access()
		})
	}
	return tells
}
