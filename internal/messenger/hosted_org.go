package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The Slack CLI logged in to a whole organization, as whoever is in more than
// one of its workspaces logs it in (hosted_login.go): it names the organization
// (team_id E…) where a CLI logged in to one workspace names that, lists the
// workspaces to choose from (auth.teams.list), and installs an app with the one
// chosen (apps.developerInstall's team_id, --org-workspace-grant), or with the
// organization itself for all of them. A token given before stays of its one
// workspace, and so does the login of whoever is in one.

// orgLoginSet begins the set of a configuration token of a whole organization
// (store.ConfigSet).
const orgLoginSet = store.OrgLoginSet

// orgDomain is an organization's name as the CLI writes it among its teams,
// where a workspace has its short name: in small letters and digits of any
// script, "-" between its words.
func orgDomain(name string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(name), func(letter rune) bool { return !unicode.IsLetter(letter) && !unicode.IsDigit(letter) }), "-")
}

// loginPlaces are the workspaces of their organization the caller is in, which
// the CLI is logged in to when they are more than one.
func loginPlaces(me caller) []store.Workspace {
	return slices.DeleteFunc(slices.Clone(me.places()), func(one store.Workspace) bool { return one.Org != me.workspace.Org })
}

// orgLoginCaller is the person a configuration token of a whole organization
// calls as: in the workspace the CLI was let in from, or, no longer there, in
// the first of theirs.
func (w *web) orgLoginCaller(ctx context.Context, data *store.Store, home string, user int64) (caller, error) {
	places, err := data.MemberOf(ctx, user)
	if err != nil {
		return caller{}, err
	}
	if len(places) == 0 {
		return caller{}, slackapi.Refuse("account_inactive")
	}
	at := max(0, slices.IndexFunc(places, func(one store.Workspace) bool { return one.ID == home }))
	me, err := w.callerOf(ctx, data, places[at].ID, user)
	me.workspaces, me.orgLogin = places, true
	return me, err
}

// configLogin is the person a configuration token of a set calls as.
func (w *web) configLogin(ctx context.Context, data *store.Store, workspace, set string, user int64) (caller, error) {
	if strings.HasPrefix(set, orgLoginSet) {
		return w.orgLoginCaller(ctx, data, workspace, user)
	}
	return w.callerOf(ctx, data, workspace, user)
}

// overOrg says whether a call by a CLI logged in to a whole organization is
// about the organization: it names it, or no workspace.
func overOrg(me caller, call *slackapi.Call) bool {
	team := arg(call, "team_id")
	return me.orgLogin && (team == "" || team == me.workspace.Org)
}

// whereInstalled puts such a call about an app in a workspace the app is in:
// the caller's own while it is there, else the first of theirs it is in — one
// they administer, unless they look after the app. An app in none of them stays
// with their own.
func (w *web) whereInstalled(ctx context.Context, me caller, app string, looksAfter bool) (caller, error) {
	installations, err := me.data.Installations(ctx, me.workspace.Org, app)
	if err != nil {
		return me, err
	}
	covers := func(place store.Workspace) bool {
		return slices.ContainsFunc(installations, func(one store.Installation) bool { return one.Covers(place.ID) })
	}
	if covers(me.workspace) {
		return me, nil
	}
	for _, place := range loginPlaces(me) {
		if !covers(place) {
			continue
		}
		person, err := me.data.PersonByID(ctx, place, me.user.ID)
		if err != nil {
			return me, err
		}
		if isAdmin(person.Role) || looksAfter && person.Role != "" && !isGuest(person.Role) {
			me.workspace = place
			return me, nil
		}
	}
	return me, nil
}

