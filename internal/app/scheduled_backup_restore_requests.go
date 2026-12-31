package app

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	// A server starts itself again to finish a restore (server_restart.go);
	// an app's own server restores as it starts again, a step the person
	// takes (scheduled_backup_restore_restart.go).
	restoreRestartAutomatic = "automatic"
	restoreRestartManual    = "manual"
	restoreRestartDelay     = time.Second
)

// restartForRestore starts the server again to finish a restore or a
// takeover; tests put a recorder in its place.
var restartForRestore = restartServer

func registerScheduledBackupRestoreRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/admin/backups/schedule/snapshots", listScheduledBackupSnapshots)
	event.Router.POST(apiRoot+"/admin/backups/schedule/restore", requestScheduledBackupRestore)
	event.Router.DELETE(apiRoot+"/admin/backups/schedule/restore", cancelScheduledBackupRestore)
	event.Router.POST(apiRoot+"/admin/backups/schedule/restore/undo", requestScheduledBackupRestoreUndo)
	event.Router.DELETE(apiRoot+"/admin/backups/schedule/restore/kept/{folder}", deleteRestoreAside)
	event.Router.POST(apiRoot+serviceRestorePath, requestServiceRestore)
	event.Router.POST(scheduledBackupRestoreRestartPath, restartForWaitingRestore)
}

// restoreRestartMode says whether the server starts itself again to finish
// a restore, or its person starts the app's own server again
// (scheduled_backup_restore_restart.go).
func restoreRestartMode(app core.App) string {
	if app.Store().Has(localOwnerStoreKey) {
		return restoreRestartManual
	}
	return restoreRestartAutomatic
}

