package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Restoring from the continuous replica: another server
// given the same backup place puts the replica's database and files
// together — a few seconds behind the server that wrote it — and takes the
// replica over, so that server, back again, takes no more changes. One that
// still sends to the replica isn't taken over unless asked to
// (replica_restore_watch.go): it would save no more changes. From the
// screen it goes the way a snapshot restore does: put together beside the
// data, switched in at the next start, the data from before kept to undo
// it. From the command line, into a fresh data folder:
//
//	leafen restore --replica --input "/path/to/Leafen backups"
//
// There a replica whose server still sends to it comes back as a copy kept
// apart, as --test always does, and --take-over takes it over all the same.
//
// A replica that lacks some of its files, or whose databases don't go to
// their last changes, is put back only by whoever, told so, chooses to go
// without them (replica_restore_lacks.go; --without-missing).

// replicaSource is a place's replica opened to read.
type replicaSource struct {
	store    scheduledBackupStore
	key      *scheduledBackupKey
	keyID    string
	sealed   bool
	readable bool
	owner    *replicaOwner
	// requestedBy is the administrator who asked to restore from it.
	requestedBy string
	// without has it put together without what it lacks, which is in lacks
	// once it is, or once that stopped it (replica_restore_lacks.go).
	without bool
	lacks   *replicaLacks
}

// openReplicaSource opens the schedule's place to read its replica, through
// what over makes of its store (nil for the store itself).
func openReplicaSource(ctx context.Context, app core.App, stored storedScheduledBackup,
	over func(scheduledBackupStore) scheduledBackupStore) (*replicaSource, error) {
	store, err := openScheduledBackupStore(ctx, app, stored)
	if err != nil {
		return nil, err
	}
	if over != nil {
		store = over(store)
	}
	secret, err := scheduledBackupSecretOf(app, stored)
	if err != nil {
		closeScheduledBackupStore(store)
		return nil, err
	}
	source, err := readReplicaSource(store, secret)
	if err != nil {
		closeScheduledBackupStore(store)
		return nil, err
	}
	return source, nil
}

// readReplicaSource reads a replica's owner and how it is sealed: a sealed
// one is readable with a secret that opens the key it was sealed under.
func readReplicaSource(store scheduledBackupStore, secret scheduledBackupSecret) (*replicaSource, error) {
	source := &replicaSource{store: store, readable: true}
	owner, err := readReplicaOwner(store)
	if err != nil {
		return nil, err
	}
	source.owner = owner
	if owner != nil && owner.KeyID != "" {
		source.sealed = true
		source.keyID = owner.KeyID
		keys, err := scheduledBackupKeysIn(store, scheduledBackupRootName, secret)
		if errors.Is(err, errBackupPlaceRead) {
			return nil, err
		}
		for _, key := range keys {
			if err == nil && key.id == owner.KeyID {
				source.key = key
			}
		}
		if source.key == nil {
			source.readable = false
			return source, nil
		}
	}
	return source, nil
}

func (source *replicaSource) close() { closeScheduledBackupStore(source.store) }

func (source *replicaSource) client() *replicaStoreClient {
	return &replicaStoreClient{store: source.store, root: scheduledBackupStoreJoin(replicaRoot(), replicaDatabaseName), key: source.key}
}

// describe is what the screen shows of the replica.
func (source *replicaSource) describe(ctx context.Context, app core.App) administratorReplica {
	described := administratorReplica{Owner: replicaOwnerNone, Sealed: source.sealed, Readable: source.readable}
	if source.owner == nil {
		return described
	}
	described.Present = true
	described.Owner = replicaOwnerOther
	if holder, err := loadReplicaHolder(app.DataDir()); err == nil && holder.Holder == source.owner.Holder {
		described.Owner = replicaOwnerThis
	}
	described.OwnerOrigin = source.owner.Origin
	if !source.readable {
		return described
	}
	if latest, txid, err := replicaLatestChange(ctx, source.client()); err == nil && txid > 0 {
		described.LastChangeAt = latest.UTC().Format(time.RFC3339)
	} else if err == nil {
		described.Present = false
	}
	return described
}

