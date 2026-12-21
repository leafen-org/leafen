package app

import (
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every change an administrator makes to the server is in its audit log:
// outside access, app policy, continuous replication, a standby's code, its
// pairing and automatic takeover, a backup run by hand and the rest — as
// well as the settings, accounts and backup schedule whose saves keep lines
// of their own with their values. The administration's one boundary
// (admitRouteClass) keeps, for a change that went through and kept no line
// itself, one naming the change by its route, so a change added later is
// kept too. The log keeps what changed: a request answered as done that
// changed nothing — a backup asked for while one runs, a save of the values
// already there, the same request sent again — says so
// (administratorRequestChangedNothing) and keeps no line. Whether a route
// kept its own line is told by its request, not by the time
// (server_audit_own_lines.go). A standby taking
// over, which no request makes, keeps its own (recordStandbyTakeoverAudit),
// and so does an agent a server administrator connects, which acts with
// their rights (recordAgentConnectionAddedAudit).

const (
	serverAuditAdministratorChange = "administrator_change"
	serverAuditStandbyTakeover     = "standby_takeover"
	serverAuditAdministratorAgent  = "administrator_agent_connection"
	// The request's own mark that it changed nothing (administratorRequestChangedNothing).
	administratorChangedNothingKey = "leafenAdministratorChangedNothing"
)

// How an agent reads the log's lines, as Server admin › Audit log words
// them: a line named by its route is read by that route, not by its action
// (2026-12-03: an agent reading a backup it ran by hand as
// administrator_change took it for a change of who is an administrator).
func init() {
	nativeOperationNotes[nativeOperationShape("GET /admin/audit")] = "Newest first, a window at a time (nextCursor); kind " +
		"(account, settings or sign_in) keeps one kind of line. account: what an administrator did to an account (target*), " +
		"named by action — administrator-grant and administrator-revoke make or unmake a server administrator, " +
		accountAuditOwnerHandover + " hands the server's ownership to the target, " + accountAuditOwnerCommand + " names the target owner " +
		"from the server's command line (no actor), state suspends " +
		"(toValue disabled) or brings it back. settings: a server change an administrator made, action the setting's name with " +
		"fromValue and toValue; " + serverAuditAdministratorChange + " is a change with no setting of its own, toValue naming " +
		"its route (POST /admin/backups/schedule/run a backup run by hand, PUT /admin/tunnel outside access), not a change of " +
		"who is an administrator, and a request that changed nothing (a backup asked for while one runs, values saved as " +
		"they were, the same request sent again) keeps none; " + serverAuditStandbyTakeover + " a standby that took over (fromValue the primary); " +
		serverAuditRestore + " a restore, kept in the data it brought back (toValue the backup, fromValue the service when one service's " +
		"data came back alone), and " + serverAuditRestoreUndo + " a restore undone; " + serverAuditReset + " the server reset to an empty one by its owner (toValue the backup made " +
		"before it); " +
		serverAuditAdministratorAgent + " an agent a server administrator connected (toValue its name); " +
		serverAuditServices + " the messenger, the drive or the office turned on or off for everyone (fromValue and toValue the services off before and after); " +
		"sso.<what> what was done in an SSO connection (fromValue its id): toValue user:<id>, the target*, a person its directory sent, changed or " +
		"turned off (sso.scim.user.*) or a login put on or took off company groups (sso.claim.groups), and company_group:<id> <name> (+came -went) a " +
		"company group its directory, an administrator or time changed, whose people GET /admin/sso/company-groups/{groupId}/changes names; " +
		serverAuditWorkspaceContentField +
		"<action> (trash_page, delete_page, take_over_page, delete_file, disable_public) an administrator's change in a workspace, " +
		"fromValue the workspace's name and toValue the page's or file's, kept from before a workspace's content went to its owners. sign_in: one login " +
		"attempt by method, phase and outcome, reasonCode where it failed."
}

// serverAuditWorkspaceContentField started a server audit line's field for
// a server administrator's change in a workspace, its action after it, when
// the server's page held the workspaces' content; the log keeps those lines,
// whose from is the workspace's name and to the page's or file's. A
// workspace's content is its owners' now, their acts in their organization's
// audit log (recordWorkspaceContentEvent).
const serverAuditWorkspaceContentField = "workspace_"

// administratorRequestChangedNothing says, for an administration request
// answered as done, that it changed nothing on the server — what it asked
// for was already under way or already so, or it is the same request sent
// again — so the audit log keeps no line of it.
func administratorRequestChangedNothing(event *core.RequestEvent) {
	event.Set(administratorChangedNothingKey, true)
}

// auditAdministratorChange runs an administration route and, for a change
// that went through, keeps a line of it unless the route kept its own or
// said it changed nothing.
func auditAdministratorChange(event *core.RequestEvent, administrator *core.Record, method, path string) error {
	if method == http.MethodGet || method == http.MethodHead || method == "" {
		return event.Next()
	}
	// Its own line is told by the request (server_audit_own_lines.go).
	window, closeWindow := openAdministratorAuditWindow(event.App, administrator.Id)
	defer closeWindow()
	err := event.Next()
	// Its answer's status, as every API answer's is read (apiErrorFormWriter.Status).
	if status := event.Status(); err != nil || status < http.StatusOK || status >= http.StatusBadRequest {
		return err
	}
	if unchanged, _ := event.Get(administratorChangedNothingKey).(bool); unchanged {
		return nil
	}
	if window.keptItsOwnLine(event, administrator.Id) {
		return nil
	}
	if auditErr := insertServerAuditLine(event.App, administrator.Id, serverAuditAdministratorChange, "", method+" "+path); auditErr != nil {
		event.App.Logger().Warn("leafen server audit: an administrator's change kept no line", "route", method+" "+path, "error", auditErr)
	}
	return nil
}

// recordStandbyTakeoverAudit keeps, on the server that took over, that it
// did and from which primary.
func recordStandbyTakeoverAudit(app core.App, from string) {
	if err := insertServerAuditLine(app, "", serverAuditStandbyTakeover, from, configuredPublicOrigin()); err != nil {
		app.Logger().Warn("leafen server audit: the takeover kept no line", "error", err)
	}
}

// insertServerAuditLine keeps one line of the server audit log's changes,
// its revision its own moment (each such line is one change).
func insertServerAuditLine(app core.App, actorID, field, from, to string) error {
	now := time.Now().UTC()
	_, err := app.DB().Insert("leafen_server_settings_audit_events", dbx.Params{
		"id": core.GenerateDefaultRandomId(), "actor_id": actorID, "revision": now.UnixMicro(), "field": field,
		"from_value": from, "to_value": to, "created_at": now.UnixMilli(),
	}).Execute()
	return err
}
