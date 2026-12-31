package app

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page plugin keeps its databases in a workspace of its own, which its
// people open from the sidebar. An agent connection, which reaches all its
// person's workspaces, reaches those of the page plugins it may use too
// ("Page plugins it can use", appConnectionChosenApps), as far as its person
// may there: an agent asked to tidy a plugin's table heard that the table was
// outside the workspaces it was given, and its search found nothing. They
// stand beside its person's own workspaces: a key for all of a person's
// workspaces is still counted by those alone (userKeyPersonWorkspaces), and a
// call naming no workspace goes to one of those (ownWorkspaceIDs), so an
// agent of one workspace isn't asked which for a plugin's.
//
// Any other connection — an MCP token, an outside app its person let into all
// or some of their workspaces — reaches a plugin's workspace where its person
// chose it, none by itself: only an agent is said to reach everything its
// person does. For every kind, a plugin taken out of the ones the connection
// can use closes its workspace, whether the connection gained it or its
// person chose it, at once for what it holds open too (connectionAppsRoute).

// appConnectionChosenApps is the apps a connection was held to, if it was.
func appConnectionChosenApps(app core.App, connectionID string) (map[string]bool, bool, error) {
	choice := ""
	err := app.DB().NewQuery(`SELECT [[app_choice]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}).Row(&choice)
	if errors.Is(err, sql.ErrNoRows) || err == nil && choice != "chosen" {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	ids := []string{}
	if err := app.DB().NewQuery(`SELECT [[install_id]] FROM {{leafen_mcp_connection_apps}} WHERE [[connection_id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}).Column(&ids); err != nil {
		return nil, false, err
	}
	chosen := map[string]bool{}
	for _, id := range ids {
		chosen[id] = true
	}
	return chosen, true, nil
}

// pluginWorkspace is a page plugin's own workspace in one organization.
type pluginWorkspace struct {
	WorkspaceID string `db:"workspace_id"`
	InstallID   string `db:"install_id"`
	TenancyKey  string `db:"tenancy_key"`
}

// personPluginWorkspaces are the workspaces of the page plugins a person may
// use now, where they have joined them and something is kept there: a
// plugin's workspace takes a person in as they first open the plugin
// (ensureAppWorkspaceMember), and one of a plugin that keeps no pages is an
// empty name in an agent's list.
func personPluginWorkspaces(app core.App, personID string) ([]pluginWorkspace, error) {
	joined := []pluginWorkspace{}
	if err := app.DB().NewQuery(`
		SELECT [[app_own]].[[workspace_id]], [[app_own]].[[install_id]], [[app_own]].[[tenancy_key]]
		FROM {{leafen_workspace_memberships}} [[membership]]
		JOIN {{leafen_app_workspaces}} [[app_own]] ON [[app_own]].[[workspace_id]] = [[membership]].[[workspace_id]]
		JOIN {{leafen_app_installs}} [[install]] ON [[install]].[[id]] = [[app_own]].[[install_id]]
			AND [[install]].[[status]] = 'active' AND [[install]].[[removed_at]] = 0
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[app_own]].[[workspace_id]]
			AND [[workspace]].[[deletion_job_id]] = ''
		WHERE [[membership]].[[user_id]] = {:person} AND [[membership]].[[role]] = 'member'
			AND EXISTS (SELECT 1 FROM {{leafen_pages}} [[page]] WHERE [[page]].[[workspace]] = [[app_own]].[[workspace_id]]
				AND [[page]].[[in_trash]] = 0 AND ` + workspaceArchiveTargetPageSQL("[[page]]") + `)
		ORDER BY [[app_own]].[[workspace_id]]
	`).Bind(dbx.Params{"person": personID}).All(&joined); err != nil {
		return nil, err
	}
	usable := joined[:0]
	for _, place := range joined {
		granted, err := appGranted(app, place.InstallID, place.TenancyKey, personID)
		if err != nil {
			return nil, err
		}
		if !granted {
			continue
		}
		if _, err := authorizeWorkspace(app, personID, place.WorkspaceID, permissionWorkspaceRead); isPermissionDenied(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		usable = append(usable, place)
	}
	return usable, nil
}

// agentPluginWorkspaceIDs are the page plugins' workspaces a connection for
// all of its person's workspaces reaches by itself: an agent connection's.
func agentPluginWorkspaceIDs(app core.App, connectionID, ownerID string) ([]string, error) {
	agent := false
	if err := app.DB().NewQuery(`SELECT [[agent_connection]] FROM {{leafen_mcp_connections}}
		WHERE [[id]] = {:id} AND [[app_install_id]] = ''`).Bind(dbx.Params{"id": connectionID}).Row(&agent); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if !agent {
		return nil, nil
	}
	places, err := personPluginWorkspaces(app, ownerID)
	if err != nil || len(places) == 0 {
		return nil, err
	}
	chosen, limited, err := appConnectionChosenApps(app, connectionID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(places))
	for _, place := range places {
		if !limited || chosen[place.InstallID] {
			ids = append(ids, place.WorkspaceID)
		}
	}
	return ids, nil
}

// agentPluginWorkspacesNamed are the page plugins' workspaces an agent
// connection names, those it can't use now among them.
func agentPluginWorkspacesNamed(app core.App, connectionID string) ([]string, error) {
	ids := []string{}
	err := app.DB().NewQuery(`
		SELECT [[scope]].[[workspace_id]] FROM {{` + mcpConnectionWorkspacesTable + `}} [[scope]]
		JOIN {{leafen_mcp_connections}} [[connection]] ON [[connection]].[[id]] = [[scope]].[[connection_id]]
			AND [[connection]].[[agent_connection]] = 1 AND [[connection]].[[app_install_id]] = ''
		JOIN {{leafen_app_workspaces}} [[app_own]] ON [[app_own]].[[workspace_id]] = [[scope]].[[workspace_id]]
		WHERE [[scope]].[[connection_id]] = {:connection}
	`).Bind(dbx.Params{"connection": connectionID}).Column(&ids)
	return ids, err
}

// connectionPluginPlaces reads which of the workspaces a connection was given
// are page plugins' own, and which of those are closed to it now: its
// person took the plugin out of the ones it can use, or no longer reads the
// workspace themselves. One closed is left out as if never given, where a
// workspace of its person's own they lost ends what a token was made for
// (authorizeAgentWorkspaces): a plugin removed ends no connection.
func connectionPluginPlaces(app core.App, connectionID, ownerID string) (plugins, closed []string, err error) {
	given := []pluginWorkspace{}
	if err := app.DB().NewQuery(`
		SELECT [[app_own]].[[workspace_id]], [[app_own]].[[install_id]], [[app_own]].[[tenancy_key]]
		FROM {{` + mcpConnectionWorkspacesTable + `}} [[scope]]
		JOIN {{leafen_app_workspaces}} [[app_own]] ON [[app_own]].[[workspace_id]] = [[scope]].[[workspace_id]]
		WHERE [[scope]].[[connection_id]] = {:connection}
			AND EXISTS (SELECT 1 FROM {{leafen_mcp_connections}} WHERE [[id]] = {:connection} AND [[app_install_id]] = '')
		ORDER BY [[app_own]].[[workspace_id]]
	`).Bind(dbx.Params{"connection": connectionID}).All(&given); err != nil || len(given) == 0 {
		return nil, nil, err
	}
	chosen, limited, err := appConnectionChosenApps(app, connectionID)
	if err != nil {
		return nil, nil, err
	}
	for _, place := range given {
		// A platform app's place is none of the plugins it chooses among.
		if _, platform := platformAppOfInstall(place.InstallID); limited && !platform && !chosen[place.InstallID] {
			closed = append(closed, place.WorkspaceID)
			continue
		}
		if _, err := authorizeWorkspace(app, ownerID, place.WorkspaceID, permissionWorkspaceRead); isPermissionDenied(err) {
			closed = append(closed, place.WorkspaceID)
			continue
		} else if err != nil {
			return nil, nil, err
		}
		plugins = append(plugins, place.WorkspaceID)
	}
	return plugins, closed, nil
}

// connectionOpenWorkspaces are the workspaces a connection was given but the
// page plugins' closed to it, and those of them that are plugins'.
func connectionOpenWorkspaces(app core.App, connectionID, ownerID string, given []storedMCPWorkspace) (open []storedMCPWorkspace, plugins []string, err error) {
	plugins, closed, err := connectionPluginPlaces(app, connectionID, ownerID)
	if err != nil {
		return nil, nil, err
	}
	if len(closed) == 0 {
		return given, plugins, nil
	}
	return slices.DeleteFunc(given, func(workspace storedMCPWorkspace) bool { return slices.Contains(closed, workspace.WorkspaceID) }), plugins, nil
}

// renewedConnectionWorkspaceIDs are the workspaces a connection renews its
// access for. One for all its person's workspaces is brought to those first,
// as its key's next read would bring it: one idle for longer than its access
// lasts, whose person had left a workspace meanwhile, was ended as it came
// back.
func renewedConnectionWorkspaceIDs(app core.App, connectionID, ownerID string) ([]string, error) {
	reachesAll := false
	if err := app.DB().NewQuery(`SELECT [[all_workspaces]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}).Row(&reachesAll); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if reachesAll {
		keepUserKeyReachingAll(app, connectionID, ownerID)
	}
	given, err := loadMCPConnectionWorkspaces(app, connectionID)
	if err != nil {
		return nil, err
	}
	_, closed, err := connectionPluginPlaces(app, connectionID, ownerID)
	return slices.DeleteFunc(given, func(id string) bool { return slices.Contains(closed, id) }), err
}

// ownWorkspaceIDs are the connection's workspaces but page plugins': where a
// call that names none works, and what is counted as its person's. A
// connection given only a plugin's workspace works there.
func (authority mcpAuthority) ownWorkspaceIDs() []string {
	if len(authority.pluginWorkspaceIDs) == 0 {
		return authority.WorkspaceIDs
	}
	own := slices.DeleteFunc(slices.Clone(authority.WorkspaceIDs), authority.isPluginWorkspace)
	if len(own) == 0 {
		return authority.WorkspaceIDs
	}
	return own
}

// ownApprovedWorkspaces are the same with their names, and the page plugins'
// beside them.
func (authority mcpAuthority) ownApprovedWorkspaces() (own, plugins []mcpGovernanceWorkspace) {
	ids := authority.ownWorkspaceIDs()
	for _, workspace := range authority.ApprovedWorkspaces {
		if slices.Contains(ids, workspace.ID) {
			own = append(own, workspace)
		} else {
			plugins = append(plugins, workspace)
		}
	}
	return own, plugins
}

// isPluginWorkspace says whether a workspace of the connection's is a page
// plugin's own.
func (authority mcpAuthority) isPluginWorkspace(workspaceID string) bool {
	return slices.Contains(authority.pluginWorkspaceIDs, workspaceID)
}

// pluginWorkspaceSlugs names the page plugin whose own workspace each of
// these is, by its slug, as its tools and its page's address name it.
func pluginWorkspaceSlugs(app core.App, workspaceIDs []string) (map[string]string, error) {
	slugs := map[string]string{}
	if len(workspaceIDs) == 0 {
		return slugs, nil
	}
	ids := make([]any, 0, len(workspaceIDs))
	for _, id := range workspaceIDs {
		ids = append(ids, id)
	}
	rows := []struct {
		WorkspaceID string `db:"workspace_id"`
		Slug        string `db:"slug"`
	}{}
	err := app.DB().Select("leafen_app_workspaces.workspace_id", "leafen_app_installs.slug").From("leafen_app_workspaces").
		InnerJoin("leafen_app_installs", dbx.NewExp("[[leafen_app_installs.id]] = [[leafen_app_workspaces.install_id]]")).
		Where(dbx.In("leafen_app_workspaces.workspace_id", ids...)).All(&rows)
	for _, row := range rows {
		slugs[row.WorkspaceID] = row.Slug
	}
	return slugs, err
}
