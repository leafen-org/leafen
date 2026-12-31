package app

import (
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Disconnecting an agent's connection or an MCP token: its key stops, and
// what it let in ends with it (mcp_connection_children.go).

func revokeMCPConnection(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	connectionID := strings.TrimSpace(event.Request.PathValue("id"))
	if connectionID == "" {
		return apiError(event, http.StatusNotFound, errorCodeMCPConnectionMissing, "MCP connection not found.")
	}
	missing := false
	revoke := func(txApp core.App) error {
		_, found, err := revokeMCPConnectionsInTransaction(
			txApp,
			mcpConnectionRevocationFilter{ConnectionID: connectionID, OwnerID: user.Id, KeepsSession: currentBrowserSessionID(event)},
			time.Now().UnixMilli(),
		)
		if err != nil {
			return err
		}
		missing = !found
		return nil
	}
	// The agent's key and what it made end, as the screen's confirmation says:
	// a key's call asks its person once the connection is found (user_key_acting_ask.go).
	err := rehearseBeforeAsking(event, revoke)
	if err == nil && !missing {
		_, err = sayConnectionEnds(event, connectionID, "")
	}
	if err == nil && !missing {
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(revoke)
	}
	if missing {
		return apiError(event, http.StatusNotFound, errorCodeMCPConnectionMissing, "MCP connection not found.")
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeMCPConnectionFailed, "Couldn't disconnect the MCP connection.", err)
	}
	event.Response.WriteHeader(http.StatusNoContent)
	return nil
}

func revokeMCPConnectionsInTransaction(
	app core.App,
	filter mcpConnectionRevocationFilter,
	now int64,
) (int, bool, error) {
	exact := filter.ConnectionID != "" && filter.ClientKey == "" && filter.WorkspaceID == ""
	governed := filter.ConnectionID == "" && filter.WorkspaceID != ""
	if !app.IsTransactional() || filter.OwnerID == "" || now <= 0 || exact == governed {
		return 0, false, errMCPGovernanceInvalid
	}
	params := dbx.Params{
		"connectionId": filter.ConnectionID,
		"clientKey":    filter.ClientKey,
		"ownerId":      filter.OwnerID,
		"workspaceId":  filter.WorkspaceID,
		"exact":        exact,
	}
	predicate := `
		[[connection]].[[owner_id]] = {:ownerId} AND (
			({:exact} = TRUE AND [[connection]].[[id]] = {:connectionId}) OR
			({:exact} = FALSE AND
				({:clientKey} = '' OR [[connection]].[[id]] = {:clientKey} OR [[connection]].[[oauth_client_id]] = {:clientKey}) AND
				EXISTS (
					SELECT 1 FROM {{leafen_mcp_connection_workspaces}} [[scope]]
					WHERE [[scope]].[[connection_id]] = [[connection]].[[id]]
						AND [[scope]].[[workspace_id]] = {:workspaceId}
				)
			)
		)`
	var matched int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_mcp_connections}} [[connection]]
		WHERE ` + predicate).Bind(params).Row(&matched); err != nil {
		return 0, false, err
	}
	if matched == 0 {
		return 0, false, nil
	}
	affected, err := endConnections(app, `[[id]] IN (SELECT [[connection]].[[id]] FROM {{leafen_mcp_connections}} [[connection]] WHERE `+predicate+`)`, params,
		connectionsEnding{At: now, By: filter.By, KeepsSession: filter.KeepsSession, Unsaid: filter.Unsaid})
	if err != nil {
		return 0, false, err
	}
	return affected, true, nil
}
