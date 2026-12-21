package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Installing an app over a whole organization from its own site, as Slack's
// installing page offers it of an app that may be (org-ready) to an
// administrator of the organization: where to use it — the organization
// rather than their workspace — and up to five workspaces to add it to now.
// The code it is handed trades for tokens of the organization's installation:
// Slack's answer names no workspace (team null), only the organization, and
// says it is an organization's install.

// orgYes is what an administrator's yes to install an app over their whole
// organization adds to it: the workspaces they chose to add it to now. Only an
// app that may be installed so is, and only by an administrator of the
// organization.
func (w *web) orgYes(ctx context.Context, call *slackapi.Call, me caller, manifest appdoc.Manifest) ([]string, error) {
	if !manifest.Settings.OrgDeploy {
		return nil, slackapi.Refuse("org_deploy_not_enabled")
	}
	if _, err := w.orgAdmin(ctx, call); err != nil {
		return nil, err
	}
	teams, err := w.orgTeams(ctx, me, call, mostTeamsAtInstall)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, one := range teams {
		ids = append(ids, one.ID)
	}
	return ids, nil
}

// orgAccess finishes trading a yes to install over the organization: the
// installation is added to the workspaces chosen, and the answer says it is
// the organization's, of no one workspace.
func (w *web) orgAccess(ctx context.Context, me caller, installation store.Installation, granted store.Grant, result slackapi.Result) error {
	if !granted.Org {
		return nil
	}
	teams := []store.Workspace{}
	for _, id := range granted.Teams {
		place, err := w.orgWorkspace(ctx, me, id)
		if err != nil {
			continue
		}
		teams = append(teams, place)
	}
	if len(teams) > 0 {
		if err := w.changeTeams(ctx, me, installation, teams, true); err != nil {
			return err
		}
	}
	result["team"], result["is_enterprise_install"] = nil, true
	return nil
}

// hookPlace is the workspace an incoming webhook's address says it posts in
// (team): an organization's installation posts in any of the workspaces it
// is added to, one of a workspace in its own.
func (w *web) hookPlace(ctx context.Context, data *store.Store, installation store.Installation, team string) (store.Workspace, error) {
	if installation.Workspace != "" {
		return w.workspaceOf(ctx, data, installation)
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return store.Workspace{}, err
	}
	if at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == team && installation.Covers(team) }); at >= 0 {
		return workspaces[at], nil
	}
	return store.Workspace{}, store.ErrNotFound
}

// coverInstalls passes what an app installed over its whole organization was
// granted down to its installations in the organization's workspaces, as
// Slack's installing page warns ("permissions will be updated for existing
// installations across your organization"), and adds the organization's
// installation to those workspaces: its bot reaches them at once, and theirs
// — their tokens, and the tokens people gave them — keep working.
func (w *web) coverInstalls(ctx context.Context, me caller, org store.Installation, given grant) error {
	installations, err := me.data.Installations(ctx, org.Org, org.App)
	if err != nil {
		return err
	}
	covered, rescoped := []store.Workspace{}, []string{}
	for _, one := range installations {
		if place, err := w.orgWorkspace(ctx, me, one.Workspace); one.Workspace != "" && err == nil {
			covered, rescoped = append(covered, place), append(rescoped, one.ID)
		}
	}
	if len(covered) == 0 {
		return nil
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, id := range rescoped {
			if err := writer.Rescope(id, given.bot, given.user); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	w.apps.forget()
	return w.changeTeams(ctx, me, org, covered, true)
}

// hookChannel is the channel a yes chose for its app's webhook, and the
// workspace it is in: one of the workspace the app is installed into, or —
// over the whole organization — of any workspace of it the person is in, as
// Slack's page has them choose the workspace before the channel.
func (w *web) hookChannel(ctx context.Context, me caller, id string, org bool) (store.Channel, string, error) {
	places := []store.Workspace{me.workspace}
	for _, one := range me.places() {
		if org && one.Org == me.workspace.Org && one.ID != me.workspace.ID {
			places = append(places, one)
		}
	}
	var err error
	for _, place := range places {
		channel, failed := me.data.ConversationByID(ctx, me.user.PK, place, id)
		placed := len(channel.Workspaces) == 0 || slices.Contains(channel.Workspaces, place.ID)
		if failed == nil && placed && !channel.Archived && (channel.IsMember || channel.Kind == "public") {
			return channel, place.ID, nil
		}
		if failed != nil && !errors.Is(failed, store.ErrNotFound) {
			err = failed
		}
	}
	return store.Channel{}, "", errors.Join(err, slackapi.Refuse("channel_not_found"))
}