// orgLoginInstall says where a CLI logged in to a whole organization installs
// an app: over the organization, with the workspaces to add it to, or (over
// false) in the caller's workspace, as from a CLI logged in there.
//
// One that may be installed over an organization (org_deploy_enabled) is, by an
// administrator of it, and added to the workspace named, or, the organization
// named, to all its workspaces. Any other goes in the workspace named, and one
// that is there by itself already stays so. With nothing named the app is
// installed again where it is, and nowhere else: refused when that is only
// where its person may not.
func (w *web) orgLoginInstall(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest, team string) (over bool, teams []store.Workspace, err error) {
	notAdmin := overseesOrg(ctx, me, me.workspace.Org)
	if refusal := (*slackapi.Error)(nil); notAdmin != nil && !errors.As(notAdmin, &refusal) {
		return false, nil, notAdmin
	}
	if team == me.workspace.Org {
		if !manifest.Settings.OrgDeploy {
			return false, nil, slackapi.Refuse("org_deploy_not_enabled")
		}
		if notAdmin != nil {
			return false, nil, notAdmin
		}
		all, _, err := orgPlaces(ctx, me)
		return true, all, err
	}
	installations, err := seenInstallations(ctx, me, app.ID)
	if err != nil {
		return false, nil, err
	}
	is := func(where func(store.Installation) bool) bool { return slices.ContainsFunc(installations, where) }
	byItself := is(func(one store.Installation) bool { return one.Workspace == me.workspace.ID })
	whole := is(func(one store.Installation) bool { return one.Workspace == "" })
	mayOver := manifest.Settings.OrgDeploy && notAdmin == nil
	switch {
	case team != "" && mayOver && !byItself:
		return true, []store.Workspace{me.workspace}, nil
	case team != "" || byItself || len(installations) == 0:
		return false, nil, nil
	case whole && mayOver:
		return true, nil, nil
	case is(func(one store.Installation) bool { return one.Covers(me.workspace.ID) }):
		return false, nil, nil
	case whole && notAdmin != nil:
		return false, nil, notAdmin
	}
	return false, nil, slackapi.Refuse("no_permission")
}

// registerCLIRemoval takes what the CLI's uninstall and delete call. They
// answer its configuration token alone: elsewhere the same is done by
// apps.remove and apps.manifest.delete.
func (w *web) registerCLIRemoval(api *slackapi.API) {
	cliOnly := func(run func(context.Context, *slackapi.Call) (slackapi.Result, error)) slackapi.Method {
		return changing(func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
			if call.Token == nil || !call.Token.Config {
				return nil, slackapi.Refuse("not_allowed_token_type")
			}
			return run(ctx, call)
		})
	}
	api.Handle("apps.developerUninstall", cliOnly(w.developerUninstall))
	api.Handle("apps.delete", cliOnly(w.manifestDelete))
}

// cliAppToken is the name an app's app-level token made for the CLI goes by.
const cliAppToken = "Slack CLI"

// cliConnects gives whoever installs an app that hears over a connection of its
// own (socket_mode_enabled) an app-level token to open it with, as the CLI runs
// the app on their computer (slack run), in place of the one it gave them
// before: "" for an app told by addresses.
func (w *web) cliConnects(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest) (string, error) {
	if !manifest.Settings.Socket {
		return "", nil
	}
	now := w.now()
	standing, err := me.data.AppLevelTokens(ctx, app.ID, now)
	if err != nil {
		return "", err
	}
	token, family, expires := newSecret("xapp-1-"+app.ID+"-", 32), "", int64(0)
	if manifest.Settings.AppTokenRotation {
		// One that rotates its tokens has none that lasts.
		token = newSecret("xoxe.xapp-1-"+app.ID+"-", 32)
		family, expires = store.HashToken(token), now.Add(rotationLife).Unix()
	}
	return token, me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range standing {
			if one.Name == cliAppToken && one.MadeBy == me.user.PK {
				if _, err := writer.RevokeAppLevelToken(app.ID, one.ID, now); err != nil {
					return err
				}
			}
		}
		scopes := []string{"connections:write"}
		return errors.Join(writer.AddAppLevelToken(token, app.ID, cliAppToken, scopes, me.user.PK, family, expires, now), w.auditToken(writer, me, app, cliAppToken, scopes))
	})
}
