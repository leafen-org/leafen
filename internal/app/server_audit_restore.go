package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A restore keeps a line in the server audit log, in the data it brings
// back, at the start that switches that data in: the line its request kept
// went with the data it replaced. A whole restore — from a backup or from
// the replica, which brings data.db back and with it every account, login
// and server setting — names the backup and who asked for it from the
// screen; one made from the command line names neither, as a standby taking
// over (which keeps its own line) names no one; one made from the command
// line names the backup it came from — its zip file or snapshot folder — as
// the restored data's note says it (data_epoch.go). Undoing a restore keeps
// a line too, and so does a service's file put back alone, from the screen
// or the command line (restore-service), which names the service and the
// backup, and who asked from the screen.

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
func recordRestoreAudit(app core.App, applied bool, waiting *pendingRestore, cause, backup string) {
	field, to, actor := serverAuditRestore, backup, ""
	if applied && waiting != nil {
		to, actor = waiting.Snapshot, waiting.RequestedBy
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
	if err := insertServerAuditLine(app, actor, field, "", to); err != nil {
		app.Logger().Warn("leafen server audit: the restore kept no line", "error", err)
	}
}

// recordServiceRestoreAudit keeps the line of a service's file put back
// alone from a backup, naming the administrator who asked from the screen.
func recordServiceRestoreAudit(app core.App, service, backup, actor string) {
	if err := insertServerAuditLine(app, actor, serverAuditRestore, service, backup); err != nil {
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
