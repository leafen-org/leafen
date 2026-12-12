package app

import (
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The desktop and phone apps' own server restores as it starts again
// (restoreRestartManual). The person starts it again with "지금 다시 시작" on
// the restore's waiting line: in the phone app's window the app does it
// itself; in a browser — where the desktop app's settings now open, its
// window showing none, and which can't reach the app — the server asks the
// program it runs in to start it again, as for a standby's takeover
// (RestartsWith). Starting it again is the person's step, which the answer
// to a restore names for an agent (scheduled_backup_restore_next.go): a key
// doesn't press it.

const scheduledBackupRestoreRestartPath = apiRoot + "/admin/backups/schedule/restore/restart"

// restoreRestartAsked keeps a second press, before the server has gone, from
// asking for a second start.
var restoreRestartAsked = struct {
	sync.Mutex
	apps map[core.App]bool
}{apps: map[core.App]bool{}}

// restartForWaitingRestore starts the server again, once its answer has
// gone, on a restore that waits for the program it runs in to do so.
func restartForWaitingRestore(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	if restoreRestartMode(event.App) != restoreRestartManual || !event.App.Store().Has(serverRestartStoreKey) {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupRestoreFailed,
			"This server starts again by itself to finish a restore.")
	}
	schedule, err := loadScheduledBackup(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	pending, _, err := readRestoreStatus(event.App.DataDir())
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	}
	if pending == nil {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupRestoreFailed, "No restore waits for the server to start again.")
	}
	if err := event.JSON(http.StatusAccepted, administratorScheduledBackupResult{
		Schedule: projectScheduledBackupWithRestore(event.App, schedule)}); err != nil {
		return err
	}
	app := event.App
	restoreRestartAsked.Lock()
	asked := restoreRestartAsked.apps[app]
	restoreRestartAsked.apps[app] = true
	restoreRestartAsked.Unlock()
	if asked {
		return nil
	}
	time.AfterFunc(restoreRestartDelay, func() {
		err := restartForRestore(app)
		restoreRestartAsked.Lock()
		delete(restoreRestartAsked.apps, app)
		restoreRestartAsked.Unlock()
		if err != nil {
			logDurableJobDiagnostic(app, errorCodeScheduledBackupRestoreFailed, newDiagnosticReference(), "",
				"scheduled-backup", "restore-restart", err)
		}
	})
	return nil
}
