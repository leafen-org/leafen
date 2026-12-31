package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Resetting the server takes it back to an empty one: its workspaces, pages,
// files, the services' data and every account but its owner's go, while the
// owner's account — signed in where it is — and the server's own settings
// (its number and name, address, sign-in, mail, backups) stay, so the owner
// goes on to make a first workspace, and nobody else can take a server left
// open as at its first setup. Only the server's owner resets it, signed in —
// no key, MCP token or agent does — after proving again it is them (by
// password or passkey, where the account has either) and typing the server's
// name (server_reset_confirm.go).
//
// Before anything goes the server backs itself up whole, through the same
// snapshot a scheduled backup writes, into a folder of its own beside the
// data that the reset leaves alone (serverResetBackupRoot); one kept, the
// newest reset's, which "restore" on the same page brings back. While a legal
// hold is in force in it, its organizations' or a service's, a server isn't
// reset, as asked for and as the start that would do it (server_legal_holds.go).
// The reset
// itself is a restore's next start (backup_restore_in_app.go): the server
// starts again, the reset's part of the data folder goes aside, the data
// starts afresh, and what stays is carried over from what went aside
// (server_reset_start.go) before the server answers anyone.

const (
	restoreKindReset = "reset"
	// serverResetBackupFolder, in the data folder's backups folder, keeps
	// the backup made before the last reset.
	serverResetBackupFolder = "server-reset"
	serverResetPath         = "/admin/server-reset"
	// serverResetErases begins the refusal of one while a legal hold is in force.
	serverResetErases = "Resetting this server would erase"
)

func registerServerResetRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+serverResetPath, readServerReset)
	event.Router.POST(apiRoot+serverResetPath, requestServerReset)
	event.Router.POST(apiRoot+serverResetPath+"/passkey", beginServerResetPasskey)
	event.Router.POST(apiRoot+serverResetPath+"/backup/restore", restoreServerResetBackup)
}

func serverResetBackupRoot(dataDir string) string {
	return filepath.Join(dataDir, core.LocalBackupsDirName, serverResetBackupFolder)
}

// readServerReset is what the reset's part of the page shows: whether the
// one asking is the owner and which ways they confirm with — the server's
// name alone for an owner with neither a password nor a passkey, none for one
// whose passkeys are only for other addresses — the server's
// name to type, the backup made before the last reset, and a reset waiting
// for the server to start again.
func readServerReset(event *core.RequestEvent) error {
	user, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	state := administratorServerResetState{Restart: restoreRestartMode(event.App)}
	owner, err := serverOwner(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the server's owner.", err)
	}
	state.Owner = owner != "" && owner == user.Id
	if state.Owner {
		ways, err := personCheckWaysOf(event.App, user)
		if err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the account's login.", err)
		}
		state.Password, state.Passkey, state.NameOnly, state.PasskeyElsewhere = ways.password, ways.passkey, ways.signedInAlone(), ways.passkeyElsewhere()
	}
	holds, err := legalHoldsIn(event.Request.Context(), event.App.DataDir())
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read this server's legal holds.", err)
	}
	// Which they are is the owner's to know, whom they keep from resetting it.
	if state.HoldCount = len(holds); state.Owner {
		state.Holds = legalHoldsListed(holds)
	}
	settings, err := loadAdministratorSettings(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the server's name.", err)
	}
	state.Name, state.Alias = settings.ServerName, settings.ServerAlias
	if snapshot, found := serverResetBackupOf(event.App.DataDir()); found {
		state.Backup = &administratorServerResetBackup{Snapshot: snapshot.Name, CreatedAt: snapshot.CreatedAt, Bytes: snapshot.Bytes}
	}
	if pending, _, err := readRestoreStatus(event.App.DataDir()); err == nil && pending != nil && pending.Kind == restoreKindReset {
		state.Pending = true
	}
	return event.JSON(http.StatusOK, state)
}

// serverResetBackupOf is the backup made before the last reset, when one is
// kept and reads.
func serverResetBackupOf(dataDir string) (administratorScheduledBackupSnapshot, bool) {
	root := serverResetBackupRoot(dataDir)
	if _, err := os.Stat(root); err != nil {
		return administratorScheduledBackupSnapshot{}, false
	}
	snapshots, err := listBackupSnapshotsIn(newFolderBackupStore(root), scheduledBackupSecret{})
	if err != nil {
		return administratorScheduledBackupSnapshot{}, false
	}
	for _, snapshot := range snapshots {
		if snapshot.Readable {
			return snapshot, true
		}
	}
	return administratorScheduledBackupSnapshot{}, false
}

