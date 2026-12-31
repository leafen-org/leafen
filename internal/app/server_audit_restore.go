package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// A restore keeps a line in the server audit log, in the data it brings
// back, at the start that switches that data in: the line its request kept
// went with the data it replaced. A whole restore — from a backup or from
// the replica, which brings data.db back and with it every account, login
// and server setting — names the backup and who asked for it from the
// screen; one made in the server's first setup, before it had anyone, says
// that, and whether an agent with the screen's restore code made it; one made
// from the command line, where Leafen knows no one to name, says so, and names the backup it came from — its zip file or
// snapshot folder — as the restored data's note says it (data_epoch.go). A
// standby taking over keeps its own line, which names no one. Undoing a
// restore keeps a line too, and so does a service's file put back alone,
// from the screen or the command line (restore-service), which names the
// service — the app, for one installed app's data — and the backup, and who
// asked from the screen. That a restore was asked for, or called off before
// the start that would have made it, are lines of their requests
// (auditAdministratorChange), which say so and not that it was done.

const (
	serverAuditRestore     = "restore"
	serverAuditRestoreUndo = "restore_undo"
	// A reset keeps its line in the data it leaves, naming the backup made
	// before it and the owner who asked (server_reset.go).
	serverAuditReset = "server_reset"
)

// recordRestoreAudit keeps the line of the restore, or its undoing, a start
// switched in: applied for one asked for from the screen (waiting its note),
// else one the command line made from backup.
func recordRestoreAudit(app core.App, applied bool, waiting *pendingRestore, cause, backup string, unsent map[string]int) {
	field, to, actor := serverAuditRestore, backup, ""
	// Data put in place by hand, as the copy kept before an update is, has
	// a note that names no backup: no command made it.
	details := serverAuditDetails{CommandLine: !applied && backup != "", Unsent: unsent}
	if applied && waiting != nil {
		to, actor, details.FirstSetup = waiting.Snapshot, waiting.RequestedBy, waiting.FirstSetup
		switch {
		case cause == dataEpochCauseMove || strings.HasPrefix(waiting.Snapshot, standbySnapshotPrefix):
			// A server moved in brings its own data, no restore; a standby
			// taking over keeps its own line (recordStandbyTakeoverAudit).
			return
		case cause == dataEpochCauseUndo:
			field = serverAuditRestoreUndo
		case cause == dataEpochCauseReset:
			field = serverAuditReset
		}
	}
	if err := insertServerAuditDetails(app, actor, field, "", to, details.kept()); err != nil {
		app.Logger().Warn("leafen server audit: the restore kept no line", "error", err)
	}
}

// recordServiceRestoreAudit keeps the line of a service's file put back
// alone from a backup, naming the administrator who asked from the screen,
// or saying the command line did (restore-service).
func recordServiceRestoreAudit(app core.App, service, backup, actor string, commandLine bool) {
	details := serverAuditDetails{CommandLine: commandLine}
	if file, found := datafiles.Lookup(service); found && file.App != nil {
		whose, err := file.App(context.Background(), app.DataDir())
		if err != nil {
			app.Logger().Warn("leafen server audit: whose data was restored couldn't be read", "service", service, "error", err)
		} else {
			details.App = serverAuditAppOf(account.Administered{App: account.AdministeredApp{ID: whose.ID, Names: whose.Names, Version: whose.Version}})
		}
	}
	if err := insertServerAuditDetails(app, actor, serverAuditRestore, service, backup, details.kept()); err != nil {
		app.Logger().Warn("leafen server audit: the service's restore kept no line", "service", service, "error", err)
	}
}

// requestingAdministrator is the administrator a request to restore came
// from, whom the restore's line names.
func requestingAdministrator(event *core.RequestEvent) string {
	if user, ok := authenticatedUser(event); ok {
		return user.Id
	}
	return ""
}
