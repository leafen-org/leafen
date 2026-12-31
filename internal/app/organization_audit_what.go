package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an organization's audit line says beyond who and when, for an
// auditor's questions — who read the price envelope before the deadline,
// when was the form closed, who turned the DLP rule off — to be answered
// from the log and its CSV: the way a change came in, what a query read, a
// form's audience before and after.

// connectionVia is the way in a connection's reads and changes are kept
// under: an agent's connection or a token's (MCP), or an app's or a
// Notion-compatible one's (API).
func connectionVia(connection pageHistoryConnection) string {
	if pageHistoryConnectionKind(connection.ID) == "agent" && !connection.App {
		return contentReadViaMCP
	}
	return contentReadViaAPI
}

// auditConnectionMetadata names, on a line written while a change goes
// through a connection, its way in (connectionVia) and the connection, as
// the read log's lines name theirs ("via", "client"). A line that names its way already keeps it; a
// change made in the app's own screens names none.
func auditConnectionMetadata(app core.App, actorID string, metadata map[string]any) {
	if _, named := metadata["via"]; named {
		return
	}
	connection := pageHistoryConnectionOf(app)
	if connection.Name == "" {
		return
	}
	metadata["via"] = connectionVia(connection)
	if _, named := metadata["client"]; !named {
		metadata["client"] = connection.Name
	}
	auditAppRunPerson(app, actorID, metadata, connection.AppRun)
}

// auditAppRunPerson names, on a line of what an app did as itself, whose run
// did it — who pressed its button, or whose agent or automation called it —
// by account: the line's own actor is the app's account, and who took a row
// away through an app was told nowhere. Their name is read with the line
// (organizationAuditForNameSQL), as an actor's is.
func auditAppRunPerson(app core.App, actorID string, metadata map[string]any, runID string) {
	if runID == "" {
		return
	}
	var person string
	// dropped read: names who set an app off on the audit line only; unread, the line names the app alone
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[subject]] FROM {{leafen_app_runs}} WHERE [[id]] = {:run}`).
		Bind(dbx.Params{"run": runID}), &person); err == nil && person != "" && person != actorID {
		metadata["forUserId"] = person
	}
}

// databaseSQLAuditSources names the databases an agent's query read, as the
// line's name and its sources: their titles now, each by its id too.
func databaseSQLAuditSources(app core.App, sources []databaseSQLAuthorizedSource) (string, []map[string]string) {
	named := make([]map[string]string, 0, len(sources))
	titles := make([]string, 0, len(sources))
	for _, source := range sources {
		title := ""
		// dropped read: names the database on the audit line only; unread, it is named by its id
		_ = app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": source.ID}).Row(&title)
		title = strings.TrimSpace(title)
		named = append(named, map[string]string{"id": source.ID, "pageId": source.PageID, "name": title})
		if title != "" {
			titles = append(titles, title)
		}
	}
	return strings.Join(titles, ", "), named
}

// recordFormAudienceAudit puts a form's audience changed — opened to the
// workspace or the web, or closed — in the audit log of its workspace's
// organization with the audience before and after and the form view's name
// as it reads now; a workspace outside an organization keeps none.
// setFormAudience, the one way an audience changes, calls it.
func recordFormAudienceAudit(app core.App, link storedFormLink, actorID, from, to string) error {
	if from == to {
		return nil
	}
	organizationID := ""
	err := app.DB().NewQuery(`SELECT COALESCE([[organization]], '') FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": link.WorkspaceID}).Row(&organizationID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && organizationID == "") {
		return nil
	}
	if err != nil {
		return err
	}
	viewName := ""
	err = app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_database_views}} WHERE [[id]] = {:id} AND [[page_id]] = {:pageId}`).
		Bind(dbx.Params{"id": link.ViewID, "pageId": link.PageID}).Row(&viewName)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return recordOrganizationAuditEvent(app, organizationAuditEvent{
		OrganizationID: organizationID, WorkspaceID: link.WorkspaceID, ActorID: actorID,
		Action: "database.form.audience_changed", TargetType: "view", TargetID: link.ViewID,
		Metadata: map[string]any{"name": viewName, "pageId": link.PageID, "from": from, "to": to},
	})
}

// DLPPolicyAuditChanges are the settings a DLP policy save changed, before
// and after: a switch on or off, the content check's mode, and the number
// of sensitive terms — never the terms, which the log must not spread.
func DLPPolicyAuditChanges(current dlpPolicyResponse, next dlpPolicyInput) []map[string]any {
	changes := []map[string]any{}
	add := func(setting string, from, to any, changed bool) {
		if changed {
			changes = append(changes, map[string]any{"setting": setting, "from": from, "to": to})
		}
	}
	add("enabled", current.Enabled, next.Enabled, current.Enabled != next.Enabled)
	add("contentScanMode", current.ContentScanMode, next.ContentScanMode, current.ContentScanMode != next.ContentScanMode)
	add("sensitiveTerms", len(current.SensitiveTerms), len(next.SensitiveTerms),
		strings.Join(current.SensitiveTerms, "\x00") != strings.Join(next.SensitiveTerms, "\x00"))
	add("blockPublicSharing", current.BlockPublicSharing, next.BlockPublicSharing, current.BlockPublicSharing != next.BlockPublicSharing)
	add("blockExternalSharing", current.BlockExternalSharing, next.BlockExternalSharing, current.BlockExternalSharing != next.BlockExternalSharing)
	add("blockFileDownloads", current.BlockFileDownloads, next.BlockFileDownloads, current.BlockFileDownloads != next.BlockFileDownloads)
	add("blockExports", current.BlockExports, next.BlockExports, current.BlockExports != next.BlockExports)
	return changes
}