// listScheduledBackupSnapshots lists the backup folder's whole snapshots,
// newest first: when each was made, how much it holds, whether it is sealed
// and opens with the schedule's password, and whether another server made
// it.
func listScheduledBackupSnapshots(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	schedule, err := loadScheduledBackup(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	list := administratorScheduledBackupSnapshotList{Snapshots: []administratorScheduledBackupSnapshot{}}
	if !schedule.targetSet() {
		return event.JSON(http.StatusOK, list)
	}
	secret, err := scheduledBackupSecretOf(event.App, schedule)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	// Why the backups can't be read says what the place answered
	// (backup_failure_reason.go).
	secrets := scheduledBackupSecrets(event.App, schedule)
	ctx, app := event.Request.Context(), event.App
	snapshots, err := readBackupPlaceAnswering(app, schedule, func(heard *replicaPlaceHeard) ([]administratorScheduledBackupSnapshot, error) {
		store, err := openScheduledBackupStore(ctx, app, schedule)
		if err != nil {
			return nil, err
		}
		defer closeScheduledBackupStore(store)
		store = heard.over(store)
		snapshots, err := listOwnBackupSnapshotsIn(store, secret, schedule.LastSnapshot)
		if err != nil {
			return nil, err
		}
		// Another server's backups in the place show apart from this server's
		// (scheduled_backup_writer.go).
		if err := markOtherServerSnapshots(app, store, snapshots); err != nil {
			return nil, errBackupWritersUnread{err}
		}
		return snapshots, nil
	})
	if errors.As(err, &errBackupWritersUnread{}) {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	} else if err != nil {
		apiErrorBecause(event, backupFailureReason(err, secrets...), backupFailureCause(err))
		return apiErrorFrom(event, http.StatusServiceUnavailable, snapshotListErrorCode(err), "Couldn't read the backups: "+backupFailureReason(err, secrets...)+".", err)
	}
	own := 0
	for _, snapshot := range snapshots {
		if !snapshot.OtherServer {
			own++
		}
	}
	list.Snapshots, list.Missing = snapshots, scheduledBackupsMissing(schedule, own)
	return event.JSON(http.StatusOK, list)
}

// errBackupWritersUnread is this server's own record of its backups not read,
// where the place was.
type errBackupWritersUnread struct{ error }

// listBackupSnapshotsIn lists a place's whole snapshots, newest first: when
// each was made, how much it holds, whether it is sealed and opens with the
// secret given, and whether its list is damaged, which nothing opens. A
// place with no backups yet lists none, and one that isn't there itself
// fails with why (backupPlaceGone; 2026-12-30: a folder whose disk was taken
// out read as one never backed up to).
func listBackupSnapshotsIn(store scheduledBackupStore, secret scheduledBackupSecret) ([]administratorScheduledBackupSnapshot, error) {
	return listOwnBackupSnapshotsIn(store, secret, "")
}

// listOwnBackupSnapshotsIn lists the place this server makes its backups in,
// last the one it made last.
func listOwnBackupSnapshotsIn(store scheduledBackupStore, secret scheduledBackupSecret, last string) ([]administratorScheduledBackupSnapshot, error) {
	snapshots, secret := []administratorScheduledBackupSnapshot{}, secret.forOneLook()
	root := scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupSnapshotsName)
	entries, err := store.List(root)
	// A file standing where the folder was has no folder in it (ENOTDIR).
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return snapshots, backupPlaceGone(store)
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		path := scheduledBackupStoreJoin(root, entry.Name)
		if !entry.Dir || !restoreSnapshotNameValid(entry.Name) || !scheduledBackupManifestPresent(store, path) {
			continue
		}
		item := administratorScheduledBackupSnapshot{Name: entry.Name}
		item.Sealed = !scheduledBackupStoreExists(store, scheduledBackupStoreJoin(path, scheduledBackupManifestName))
		// Of its list only how many files and how much they hold are kept.
		source, err := openScheduledBackupSnapshotWith(store, scheduledBackupRootName, path, "", secret)
		// A place that broke off as it was read is not a backup the secret
		// doesn't open.
		if errors.Is(err, errBackupPlaceCut) {
			return nil, err
		}
		// Nothing opens one whose list is damaged: no secret, nor waiting.
		item.Damaged = errors.Is(err, errBackupListDamaged)
		if err == nil {
			item.Readable, item.CreatedAt, item.Files = true, source.manifest.CreatedAt, source.files
			item.Bytes = source.manifest.Database.Bytes + source.filesBytes
			// The services whose files it holds, any of which comes back alone.
			for _, service := range source.manifest.Services {
				item.Services = append(item.Services, service.Service)
				item.Bytes += service.Bytes
			}
		}
		snapshots = append(snapshots, item)
	}
	sort.Slice(snapshots, func(left, right int) bool { return snapshots[left].Name < snapshots[right].Name })
	names := make([]string, len(snapshots))
	for index := range snapshots {
		names[index] = snapshots[index].Name
	}
	// One a clock that ran ahead named for a time still to come is older than those made since. The server's
	// last is the newest there, too soon after a start to tell which clock is wrong; by its name alone where
	// none is: a server whose data was put back knows one made before.
	now := time.Now()
	if len(names) == 0 || names[len(names)-1] <= scheduledBackupNameAhead(now) {
		last = ""
	}
	names = scheduledBackupSnapshotsAsMade(names, last, now)
	slices.SortFunc(snapshots, func(left, right administratorScheduledBackupSnapshot) int {
		return slices.Index(names, right.Name) - slices.Index(names, left.Name)
	})
	return snapshots, nil
}

// snapshotListErrorCode: a place that answers oddly is one whose backups
// can't be read now, as one that doesn't answer.
func snapshotListErrorCode(err error) string {
	code := scheduledBackupErrorCode(err)
	if code == errorCodeScheduledBackupFailed {
		code = errorCodeScheduledBackupFolderUnavailable
	}
	return code
}

// requestScheduledBackupRestore puts the chosen snapshot together beside
// the data and leaves the note the next start follows, then starts the
// server again where it can.
func requestScheduledBackupRestore(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	input := administratorScheduledBackupRestoreInput{}
	if err := event.BindBody(&input); err != nil || !restoreSnapshotNameValid(strings.TrimSpace(input.Snapshot)) {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "Choose a backup to restore.")
	}
	return restoreFromSnapshot(event, strings.TrimSpace(input.Snapshot),
		func(work string, source scheduledBackupSnapshotSource, name string, now time.Time) error {
			return stageRestore(work, source, name, now)
		})
}