// assemble writes the replica's data folder into target: the database and
// each service's file as of its last change, then every file of its list,
// each checked. A replica that lacks some of it is errReplicaLacks, unless it
// is put together without. What Litestream notes as it reads goes to app's
// log (readingReplica).
func (source *replicaSource) assemble(ctx context.Context, app core.App, target string) (int, int64, error) {
	if !source.readable {
		return 0, 0, errScheduledBackupPassword
	}
	contents, err := readReplicaContents(source.store)
	if err != nil {
		return 0, 0, err
	}
	source.lacks = &replicaLacks{unsaid: contents == nil}
	database := filepath.Join(target, dataDatabaseFile)
	// Restored as a whole by litestream: its step shows, its bytes don't.
	progress := backupProgressFrom(ctx)
	progress.step(backupProgressStepDatabase, 0, 1)
	reach, err := restoreReplicaDatabase(ctx, app, source.client(), dataDatabaseFile, database)
	if err != nil {
		return 0, 0, err
	}
	if err := source.lacks.asOfRestored(ctx, source.client(), dataDatabaseFile, contents, reach); err != nil {
		return 0, 0, err
	}
	progress.done(0, 1)
	// Each service's file as of its last change (replica_services.go).
	services, serviceBytes, err := assembleReplicaServices(ctx, app, source.store, source.key, target, contents, source.lacks)
	if err != nil {
		return 0, 0, err
	}
	if err := source.lacks.noteUnsent(source.store); err != nil {
		return 0, 0, err
	}
	if !source.lacks.restorable() {
		return 0, 0, errReplicaLacks{source.lacks}
	}
	restoring := &replicaFilesRestoring{store: source.store, root: scheduledBackupRootName, key: source.key, spool: app.DataDir(), target: target,
		progress: progress, without: source.without, lacks: source.lacks}
	files, bytes, err := restoring.run(ctx)
	if source.lacks.name(ctx, app, target); err != nil {
		return 0, 0, err
	}
	if err := source.lacks.leave(target); err != nil {
		return 0, 0, err
	}
	files, bytes = files+services, bytes+serviceBytes
	if info, err := os.Stat(database); err == nil {
		bytes += info.Size()
	}
	return files, bytes, nil
}

// takeOver names this server the replica's owner, so the one that wrote it
// takes no more changes once it reads the name; this server goes on as it,
// its backups in the place this server's own (replica_takeover_lineage.go).
// The place is asked first: what is written to a folder that answers nothing
// is waited for without end.
func (source *replicaSource) takeOver(dataDir string, place string) error {
	if _, err := readReplicaOwner(source.store); err != nil {
		return err
	}
	return succeedReplicaOwner(source.store, dataDir, source.owner, replicaOwner{Origin: configuredPublicOrigin(),
		KeyID: source.keyID, Since: time.Now().UnixMilli()}, func(holder *replicaHolder) {
		holder.Claimed, holder.Aside = place, source.lacks.aside(time.Now())
	})
}

// requestReplicaRestore puts the place's replica together beside the data,
// takes the replica over and leaves the note the next start follows, then
// starts the server again where it can.
func requestReplicaRestore(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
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
	// One backup or restore at a time; the restore holds it until it ends,
	// past the answer if need be.
	if event.App.Store().Has(core.StoreKeyActiveBackup) {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupBusy, "A backup or restore is running.")
	}
	event.App.Store().Set(core.StoreKeyActiveBackup, "leafen-replica-restore")
	handed := false
	defer func() {
		if !handed {
			event.App.Store().Remove(core.StoreKeyActiveBackup)
		}
	}()
	// Read apart from the request, which may be answered first.
	source, err := openReplicaSource(context.WithoutCancel(event.Request.Context()), event.App, schedule,
		func(store scheduledBackupStore) scheduledBackupStore {
			return restoreBackupStore(event.App, schedule, store)
		})
	if err != nil {
		return apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeScheduledBackupFolderUnavailable, "Couldn't read the backup place.", err)
	}
	source.requestedBy = requestingAdministrator(event)
	defer func() {
		if !handed {
			source.close()
		}
	}()
	if source.owner == nil {
		return apiError(event, http.StatusNotFound, errorCodeReplicaUnavailable, "There's no replica in this place.")
	}
	if !source.readable {
		// Sealed under a key this server doesn't hold: its recovery code or
		// password opens the backups here first (openBackupsWith).
		return apiError(event, http.StatusUnprocessableEntity, errorCodeReplicaUnavailable,
			"This server can't open the replica yet: open the backups with their recovery code or password first.")
	}
	input := administratorReplicaRestoreInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "The restore request is not valid.")
	}
	source.without = input.WithoutMissing
	// A key's call asks its person once the replica is there and opens
	// (user_key_acting_ask.go); whether it can be put together shows only as
	// it is.
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	holder, err := loadReplicaHolder(event.App.DataDir())
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	}
	// Watched while the replica is put together: its writer still sending
	// to it isn't taken over unless the request says to.
	var watch *replicaPrimaryWatch
	if !input.TakeOver {
		watch = watchReplicaPrimary(context.WithoutCancel(event.Request.Context()), source, holder.Holder)
	}
	// Put together apart from the request, showing how far it has got
	// (backup_restore_background.go).
	handed = true
	return runRestoreAnswering(event, stagedRestore{
		operation: "replica",
		stage: func(ctx context.Context, progress *backupProgress) error {
			return stageReplicaRestore(withBackupProgress(ctx, progress), event.App, source, watch, schedule, work)
		},
		release: source.close,
		codeOf:  replicaRestoreFailureCode,
		secrets: scheduledBackupSecrets(event.App, schedule),
		answer: func(err error, reason string) error {
			if err == nil {
				return answerRestoreRequest(event, schedule)
			}
			message := "Couldn't put the replica together"
			var refusal replicaRestoreRefusal
			if errors.As(err, &refusal) {
				message = strings.TrimSuffix(refusal.message, ".")
				if refusal.saidWhole() {
					// The refusal says why itself.
					reason = ""
				}
			}
			return answerRestoreFailure(event, replicaRestoreFailureCode(err), message, reason)
		},
	})
}

