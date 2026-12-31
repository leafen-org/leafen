package app

import (
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The workspaces a connection reaches, as its own key reads them: an agent
// connection's are all its person's, an MCP token's its one
// (connection_person_rights.go).

// connectionWorkspaceRow is a workspace a connection reaches, as it is kept.
type connectionWorkspaceRow struct {
	ID      string `db:"id"`
	Name    string `db:"name"`
	Created string `db:"created"`
}

// loadConnectionWorkspaceRows reads the workspaces a connection reaches, by
// name and then ID.
func loadConnectionWorkspaceRows(app core.App, connectionID string) ([]connectionWorkspaceRow, error) {
	rows := []connectionWorkspaceRow{}
	err := app.DB().NewQuery(`SELECT [[workspace]].[[id]], [[workspace]].[[name]], [[workspace]].[[created]]
		FROM {{` + mcpConnectionWorkspacesTable + `}} [[scope]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[scope]].[[workspace_id]]
		WHERE [[scope]].[[connection_id]] = {:connection} ORDER BY [[workspace]].[[name]], [[workspace]].[[id]]`).
		Bind(dbx.Params{"connection": connectionID}).All(&rows)
	return rows, err
}

// connectionWorkspaceList is what a connection reaches, as
// leafen_list_workspaces lists it.
func connectionWorkspaceList(app core.App, connectionID string) ([]mcpWorkspaceListItem, error) {
	rows, err := loadConnectionWorkspaceRows(app, connectionID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	plugins, err := pluginWorkspaceSlugs(app, ids)
	if err != nil {
		return nil, err
	}
	list := make([]mcpWorkspaceListItem, 0, len(rows))
	for _, row := range rows {
		item := mcpWorkspaceListItem{ID: row.ID, Name: row.Name, PagePlugin: plugins[row.ID], Created: strings.Replace(strings.TrimSpace(row.Created), " ", "T", 1)}
		list = append(list, item.standing(app))
	}
	return list, nil
}

// mcpOwnWorkspacesPath is a connection's own workspaces over the API. An app
// its person let into some of their workspaces had no way to learn which
// they chose, though a search names one: the app's screen reads them with
// all the person has, which only a key for all of them may, and an agent by
// leafen_list_workspaces.
const mcpOwnWorkspacesPath = mcpOwnConnectionPath + "/workspaces"

// mcpOwnWorkspacesView is the answer.
type mcpOwnWorkspacesView struct {
	Workspaces []mcpWorkspaceListItem `json:"workspaces"`
}

// listOwnConnectionWorkspaces answers GET /mcp/connections/current/workspaces:
// the workspaces a connection was given, those whose organization's key
// policy refuses its key left out, as each of their own routes refuses it.
func listOwnConnectionWorkspaces(event *core.RequestEvent) error {
	key, answered, err := ownMCPConnectionKey(event)
	if answered {
		return err
	}
	reached, err := acrossWorkspaceReach(event, key.OwnerID)
	list := []mcpWorkspaceListItem{}
	if err == nil {
		list, err = connectionWorkspaceList(event.App, key.ConnectionID)
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeUserKeyFailed, "Couldn't read the connection's workspaces.", err)
	}
	return event.JSON(http.StatusOK, mcpOwnWorkspacesView{Workspaces: slices.DeleteFunc(list, func(workspace mcpWorkspaceListItem) bool {
		return !slices.Contains(reached, workspace.ID)
	})})
}

// ownMCPConnectionKey is the key a request about its own connection comes
// with, or answered says it was refused.
func ownMCPConnectionKey(event *core.RequestEvent) (userKeyAuthority, bool, error) {
	key, keyed := userKeyOf(event)
	if !keyed || key.AppInstallID != "" || key.ConnectionID == "" {
		return key, true, apiError(event, http.StatusNotFound, errorCodeMCPConnectionMissing,
			"No MCP token sends this: an agent sends it with its own token.")
	}
	return key, false, nil
}

// mcpWorkspaceListItem is a workspace a connection reaches, as
// leafen_list_workspaces lists it.
type mcpWorkspaceListItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created string `json:"created" jsonschema:"When the workspace was made: workspaces of the same name differ by it and by id"`
	// The page plugin whose own workspace it is (connection_plugin_workspaces.go).
	PagePlugin string `json:"page_plugin,omitempty" jsonschema:"The page plugin whose own workspace this is: its databases are read and changed here"`
	// Its move to another server (workspace_moved_answer.go).
	Moving  bool   `json:"moving,omitzero" jsonschema:"The workspace is on its way to another Leafen server and takes no changes here meanwhile"`
	MovedTo string `json:"moved_to,omitempty" jsonschema:"The Leafen server the workspace moved to: here it is only read, and changes are made there"`
}

// standing is the workspace with what its row in the app says of its move,
// told as an agent looks for where to work: listed as any other, one that
// moved away was written to and refused.
func (item mcpWorkspaceListItem) standing(app core.App) mcpWorkspaceListItem {
	state, to := workspaceMoveShown(app, item.ID)
	item.Moving, item.MovedTo = state == workspaceMoveSending, to
	return item
}

// listMCPWorkspaces lists the workspaces a connection reaches.
func listMCPWorkspaces(app core.App, authority mcpAuthority) ([]mcpWorkspaceListItem, error) {
	made, err := mcpWorkspacesMade(app, authority)
	if err != nil {
		return nil, err
	}
	plugins, err := pluginWorkspaceSlugs(app, authority.pluginWorkspaceIDs)
	if err != nil {
		return nil, err
	}
	workspaces := make([]mcpWorkspaceListItem, 0, len(authority.ApprovedWorkspaces))
	for _, workspace := range authority.ApprovedWorkspaces {
		workspaces = append(workspaces, mcpWorkspaceListItem{ID: workspace.ID, Name: workspace.Name, PagePlugin: plugins[workspace.ID],
			Created: made[workspace.ID]}.standing(app))
	}
	return workspaces, nil
}

// mcpWorkspacesMade is when each workspace a connection reaches was made, on
// the clock of the person it acts for.
func mcpWorkspacesMade(app core.App, authority mcpAuthority) (map[string]string, error) {
	rows := []struct {
		ID      string `db:"id"`
		Created string `db:"created"`
	}{}
	if len(authority.ApprovedWorkspaces) > 0 {
		ids := make([]any, 0, len(authority.ApprovedWorkspaces))
		for _, workspace := range authority.ApprovedWorkspaces {
			ids = append(ids, workspace.ID)
		}
		if err := app.DB().Select("id", "created").From(workspacesCollection).
			Where(dbx.In("id", ids...)).All(&rows); err != nil {
			return nil, err
		}
	}
	made := map[string]string{}
	for _, row := range rows {
		made[row.ID] = personClockMillisOf(row.Created, authority.clock())
	}
	return made, nil
}

// mcpWorkspacesListedOn is where an agent finds the workspaces its
// connection reaches: leafen_list_workspaces on Leafen's own endpoint,
// notion-get-teams (under workspaces) on the Notion-compatible one, which
// has no leafen_ tools.
func mcpWorkspacesListedOn(authority mcpAuthority) string {
	if strings.HasSuffix(authority.Resource, nativeMCPPath) {
		return "leafen_list_workspaces lists them"
	}
	return "notion-get-teams lists them under workspaces"
}