// restoreFromSnapshot opens the snapshot by its name in the backups' place
// and has stage put it together beside the data, apart from the request,
// leaving the note the next start follows: the whole server's data, or a
// service's alone (backup_restore_service_screen.go).
func restoreFromSnapshot(event *core.RequestEvent, name string,
	stage func(work string, source scheduledBackupSnapshotSource, name string, now time.Time) error) error {
	schedule, err := loadScheduledBackup(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	if !schedule.targetSet() {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupInputInvalid, "Choose where backups go first.")
	}
	work := restoreWorkDir(event.App.DataDir())
	if pending, _, err := readRestoreStatus(event.App.DataDir()); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	} else if pending != nil {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupRestorePending, "A restore waits for the server to start again.")
	}
	// One backup or restore at a time, with PocketBase's own as well; the
	// restore holds it until it ends, past the answer if need be.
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
	secret, err := scheduledBackupSecretOf(event.App, schedule)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	// Read apart from the request, which may be answered first.
	store, err := openScheduledBackupStore(context.WithoutCancel(event.Request.Context()), event.App, schedule)
	if err != nil {
		return apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeScheduledBackupFolderUnavailable, "Couldn't read the backups.", err)
	}
	store = restoreBackupStore(event.App, schedule, store)
	defer func() {
		if !handed {
			closeScheduledBackupStore(store)
		}
	}()
	source, err := openScheduledBackupSnapshotWith(store, scheduledBackupRootName,
		scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupSnapshotsName, name), "", secret)
	if code := restoreUnopened(err); err != nil && code != "" {
		reason := backupFailureReason(err, scheduledBackupSecrets(event.App, schedule)...)
		apiErrorBecause(event, reason, backupFailureCause(err))
		return answerRestoreFailure(event, code, restoreDamagedMessage, reason)
	} else if err != nil {
		return apiError(event, http.StatusNotFound, errorCodeScheduledBackupSnapshotUnavailable, "That backup can't be opened.")
	}
	source.writers, _ = scheduledBackupWritersOf(event.App.DataDir())
	source.requestedBy = requestingAdministrator(event)
	// A key's call asks its person once the backup opens
	// (user_key_acting_ask.go); whether it holds what its list says shows
	// only as it is put together.
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	// Put together apart from the request, showing how far it has got as a
	// backup does (backup_restore_background.go).
	handed = true
	return runRestoreAnswering(event, stagedRestore{
		operation: "scheduled-backup",
		stage: func(_ context.Context, progress *backupProgress) error {
			source.progress = progress
			return stage(work, source, name, time.Now())
		},
		release: func() { closeScheduledBackupStore(store) },
		codeOf:  snapshotRestoreFailureCode,
		secrets: scheduledBackupSecrets(event.App, schedule),
		answer: func(err error, reason string) error {
			if err == nil {
				return answerRestoreRequest(event, schedule)
			}
			return answerSnapshotRestoreFailure(event, err, reason)
		},
	})
}

// answerSnapshotRestoreFailure answers a snapshot's restore that stopped:
// refused here, the backup damaged, or what its place or this server said.
func answerSnapshotRestoreFailure(event *core.RequestEvent, err error, reason string) error {
	var refused restoreRefused
	code, message := snapshotRestoreFailureCode(err), "Couldn't put the backup together"
	switch {
	case errors.As(err, &refused):
		// The refusal says why itself.
		message, reason = "That backup can't be restored here: "+refused.message, ""
	case code == errorCodeScheduledBackupSnapshotUnavailable:
		message = restoreDamagedMessage
	}
	return answerRestoreFailure(event, code, message, reason)
}

// snapshotRestoreFailureCode is why a snapshot couldn't be put together, as
// its request would have answered.
func snapshotRestoreFailureCode(err error) string {
	var refused restoreRefused
	if errors.As(err, &refused) {
		return refused.codeOr(errorCodeScheduledBackupSnapshotUnavailable)
	}
	if code := restorePlaceFailureCode(err); code != "" {
		return code
	}
	if errors.Is(err, errRestoreAssemble) && damagedBackup(err) {
		return errorCodeScheduledBackupSnapshotUnavailable
	}
	return errorCodeScheduledBackupRestoreFailed
}

// errRestoreAssemble is a backup that couldn't be put together: it doesn't
// hold what its list says, unless its place or this server stopped it
// (backup_place_read.go).
var errRestoreAssemble = errors.New("the backup doesn't hold what its list says")

