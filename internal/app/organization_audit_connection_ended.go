package app

import (
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// endedConnection is an agent's connection disconnected, as the audit log
// names it.
type endedConnection struct {
	ID         string `db:"id"`
	OwnerID    string `db:"owner_id"`
	Name       string `db:"client_name"`
	AppInstall string `db:"app_install_id"`
	// With is the connection it ended with, which had let it in; "" for one
	// disconnected itself.
	With string `db:"created_by_connection"`
	// EndedAt is when its key ran out, for one that did.
	EndedAt int64 `db:"ended_at"`
}

// recordConnectionsEnded keeps, in the audit log of each workspace's
// organization they reached, that by disconnected agents' connections, as
// the log keeps one added (recordAgentConnectionAddedAudit): each by its
// name, whose it was where that is someone else, and the one it ended with
// where that had let it in. An administrator's agent, or one in no
// workspace, is in the server's log, as its adding is. It writes in the
// transaction that ends them.
func recordConnectionsEnded(app core.App, ended []endedConnection, by string, at int64) error {
	for _, connection := range ended {
		// Its person's other open screens read their agents again (mcp_connections_follow.go).
		noteMCPConnectionsChanged(app, connection.OwnerID)
		// An app's own delegation isn't an agent its person connected.
		if connection.AppInstall != "" {
			continue
		}
		actor := by
		if actor == "" {
			actor = connection.OwnerID
		}
		about := map[string]any{"kind": connectionAddedKindAgent, "name": connection.Name}
		if actor != connection.OwnerID {
			about["person"] = connection.OwnerID
		}
		if connection.With != "" {
			name := ""
			err := app.DB().NewQuery(`SELECT [[client_name]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": connection.With}).Row(&name)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			about["with"] = name
		}
		if err := recordConnectionLine(app, connection, actor, "connection.disconnect", about, at); err != nil {
			return err
		}
	}
	return nil
}

// serverAuditConnectionLines are those lines' names in the server's log.
var serverAuditConnectionLines = map[string]string{
	"connection.disconnect": serverAuditAgentEnded, "connection.refresh": serverAuditAgentRefreshed,
	"connection.expire": serverAuditAgentExpired, "connection.change": serverAuditAgentChanged,
}

// recordConnectionLine writes a line of an agent's connection in the audit
// log of each organization it reaches, or in the server's: one for each
// workspace of its person's, none for the page plugins' an agent connection
// reaches beside them, as its making writes them (connection_plugin_workspaces.go).
func recordConnectionLine(app core.App, connection endedConnection, actor, action string, about map[string]any, at int64) error {
	workspaces := []struct {
		ID           string `db:"workspace_id"`
		Organization string `db:"organization"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[scope]].[[workspace_id]], [[workspace]].[[organization]] FROM {{leafen_mcp_connection_workspaces}} [[scope]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[scope]].[[workspace_id]]
		WHERE [[scope]].[[connection_id]] = {:id} AND NOT (
			EXISTS (SELECT 1 FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id} AND [[agent_connection]] = 1)
			AND EXISTS (SELECT 1 FROM {{leafen_app_workspaces}} [[app_own]] WHERE [[app_own]].[[workspace_id]] = [[scope]].[[workspace_id]]))
		ORDER BY [[scope]].[[workspace_id]]`).Bind(dbx.Params{"id": connection.ID}).All(&workspaces); err != nil {
		return err
	}
	administrator, err := isAdministrator(app, connection.OwnerID)
	if err != nil {
		return err
	}
	if inServer, kept := serverAuditConnectionLines[action]; kept && (administrator || len(workspaces) == 0) {
		if err := insertServerAuditLine(app, actor, inServer, "", connection.Name); err != nil {
			return err
		}
	}
	withReaches := []string{}
	if connection.With != "" {
		if withReaches, err = loadMCPConnectionWorkspaces(app, connection.With); err != nil {
			return err
		}
	}
	for _, workspace := range workspaces {
		if workspace.Organization == "" {
			continue
		}
		about := about
		// The agent it ended with is named only where that one reached too.
		if connection.With != "" && !slices.Contains(withReaches, workspace.ID) {
			about = maps.Clone(about)
			delete(about, "with")
		}
		if err := insertOrganizationAuditEvent(app, organizationAuditEvent{
			ID:             organizationAuditID(workspace.Organization, action, connection.ID+"\x00"+workspace.ID+"\x00"+strconv.FormatInt(at, 10)),
			OrganizationID: workspace.Organization, WorkspaceID: workspace.ID, ActorID: actor, Action: action,
			TargetType: "connection", TargetID: connection.ID, Metadata: about, OccurredAt: at,
		}); err != nil {
			return err
		}
	}
	return nil
}

// noteMCPTokenChanged keeps a line of a token's key made again, or of what
// changed in what its agent may do: which tools and pages it has, and
// whether it asks its person first. Its name, icon and words aren't told.
// The change stands where the line can't be written.
func noteMCPTokenChanged(app core.App, by string, before, after storedMCPToken, refreshed bool) {
	about, action := map[string]any{"kind": connectionAddedKindAgent, "name": after.ClientName}, "connection.refresh"
	if !refreshed {
		changed := []string{}
		if before.DisabledTools != after.DisabledTools {
			changed = append(changed, "tools")
		}
		if before.AllPages != after.AllPages || before.PageIDs != after.PageIDs {
			changed = append(changed, "pages")
		}
		if before.AsksAction != after.AsksAction {
			changed, about["handsAllOver"] = append(changed, "handsAllOver"), !after.AsksAction
		}
		if len(changed) == 0 {
			return
		}
		about["changed"], action = changed, "connection.change"
	}
	if err := recordConnectionLine(app, endedConnection{ID: after.ID, OwnerID: by, Name: after.ClientName}, by, action, about, time.Now().UnixMilli()); err != nil {
		app.Logger().Warn("leafen audit: a token's change kept no line", "connection", after.ID, "action", action, "error", err)
	}
}

// recordConnectionsExpired keeps a line of each agent's connection whose key
// ran out since the last look, once for each key.
func recordConnectionsExpired(app core.App, now int64) error {
	return app.RunInTransaction(func(txApp core.App) error {
		expired := []endedConnection{}
		if err := txApp.DB().NewQuery(`UPDATE {{leafen_mcp_connections}} SET [[expiry_noted]] = ` + connectionEndsSQL + `
			WHERE [[revoked_at]] = 0 AND [[app_install_id]] = '' AND ` + connectionEndsSQL + ` BETWEEN 1 AND {:now} AND [[expiry_noted]] <> ` + connectionEndsSQL + `
			RETURNING [[id]], [[owner_id]], [[client_name]], [[expiry_noted]] AS [[ended_at]]`).Bind(dbx.Params{"now": now}).All(&expired); err != nil {
			return err
		}
		for _, connection := range expired {
			if err := recordConnectionLine(txApp, connection, connection.OwnerID, "connection.expire",
				map[string]any{"kind": connectionAddedKindAgent, "name": connection.Name}, connection.EndedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

// connectionEndsSQL is when a connection stops by itself: its key's end, or
// for an app connected over OAuth, which renews its key, the end of what
// renews it; 0 for one with no end.
const connectionEndsSQL = `(CASE WHEN [[oauth_client_id]] = '' THEN [[token_expires_at]] ELSE [[refresh_expires_at]] END)`
