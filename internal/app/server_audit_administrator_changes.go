package app

import (
	"net/http"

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
	// What someone in no workspace answered an agent's request to connect, and the agent they connected: no
	// organization's audit log is theirs to hold it (recordMCPDeviceDecision, recordAgentConnectionAddedAudit).
	serverAuditAgentAllowed  = "agent_request_allowed"
	serverAuditAgentDeclined = "agent_request_declined"
	serverAuditAgentAdded    = "agent_connection"
	// What came of an agent connected so, a server administrator's too: disconnected, its key made again or run out,
	// what it may do changed (recordConnectionLine).
	serverAuditAgentEnded     = "agent_connection_ended"
	serverAuditAgentRefreshed = "agent_connection_refreshed"
	serverAuditAgentExpired   = "agent_connection_expired"
	serverAuditAgentChanged   = "agent_connection_changed"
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
		serverAuditRestore + " a restore made, kept in the data it brought back (toValue the backup, fromValue the service when one service's " +
		"data came back alone, and app the app where it is one's; commandLine true and no actorId for one the server's command line made, firstSetup and no actorId for one made in the server's " +
		"first setup, screen or agent) — " +
		"a route's line of one is only the asking (POST /admin/backups/schedule/restore) or the calling off before it ran (DELETE) —, and " + serverAuditRestoreUndo + " a restore undone; " + serverAuditReset + " the server reset to an empty one by its owner (toValue the backup made " +
		"before it); " +
		serverAuditAdministratorAgent + " an agent a server administrator connected (toValue its name); of someone in no workspace, whose " +
		"agents no organization's log has, " + serverAuditAgentAllowed + " and " + serverAuditAgentDeclined + " their answer to an agent that asked to " +
		"connect (fromValue the address it asked from), and " + serverAuditAgentAdded + " one connected (toValue its name); " +
		serverAuditAgentEnded + ", " + serverAuditAgentRefreshed + ", " + serverAuditAgentExpired + " and " + serverAuditAgentChanged + " what came of either's (toValue its name): " +
		"disconnected, its key made again or run out, and what it may do changed; and through on any account or settings line the agent it came through; " +
		"app_<what> what was done to an installed app or page plugin, and apps_<what> what was set for every app: app names it (name, version, plugin) and says " +
		"of the part it is about, from and to how that stood before and after — a version, on or off, running or why it was stopped, or for who may use or " +
		"manages it everyone, guests too or how many people and groups, never who —, and opened and shut the parts of its manifest turned on and left off; no " +
		"actorId is what the server did by itself, as a new version that came automatically, and a secret, an address or an account is named and its value never kept " +
		"(app_room_restored a room it keeps, to, restored from the copy of from; app_data_taken its data exported, to started and then downloaded for each " +
		"download, from the part of it where it is several; app_changed names a route alone, in to); " +
		serverAuditServices + " the messenger, the drive or the office turned on or off for everyone (fromValue and toValue the services off before and after); " +
		serverAuditServiceOwner + "<service> a workspace of a service whose ownership the server's owner transferred (fromValue the workspace's name, toValue user:<id> and the target* its new primary owner); " +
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
// naming the agent it came through (insertServerAuditDetails).
func insertServerAuditLine(app core.App, actorID, field, from, to string) error {
	return insertServerAuditDetails(app, actorID, field, from, to, serverAuditThrough(app))
}