// stageRestore puts a snapshot together in the restore's work folder and
// leaves the note the next start follows: the data held now goes aside, kept
// to undo the restore, and the snapshot's comes in. prepare, if given, works
// on the put-together data before the note is left.
func stageRestore(work string, source scheduledBackupSnapshotSource, name string, now time.Time, prepare ...func(staged string) error) error {
	if err := requireRestoreSwitch(restoreWorkDataDir(work)); err != nil {
		return err
	}
	staged := filepath.Join(work, restoreStagedName)
	if err := newRestoreFolder(staged); err != nil {
		return err
	}
	if _, err := source.assemble(staged); err != nil {
		_ = dropRestoreFolder(staged)
		return errors.Join(errRestoreAssemble, err)
	}
	source.progress.step(backupProgressStepFinishing, 0, 0)
	if err := stagedRestoreRefusal(staged); err != nil {
		_ = dropRestoreFolder(staged)
		return err
	}
	// It comes in knowing it is the backup it was restored from
	// (restored_last_backup.go).
	if err := noteRestoredBackup(filepath.Join(staged, dataDatabaseFile), source, name); err != nil {
		_ = dropRestoreFolder(staged)
		return err
	}
	for _, step := range prepare {
		if err := step(staged); err != nil {
			_ = dropRestoreFolder(staged)
			return err
		}
	}
	if err := leaveRestoreNote(staged, work, pendingRestore{
		Kind: restoreKindRestore, Phase: restorePhaseReady, Snapshot: name, SHA256: source.manifestSHA256,
		Source: restoreStagedName, Keep: restoreBeforePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(),
		RequestedBy: source.requestedBy, FirstSetup: source.firstSetup, Made: source.manifest.CreatedAt, filesSettled: true,
	}); err != nil {
		_ = dropRestoreFolder(staged)
		return err
	}
	return nil
}

// requestScheduledBackupRestoreUndo asks the next start to put back the
// data from before the last restore, while it is kept.
func requestScheduledBackupRestoreUndo(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	schedule, err := loadScheduledBackup(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	pending, state, err := readRestoreStatus(event.App.DataDir())
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	}
	if pending != nil {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupRestorePending, "A restore waits for the server to start again.")
	}
	if state == nil || state.Before == "" {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupUndoUnavailable, "The data from before the restore is no longer kept.")
	}
	// A key's call asks its person once the data to put back is kept
	// (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	now := time.Now()
	if err := writeRestoreFile(restoreWorkDir(event.App.DataDir()), restorePendingName, pendingRestore{
		Kind: restoreKindUndo, Phase: restorePhaseReady, Snapshot: state.Snapshot,
		Source: state.Before, Keep: restoreUndonePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(), KeepsUndone: state.keptLong(),
		RequestedBy: requestingAdministrator(event),
	}); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't ask for the undo.", err)
	}
	return answerRestoreRequest(event, schedule)
}

// cancelScheduledBackupRestore takes back a restore, or its undoing, the
// server has not started again for yet.
func cancelScheduledBackupRestore(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	schedule, err := loadScheduledBackup(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	work := restoreWorkDir(event.App.DataDir())
	pending, _, err := readRestoreStatus(event.App.DataDir())
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	}
	// A key's call asks its person once the restore state reads
	// (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	if pending != nil {
		if err := os.Remove(filepath.Join(work, restorePendingName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't undo the restore.", err)
		}
		if pending.Kind == restoreKindRestore || pending.Kind == restoreKindReset || pending.Kind == restoreKindService {
			_ = dropRestoreFolder(filepath.Join(work, restoreStagedName))
			dropServiceRestore(event.App.DataDir(), *pending)
		}
	}
	// A service's restore and a reset asked for kept no line yet
	// (requestServiceRestore, requestServerReset).
	if pending == nil || pending.Kind == restoreKindService || pending.Kind == restoreKindReset {
		administratorRequestChangedNothing(event)
	}
	return event.JSON(http.StatusOK, administratorScheduledBackupResult{Schedule: projectScheduledBackupWithRestore(event.App, schedule)})
}

// answerRestoreRequest answers with the schedule as it now stands and, where
// the server starts itself again, does so once the answer has gone; where it
// doesn't, the answer says the step that finishes it
// (scheduled_backup_restore_next.go).
func answerRestoreRequest(event *core.RequestEvent, schedule storedScheduledBackup) error {
	projected := projectScheduledBackupWithRestore(event.App, schedule)
	if err := event.JSON(http.StatusAccepted, administratorScheduledBackupResult{Schedule: projected,
		RestoreNext: scheduledBackupRestoreNext(event, projected.RestoreRestart)}); err != nil {
		return err
	}
	if projected.RestoreRestart == restoreRestartAutomatic {
		app := event.App
		time.AfterFunc(restoreRestartDelay, func() {
			if err := restartForRestore(app); err != nil {
				logDurableJobDiagnostic(app, errorCodeScheduledBackupRestoreFailed, newDiagnosticReference(), "",
					"scheduled-backup", "restore-restart", err)
			}
		})
	}
	return nil
}