// replicaRestoreFailureCode is why a replica couldn't be restored: what its
// place or this server's disk said, else its refusal's code.
func replicaRestoreFailureCode(err error) string {
	if code := restorePlaceFailureCode(err); code != "" {
		return code
	}
	var refusal replicaRestoreRefusal
	if errors.As(err, &refusal) {
		return refusal.code
	}
	return errorCodeScheduledBackupRestoreFailed
}

// replicaRestoreRefusal is why a replica couldn't be restored, as its request
// answers it.
type replicaRestoreRefusal struct {
	status  int
	code    string
	message string
	cause   error
}

func (refusal replicaRestoreRefusal) Error() string { return refusal.message }

func (refusal replicaRestoreRefusal) Unwrap() error { return refusal.cause }

// saidWhole is a refusal without a cause, or for what the replica lacks: its
// message is all of why.
func (refusal replicaRestoreRefusal) saidWhole() bool {
	return refusal.cause == nil || errors.As(refusal.cause, &errReplicaLacks{})
}

// stageReplicaRestore puts the replica together beside the data, takes it
// over and leaves the note the next start follows; with a watch, not from a
// server that still sends to it.
func stageReplicaRestore(ctx context.Context, app core.App, source *replicaSource, watch *replicaPrimaryWatch, schedule storedScheduledBackup, work string) error {
	if err := requireRestoreSwitch(app.DataDir()); err != nil {
		return replicaRestoreRefusal{http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err}
	}
	staged := filepath.Join(work, restoreStagedName)
	if err := newRestoreFolder(staged); err != nil {
		return replicaRestoreRefusal{http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err}
	}
	if _, _, err := source.assemble(ctx, app, staged); err != nil {
		_ = dropRestoreFolder(staged)
		var lacking errReplicaLacks
		if errors.As(err, &lacking) {
			return replicaRestoreRefusal{http.StatusUnprocessableEntity, errorCodeReplicaIncomplete, lacking.message(), err}
		}
		if !damagedBackup(err) {
			// What its place or this server said is told from the cause.
			return replicaRestoreRefusal{http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err}
		}
		return replicaRestoreRefusal{http.StatusUnprocessableEntity, errorCodeReplicaUnavailable, restoreDamagedReplicaMessage + ".", err}
	}
	backupProgressFrom(ctx).step(backupProgressStepFinishing, 0, 0)
	var refused restoreRefused
	if err := stagedRestoreRefusal(staged); errors.As(err, &refused) {
		_ = dropRestoreFolder(staged)
		return replicaRestoreRefusal{http.StatusUnprocessableEntity, refused.codeOr(errorCodeReplicaUnavailable),
			"The replica can't be restored here: " + refused.message + ".", nil}
	}
	if schedule.Target == scheduledBackupTargetFolder {
		if err := keepBackupFolderAfterRestore(filepath.Join(staged, dataDatabaseFile), schedule.Folder); err != nil {
			_ = dropRestoreFolder(staged)
			return replicaRestoreRefusal{http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err}
		}
	}
	if err := watch.refuseIfSending(ctx); errors.Is(err, errReplicaPrimarySending) {
		_ = dropRestoreFolder(staged)
		return replicaRestoreRefusal{http.StatusConflict, errorCodeReplicaPrimarySending, replicaPrimarySendingMessage, nil}
	} else if err != nil {
		_ = dropRestoreFolder(staged)
		return replicaRestoreRefusal{http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err}
	}
	// Taken over before the note: a start that finds the note runs on the
	// replica this server now holds.
	if err := source.takeOver(app.DataDir(), replicaPlace(schedule)); err != nil {
		_ = dropRestoreFolder(staged)
		return replicaRestoreRefusal{http.StatusServiceUnavailable, errorCodeScheduledBackupFolderUnavailable, "Couldn't take the replica over.", nil}
	}
	now := time.Now()
	if err := leaveRestoreNote(staged, work, pendingRestore{
		Kind: restoreKindRestore, Phase: restorePhaseReady, Snapshot: replicaRestoreName(now),
		Source: restoreStagedName, Keep: restoreBeforePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(), TakesOver: true,
		RequestedBy: source.requestedBy, Without: source.lacks.project(), filesSettled: true,
	}); err != nil {
		_ = dropRestoreFolder(staged)
		return replicaRestoreRefusal{http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err}
	}
	return nil
}

// replicaRestoreName names a restore from the replica where a snapshot's
// name goes.
func replicaRestoreName(now time.Time) string {
	return "replica-" + now.UTC().Format("20060102T150405Z")
}