// requestServerReset backs the server up and leaves the reset for the next
// start, which the server makes at once where it starts itself again.
func requestServerReset(event *core.RequestEvent) error {
	owner, ok, err := serverResetOwner(event)
	if !ok {
		return err
	}
	if refused, err := refuseWhileServerHeld(event, serverResetErases, true); refused {
		return err
	}
	input := administratorServerResetInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check what was sent to reset the server.", bodyRefusalReason("server reset", err)))
	}
	if err := checkServerResetName(event.App, owner, input); err != nil {
		return serverResetError(event, err)
	}
	if err := confirmServerResetOwner(event.App, owner, input, currentBrowserSessionID(event), event.Request); err != nil {
		return serverResetError(event, err)
	}
	schedule, err := loadScheduledBackup(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	if pending, _, err := readRestoreStatus(event.App.DataDir()); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	} else if pending != nil {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupRestorePending, "A restore or a reset waits for the server to start again.")
	}
	// One backup, restore or reset at a time, held until the reset is left
	// for the next start.
	if event.App.Store().Has(core.StoreKeyActiveBackup) {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupBusy, "A backup or restore is running.")
	}
	event.App.Store().Set(core.StoreKeyActiveBackup, "leafen-server-reset")
	// The reset's line goes in the data it leaves, as it starts again
	// (recordRestoreAudit).
	keptOwnAuditLine(event)
	app := event.App
	return runRestoreAnswering(event, stagedRestore{
		operation: "server-reset",
		stage: func(ctx context.Context, progress *backupProgress) error {
			return stageServerReset(withBackupProgress(ctx, progress), app, owner.Id, time.Now())
		},
		release: func() {},
		codeOf:  serverResetFailureCode,
		answer: func(err error, reason string) error {
			if err == nil {
				return answerRestoreRequest(event, schedule)
			}
			return answerRestoreFailure(event, serverResetFailureCode(err), "Couldn't back the server up before resetting it", reason)
		},
	})
}

// stageServerReset makes the backup the reset keeps and then leaves the
// reset's note for the next start; nothing of the data goes before both are
// on disk.
func stageServerReset(ctx context.Context, app core.App, ownerID string, now time.Time) error {
	if err := requireRestoreSwitch(app.DataDir()); err != nil {
		return err
	}
	root := serverResetBackupRoot(app.DataDir())
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	outcome, err := writeScheduledBackupSnapshotWith(ctx, app, newFolderBackupStore(root), 1, scheduledBackupSecret{}, now)
	if err != nil {
		return err
	}
	backupProgressFrom(ctx).step(backupProgressStepFinishing, 0, 0)
	work := restoreWorkDir(app.DataDir())
	staged := filepath.Join(work, restoreStagedName)
	if err := newRestoreFolder(staged); err != nil {
		return err
	}
	if err := leaveRestoreNote(staged, work, pendingRestore{
		Kind: restoreKindReset, Phase: restorePhaseReady, Snapshot: outcome.Snapshot, SHA256: outcome.ManifestSHA256,
		Source: restoreStagedName, Keep: restoreBeforePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(),
		RequestedBy: ownerID,
	}); err != nil {
		_ = dropRestoreFolder(staged)
		return err
	}
	return nil
}

// serverResetFailureCode is why the reset's backup couldn't be made, as a
// scheduled backup's run tells it.
func serverResetFailureCode(err error) string {
	return scheduledBackupErrorCode(err)
}

// restoreServerResetBackup puts the backup made before the last reset back,
// as a restore of any backup: the data held now goes aside to undo it.
func restoreServerResetBackup(event *core.RequestEvent) error {
	administrator, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	schedule, err := loadScheduledBackup(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	if pending, _, err := readRestoreStatus(event.App.DataDir()); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	} else if pending != nil {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupRestorePending, "A restore or a reset waits for the server to start again.")
	}
	snapshot, found := serverResetBackupOf(event.App.DataDir())
	if !found {
		return apiError(event, http.StatusNotFound, errorCodeServerResetBackupMissing, "No backup made before a reset is kept.")
	}
	if event.App.Store().Has(core.StoreKeyActiveBackup) {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupBusy, "A backup or restore is running.")
	}
	event.App.Store().Set(core.StoreKeyActiveBackup, "leafen-restore")
	handed := false
	defer func() {
		if !handed {
			event.App.Store().Remove(core.StoreKeyActiveBackup)
		}
	}()
	store := newFolderBackupStore(serverResetBackupRoot(event.App.DataDir()))
	source, err := openScheduledBackupSnapshotWith(store, scheduledBackupRootName,
		scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupSnapshotsName, snapshot.Name), "", scheduledBackupSecret{})
	if err != nil {
		return apiError(event, http.StatusNotFound, errorCodeScheduledBackupSnapshotUnavailable, "That backup can't be opened.")
	}
	source.writers, _ = scheduledBackupWritersOf(event.App.DataDir())
	source.requestedBy = administrator.Id
	work := restoreWorkDir(event.App.DataDir())
	handed = true
	return runRestoreAnswering(event, stagedRestore{
		operation: "server-reset-backup",
		stage: func(_ context.Context, progress *backupProgress) error {
			source.progress = progress
			return stageRestore(work, source, snapshot.Name, time.Now())
		},
		release: func() {},
		codeOf:  snapshotRestoreFailureCode,
		answer: func(err error, reason string) error {
			if err == nil {
				return answerRestoreRequest(event, schedule)
			}
			return answerSnapshotRestoreFailure(event, err, reason)
		},
	})
}
