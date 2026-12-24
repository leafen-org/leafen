package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Kinds of connection a "connection.create" line names, as the person who
// made it would: an agent's key, a Notion integration's token kept for
// moving a Notion workspace in, an app let into the workspace through
// Leafen's Notion-compatible API (its own internal connection, or one it
// signed in with), and an app installed on the server a person let act as
// them (person_apps.go).
const (
	connectionAddedKindAgent        = "agent"
	connectionAddedKindNotionImport = "notion_import"
	connectionAddedKindNotionAPI    = "notion_api"
	connectionAddedKindApp          = "app"
)

// recordConnectionAddedAudit keeps, in the audit log of each workspace's
// organization, that actorID connected something to it — an agent's key, a
// Notion integration's token, an app through the Notion-compatible API —
// named as the connection is (never its key or token), as the log keeps
// one removed ("connection.disconnect"). It writes in the
// transaction that adds the connection, so one isn't kept without the other.
func recordConnectionAddedAudit(
	app core.App, workspaceIDs []string, actorID, connectionID, kind, name string, at int64,
) error {
	for _, workspaceID := range workspaceIDs {
		organizationID := ""
		err := app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}`).
			Bind(dbx.Params{"workspaceId": workspaceID}).Row(&organizationID)
		if errors.Is(err, sql.ErrNoRows) || err == nil && organizationID == "" {
			continue
		}
		if err != nil {
			return err
		}
		if err := insertOrganizationAuditEvent(app, organizationAuditEvent{
			ID:             organizationAuditID(organizationID, "connection.create", connectionID+"\x00"+workspaceID),
			OrganizationID: organizationID, WorkspaceID: workspaceID, ActorID: actorID,
			Action: "connection.create", TargetType: "connection", TargetID: connectionID,
			Metadata: map[string]any{"kind": kind, "name": name}, OccurredAt: at,
		}); err != nil {
			return err
		}
	}
	return nil
}

// recordAgentConnectionAddedAudit is recordConnectionAddedAudit for a
// person's agent connection, named by the name its agent gave.
func recordAgentConnectionAddedAudit(app core.App, connectionID, ownerID string, workspaceIDs []string, at int64) error {
	name := ""
	err := app.DB().NewQuery(`SELECT [[client_name]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}).Row(&name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// An agent connected by a server administrator acts with their rights,
	// the server's administration's among them: the server audit log keeps it.
	if administrator, err := isAdministrator(app, ownerID); err != nil {
		return err
	} else if administrator {
		if err := insertServerAuditLine(app, ownerID, serverAuditAdministratorAgent, "", name); err != nil {
			return err
		}
	} else if len(workspaceIDs) == 0 {
		// One of someone in no workspace is in no organization's log.
		if err := insertServerAuditLine(app, ownerID, serverAuditAgentAdded, "", name); err != nil {
			return err
		}
	}
	return recordConnectionAddedAudit(app, workspaceIDs, ownerID, connectionID, connectionAddedKindAgent, name, at)
}
