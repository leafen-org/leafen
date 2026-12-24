package app

import (
	"slices"
	"sort"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The workspaces the connection list names under each connection
// (mcp_connection_list.go): those its person still reads.

func loadMCPConnectionListScopes(
	app core.App,
	connections []storedMCPConnectionListRow,
) (map[string][]mcpConnectionListWorkspace, map[string]string, error) {
	result := make(map[string][]mcpConnectionListWorkspace, len(connections))
	organizations := map[string]string{}
	if len(connections) == 0 {
		return result, organizations, nil
	}
	params := dbx.Params{}
	placeholders := make([]string, 0, len(connections))
	for index, connection := range connections {
		key := "connection" + strconv.Itoa(index)
		params[key] = connection.ID
		placeholders = append(placeholders, "{:"+key+"}")
	}
	// Every workspace of the window's connections, however many.
	rows := []storedMCPConnectionListScope{}
	if err := app.DB().NewQuery(`
		SELECT [[scope]].[[connection_id]], [[scope]].[[workspace_id]], COALESCE([[workspace]].[[name]], '') AS [[name]],
			COALESCE([[workspace]].[[organization]], '') AS [[organization_id]],
			CASE WHEN [[workspace]].[[id]] IS NULL THEN 0 ELSE 1 END AS [[valid]]
		FROM {{leafen_mcp_connection_workspaces}} [[scope]]
		LEFT JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[scope]].[[workspace_id]]
		WHERE [[scope]].[[connection_id]] IN (` + joinSQL(placeholders) + `)
		ORDER BY [[scope]].[[connection_id]], [[scope]].[[workspace_id]]
	`).Bind(params).All(&rows); err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		// A workspace since deleted is named by nothing any more.
		if row.Valid != 1 {
			continue
		}
		result[row.ConnectionID] = append(result[row.ConnectionID], mcpConnectionListWorkspace{ID: row.WorkspaceID, Name: row.Name})
		organizations[row.WorkspaceID] = row.OrganizationID
	}
	return result, organizations, nil
}

// keepMCPConnectionListRead leaves in each connection's workspaces those its
// person still reads, as a guest among them (authorizeGuestConnectionWorkspaces):
// one they left or were removed from isn't shown to them any more. One such
// workspace, in a token made for it, refused the whole list, with every agent
// in it to see or disconnect (2026-12-23).
func keepMCPConnectionListRead(app core.App, principalID string, scopes map[string][]mcpConnectionListWorkspace) error {
	workspaceIDs := mcpConnectionListWorkspaceIDs(scopes)
	if len(workspaceIDs) == 0 {
		return nil
	}
	if err := authorizeGuestConnectionWorkspaces(app, principalID, workspaceIDs); !isPermissionDenied(err) {
		return err
	}
	lost := map[string]bool{}
	for _, workspaceID := range workspaceIDs {
		if err := authorizeGuestConnectionWorkspaces(app, principalID, []string{workspaceID}); isPermissionDenied(err) {
			lost[workspaceID] = true
		} else if err != nil {
			return err
		}
	}
	for connectionID, workspaces := range scopes {
		scopes[connectionID] = slices.DeleteFunc(workspaces, func(workspace mcpConnectionListWorkspace) bool { return lost[workspace.ID] })
	}
	return nil
}

func mcpConnectionListWorkspaceIDs(scopes map[string][]mcpConnectionListWorkspace) []string {
	unique := map[string]struct{}{}
	for _, workspaces := range scopes {
		for _, workspace := range workspaces {
			unique[workspace.ID] = struct{}{}
		}
	}
	workspaceIDs := make([]string, 0, len(unique))
	for workspaceID := range unique {
		workspaceIDs = append(workspaceIDs, workspaceID)
	}
	sort.Strings(workspaceIDs)
	return workspaceIDs
}