// projectScheduledBackupWithRestore is the schedule with what the screen
// shows of restores: one waiting for the next start, and the last one with
// how long it can be undone.
func projectScheduledBackupWithRestore(app core.App, stored storedScheduledBackup) administratorScheduledBackup {
	projected := projectScheduledBackup(stored)
	projected.Protection.CodeMadeAt = backupCodeMadeAt(app, stored)
	// A folder's count is this server's alone: another server's backups
	// there aren't among the ones it keeps, and the screen says they are
	// there, left as they are (scheduled_backup_writer.go).
	if own, others, read := folderSnapshotsOf(app, stored.Folder); projected.Target == scheduledBackupTargetFolder && read {
		projected.Snapshots, projected.SnapshotsMissing = own, scheduledBackupsMissing(stored, own)
		projected.OtherServerSnapshots = others
	}
	// What runs now, as far as it has got (backup_progress.go), and a
	// restore that stopped after its request was answered.
	projected.Progress = runningBackupProgress(app, backupProgressStoreKey).snapshot()
	projected.LastRestore = lastRestoreOf(app)
	projected.TurnOnSuggested = scheduledBackupTurnOnSuggested(app, stored, time.Now())
	projected.Replication = projectReplication(app, stored)
	projected.Standby = projectStandby(app, stored)
	// A file of the data the check found damaged, and the way back (data_damage.go).
	projected.DamagedFiles = projectDamagedFiles(app)
	pending, state, err := readRestoreStatus(app.DataDir())
	if err != nil {
		return projected
	}
	projected.RestoreRestart = restoreRestartMode(app)
	// A restore's window says the data it puts aside stays under them.
	projected.LegalHold = errors.As(assertNoLegalHoldInFolder(context.Background(), app.DataDir()), new(serverHeldError))
	// Each service's file, as it opened and was last put back alone (backup_restore_service_screen.go).
	projected.Services = projectDataServices(app)
	if pending != nil {
		projected.RestorePending, projected.RestorePendingSnapshot = pending.Kind, pending.Snapshot
		projected.RestorePendingService = pending.Service
	} else if failure := readRestoreFailure(app.DataDir()); failure != nil {
		// One that couldn't finish at the last start (restore_pending_broken.go).
		projected.RestoreFailed, projected.RestoreFailedSnapshot = failure.Kind, failure.Snapshot
		projected.RestoreFailedAt = time.UnixMilli(failure.FailedAt).UTC().Format(time.RFC3339)
		projected.RestoreFailedCause = failure.Cause
	}
	if state != nil {
		restoredAt := time.UnixMilli(state.RestoredAt).UTC()
		projected.RestoredAt, projected.RestoredSnapshot, projected.RestoredWithout = restoredAt.Format(time.RFC3339), state.Snapshot, state.Without
		if state.Before != "" {
			aside := asideOf(restoreWorkDir(app.DataDir()), *state)
			until, backup := asideUntil(aside, stored)
			projected.RestoreUndoUntil, projected.RestoreUndoUntilBackup, projected.RestoreUndoHeld = until.UTC().Format(time.RFC3339), backup, aside.Held
			projected.RestoredOver = readRestoredOver(app, *state)
		}
	}
	projected.RestoreKept, projected.RestoreUndoKeeps = projectRestoreAsides(app, stored), state != nil && state.Before != "" && state.keptLong()
	return projected
}

// releaseRestoreKeepAfterBackup lets go of the data from before a restore
// once a scheduled backup has succeeded after it.
func releaseRestoreKeepAfterBackup(app core.App) error {
	_, state, err := readRestoreStatus(app.DataDir())
	work := restoreWorkDir(app.DataDir())
	if err != nil || state == nil || state.Before == "" || state.keptLong() || asideOf(work, *state).Held {
		return err
	}
	return releaseRestoreKeep(work, *state)
}
