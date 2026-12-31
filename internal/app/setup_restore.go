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

// Bringing a lost server back at a new one's first start (2026-11-06): the
// setup screen's small link under the name (2026-11-19) opens the restore,
// so a server whose machine is gone comes back without first making a
// workspace only to throw it away — by the person here, or left to an agent
// (setup_restore_agent.go). The person names the place the
// old server backed up to; the screen lists its continuous replica and its
// snapshots, and the one chosen is put together and switched in at the next
// start, as a restore asked for in the app is (backup_restore_in_app.go).
// It is open only while the server isn't set up, behind the setup code where
// one is asked — from outside the server's network (setup_code.go): who may
// set the server up may fill it from a backup.

type setupRestoreInput struct {
	SetupCode      string `json:"setupCode"`
	Target         string `json:"target"`
	Folder         string `json:"folder"`
	WebDAVURL      string `json:"webdavUrl"`
	WebDAVUsername string `json:"webdavUsername"`
	WebDAVPassword string `json:"webdavPassword"`
	S3Endpoint     string `json:"s3Endpoint"`
	S3Region       string `json:"s3Region"`
	S3Bucket       string `json:"s3Bucket"`
	S3Prefix       string `json:"s3Prefix"`
	S3AccessKey    string `json:"s3AccessKey"`
	S3SecretKey    string `json:"s3SecretKey"`
	S3PathStyle    bool   `json:"s3PathStyle"`
	// What opens sealed backups: their recovery code or password.
	Code     string `json:"code"`
	Password string `json:"password"`
	// What to restore: "replica", or a snapshot's name.
	Choice string `json:"choice"`
	// TakeOver takes the replica over even from a server still sending to
	// it (replica_restore_watch.go).
	TakeOver bool `json:"takeOver"`
	// WithoutMissing restores a replica without what it lacks
	// (replica_restore_lacks.go).
	WithoutMissing bool `json:"withoutMissing"`
	// agent says an agent with the screen's restore code asked for it.
	agent bool
}

// How a restore made before the server had anyone was asked for, as its line
// in the audit log says (server_audit_restore.go).
const (
	firstSetupByScreen = "screen"
	firstSetupByAgent  = "agent"
)

func (input setupRestoreInput) firstSetup() string {
	if input.agent {
		return firstSetupByAgent
	}
	return firstSetupByScreen
}

type setupRestorePlace struct {
	Replica   administratorReplica                   `json:"replica"`
	Snapshots []administratorScheduledBackupSnapshot `json:"snapshots"`
	// Files are the backup files there (setup_restore_file.go).
	Files []setupRestoreFile `json:"files,omitempty"`
}

type setupRestoreResult struct {
	Restart string `json:"restart"`
	// The pass this browser signs in with once the restored server starts
	// (setup_restore_sign_in.go).
	SignIn string `json:"signIn,omitempty"`
	// A restore still being put together answers with how far it has got
	// and the watch its screen follows it by (setup_restore_apart.go).
	Watch    string                       `json:"watch,omitempty"`
	Progress *administratorBackupProgress `json:"progress,omitempty"`
	// A replica that isn't whole was not restored: what it lacks, for the
	// screen to ask whether to go without.
	Failure *setupRestoreFailure `json:"failure,omitempty"`
}

const setupRestoreChoiceReplica = "replica"

func registerSetupRestoreRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/setup/restore/place", readSetupRestorePlace)
	event.Router.POST(apiRoot+"/setup/restore", requestSetupRestore)
	event.Router.POST(apiRoot+"/setup/restore/sign-in", signInAfterSetupRestore)
	event.Router.POST(apiRoot+"/setup/restore/progress", readSetupRestoreProgress)
	registerSetupRestoreUploadRoutes(event)
	registerSetupRestoreAgentRoutes(event)
}

// place is the backup place the input names, with its secrets as given: a
// folder (the one holding "Leafen backups", or that folder itself), a
// WebDAV folder, or S3-compatible storage.
func (input setupRestoreInput) place(app core.App) (storedScheduledBackup, bool) {
	place := storedScheduledBackup{Target: strings.TrimSpace(input.Target)}
	if place.Target == "" {
		place.Target = scheduledBackupTargetFolder
	}
	switch place.Target {
	case scheduledBackupTargetFolder:
		folder := filepath.Clean(strings.TrimSpace(input.Folder))
		if input.Folder == "" || !filepath.IsAbs(folder) || len(folder) > maxScheduledBackupFolderLength ||
			pathWithin(app.DataDir(), folder) {
			return place, false
		}
		if filepath.Base(folder) == scheduledBackupRootName {
			folder = filepath.Dir(folder)
		}
		place.Folder = folder
	case scheduledBackupTargetWebDAV:
		place.WebDAVURL, place.WebDAVUsername = strings.TrimSpace(input.WebDAVURL), strings.TrimSpace(input.WebDAVUsername)
		place.WebDAVPassword = input.WebDAVPassword
		if place.WebDAVURL == "" || len(place.WebDAVURL) > maxScheduledBackupWebDAVURLLength ||
			len(place.WebDAVUsername) > maxScheduledBackupWebDAVUsernameLength || len(place.WebDAVPassword) > maxScheduledBackupPasswordLength {
			return place, false
		}
	case scheduledBackupTargetS3:
		place.S3Endpoint, place.S3Region = strings.TrimSpace(input.S3Endpoint), strings.TrimSpace(input.S3Region)
		place.S3Bucket, place.S3AccessKey = strings.TrimSpace(input.S3Bucket), strings.TrimSpace(input.S3AccessKey)
		place.S3Prefix = strings.Trim(strings.TrimSpace(input.S3Prefix), "/")
		place.S3Secret, place.S3PathStyle = input.S3SecretKey, input.S3PathStyle
		if place.S3Region == "" {
			place.S3Region = "us-east-1"
		}
		if place.S3Endpoint == "" || place.S3Bucket == "" || len(place.S3Endpoint) > maxScheduledBackupWebDAVURLLength ||
			len(place.S3Region) > maxScheduledBackupS3FieldLength || len(place.S3Bucket) > maxScheduledBackupS3FieldLength ||
			len(place.S3Prefix) > maxScheduledBackupS3FieldLength || len(place.S3AccessKey) > maxScheduledBackupS3FieldLength ||
			len(place.S3Secret) > maxScheduledBackupPasswordLength {
			return place, false
		}
	default:
		return place, false
	}
	return place, len(input.Code) <= maxScheduledBackupPasswordLength && len(input.Password) <= maxScheduledBackupPasswordLength
}

// The place's secrets come as typed, not sealed in a database.
func setupRestoreSecretAsGiven(value string) (string, error) { return value, nil }

// unsaid is why a place couldn't be read, for its answer to say, with none of
// the secrets given in it.
func (input setupRestoreInput) unsaid(err error) error {
	return setupRestoreReason{err, backupFailureReason(err, input.WebDAVPassword, input.S3SecretKey, input.S3AccessKey)}
}

type setupRestoreReason struct {
	error
	reason string
}

func (said setupRestoreReason) Unwrap() error { return said.error }

func (input setupRestoreInput) secret() scheduledBackupSecret {
	return scheduledBackupSecret{Code: strings.TrimSpace(input.Code), Password: input.Password}
}

var (
	// errSetupRestoreNothing is a folder that holds no Leafen backups.
	errSetupRestoreNothing = errors.New("the folder holds no Leafen backups")
	// errSetupRestoreAnswered is a request already answered with why it can't go on.
	errSetupRestoreAnswered = errors.New("the request was answered")
)

// setupRestoreRefusal is why a first-setup restore can't go on, as the
// screen's routes and an agent's restore tools (setup_restore_agent.go)
// both answer it.
type setupRestoreRefusal struct {
	status  int
	code    string
	message string
	cause   error
}

func (refusal *setupRestoreRefusal) Error() string { return refusal.message }

func refuseSetupRestore(status int, code, message string, cause error) *setupRestoreRefusal {
	return &setupRestoreRefusal{status: status, code: code, message: message, cause: cause}
}

// answerSetupRestoreError answers a request with why the restore can't go on.
func answerSetupRestoreError(event *core.RequestEvent, err error) error {
	var refusal *setupRestoreRefusal
	if errors.As(err, &refusal) {
		// Its reason apart from its words too, as a restore followed by its
		// watch has it (setupRestoreFailureOf).
		reason, cleaned := backupFailureReason(refusal.cause), setupRestoreReason{}
		if errors.As(refusal.cause, &cleaned) {
			reason = cleaned.reason
		}
		apiErrorBecause(event, reason, backupFailureCause(refusal.cause))
		return apiErrorFrom(event, refusal.status, refusal.code, refusal.message, refusal.cause)
	}
	return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't restore the backup.", err)
}

// setupRestoreInputOf binds the input and lets the first setup through.
func setupRestoreInputOf(event *core.RequestEvent) (setupRestoreInput, error) {
	input := setupRestoreInput{}
	if err := event.BindBody(&input); err != nil {
		_ = apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "Name the place the backups are in.")
		return input, errSetupRestoreAnswered
	}
	if !admitFirstSetup(event, input.SetupCode) {
		return input, errSetupRestoreAnswered
	}
	return input, nil
}

// openSetupRestorePlace opens the place the input names
// (openSetupRestoreStore).
func openSetupRestorePlace(event *core.RequestEvent, input setupRestoreInput) (storedScheduledBackup, scheduledBackupStore, error) {
	// Read apart from the request: a restore may go on past its answer.
	place, store, err := openSetupRestoreAnswering(context.WithoutCancel(event.Request.Context()), event.App, input)
	if err != nil && !errors.Is(err, errSetupRestoreNothing) {
		_ = answerSetupRestoreError(event, err)
		return place, nil, errSetupRestoreAnswered
	}
	return place, store, err
}

// openSetupRestoreStore opens the place the input names. A folder that is
// there but holds no backups is not opened (opening one would make its
// backup folder), and says so with errSetupRestoreNothing.
func openSetupRestoreStore(ctx context.Context, app core.App, input setupRestoreInput) (storedScheduledBackup, scheduledBackupStore, error) {
	place, ok := input.place(app)
	if !ok {
		return place, nil, refuseSetupRestore(http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "Name the place the backups are in.", nil)
	}
	if place.Target == scheduledBackupTargetFolder {
		if info, err := os.Stat(place.Folder); err != nil || !info.IsDir() {
			return place, nil, refuseSetupRestore(http.StatusNotFound, errorCodeScheduledBackupFolderUnavailable, "That folder can't be read.", nil)
		}
		if info, err := os.Stat(filepath.Join(place.Folder, scheduledBackupRootName)); err != nil || !info.IsDir() {
			return place, nil, errSetupRestoreNothing
		}
	}
	if place.Target == scheduledBackupTargetS3 {
		place.S3PathStyle = s3AsksByPath(ctx, place.S3Endpoint, place.S3Bucket, place.S3PathStyle)
	}
	store, err := openScheduledBackupStoreWith(ctx, place, setupRestoreSecretAsGiven, scheduledBackupSpool(app))
	if err != nil {
		return place, nil, refuseSetupRestore(http.StatusServiceUnavailable, snapshotListErrorCode(err), "Couldn't read the backup place.", input.unsaid(err))
	}
	return place, store, nil
}

// openSetupRestoreAnswering is openSetupRestoreStore for a restore, which its
// folder answering nothing ends (scheduled_backup_folder_answers.go).
func openSetupRestoreAnswering(ctx context.Context, app core.App, input setupRestoreInput) (storedScheduledBackup, scheduledBackupStore, error) {
	place, ok := input.place(app)
	if !ok || !place.inFolder() {
		return openSetupRestoreStore(ctx, app, input)
	}
	store, err := askBackupFolder(newAnsweringBackupFolder(app, nil), func() (scheduledBackupStore, error) {
		_, store, err := openSetupRestoreStore(ctx, app, input)
		return store, err
	})
	if placeSilent(err) {
		err = refuseSetupRestore(http.StatusServiceUnavailable, snapshotListErrorCode(err), "Couldn't read the backups.", err)
	}
	if err != nil {
		return place, nil, err
	}
	return place, restoreBackupStore(app, place, store), nil
}

// findSetupRestorePlace looks in the place the input names: nothing where
// it holds no backups.
func findSetupRestorePlace(ctx context.Context, app core.App, input setupRestoreInput) (setupRestorePlace, error) {
	place, _ := input.place(app)
	result, err := readBackupPlaceAnswering(app, place, func(heard *replicaPlaceHeard) (setupRestorePlace, error) {
		files := []setupRestoreFile{}
		if place.inFolder() {
			files = setupRestoreFilesIn(place.Folder)
		}
		_, store, err := openSetupRestoreStore(ctx, app, input)
		if errors.Is(err, errSetupRestoreNothing) || err != nil && len(files) > 0 {
			return setupRestorePlace{Replica: administratorReplica{Owner: replicaOwnerNone}, Snapshots: []administratorScheduledBackupSnapshot{}, Files: files}, nil
		} else if err != nil {
			return setupRestorePlace{}, err
		}
		defer closeScheduledBackupStore(store)
		found, err := listSetupRestorePlace(ctx, app, input, heard.over(store))
		found.Files = files
		return found, err
	})
	if placeSilent(err) {
		err = refuseSetupRestore(http.StatusServiceUnavailable, snapshotListErrorCode(err), "Couldn't read the backups.", err)
	}
	return result, err
}

// listSetupRestorePlace is what the place holds to restore: its continuous
// replica, if it has one, and its snapshots, newest first.
func listSetupRestorePlace(ctx context.Context, app core.App, input setupRestoreInput, store scheduledBackupStore) (setupRestorePlace, error) {
	result := setupRestorePlace{Replica: administratorReplica{Owner: replicaOwnerNone}, Snapshots: []administratorScheduledBackupSnapshot{}}
	secret := input.secret().forOneLook()
	snapshots, err := listBackupSnapshotsIn(store, secret)
	if err != nil {
		return result, refuseSetupRestore(http.StatusServiceUnavailable, snapshotListErrorCode(err), "Couldn't read the backups.", input.unsaid(err))
	}
	result.Snapshots = snapshots
	if source, err := readReplicaSource(store, secret); err == nil {
		result.Replica = source.describe(ctx, app)
	} else if errors.Is(err, errBackupPlaceCut) {
		return result, refuseSetupRestore(http.StatusServiceUnavailable, snapshotListErrorCode(err), "Couldn't read the backups.", nil)
	}
	return result, nil
}

func readSetupRestorePlace(event *core.RequestEvent) error {
	input, err := setupRestoreInputOf(event)
	if err != nil {
		return nil
	}
	result, err := findSetupRestorePlace(event.Request.Context(), event.App, input)
	if err != nil {
		return answerSetupRestoreError(event, err)
	}
	return event.JSON(http.StatusOK, result)
}

// requestSetupRestore restores what the screen chose and starts the server
// again on it, apart from the request (setup_restore_apart.go).
func requestSetupRestore(event *core.RequestEvent) error {
	input, err := setupRestoreInputOf(event)
	if err != nil {
		return nil
	}
	if strings.HasPrefix(strings.TrimSpace(input.Choice), setupRestoreChoiceFile) {
		return requestSetupRestoreApart(event, input, storedScheduledBackup{}, nil)
	}
	place, store, err := openSetupRestorePlace(event, input)
	if errors.Is(err, errSetupRestoreNothing) {
		return apiError(event, http.StatusNotFound, errorCodeScheduledBackupSnapshotUnavailable, "There are no Leafen backups in that folder.")
	}
	if err != nil {
		return nil
	}
	return requestSetupRestoreApart(event, input, place, store)
}

// restartAfterSetupRestore starts the server again on what was restored,
// where it starts itself again.
func restartAfterSetupRestore(app core.App, restart string) {
	if restart != restoreRestartAutomatic {
		return
	}
	time.AfterFunc(restoreRestartDelay, func() {
		if err := restartForRestore(app); err != nil {
			logDurableJobDiagnostic(app, errorCodeScheduledBackupRestoreFailed, newDiagnosticReference(), "",
				"setup-restore", "restore-restart", err)
		}
	})
}

// stageSetupRestore puts the chosen snapshot, or the replica, together
// beside the data and leaves the note the next start follows. What the fresh
// server held stays aside, as a restore keeps the data from before.
func stageSetupRestore(ctx context.Context, app core.App, input setupRestoreInput, place storedScheduledBackup, store scheduledBackupStore) error {
	choice := strings.TrimSpace(input.Choice)
	file, ofFile := input.setupRestoreFilePath(app)
	if strings.HasPrefix(choice, setupRestoreChoiceFile) && !ofFile {
		return refuseSetupRestore(http.StatusNotFound, errorCodeScheduledBackupSnapshotUnavailable, "That backup file isn't there.", nil)
	}
	if !ofFile && choice != setupRestoreChoiceReplica && !restoreSnapshotNameValid(choice) {
		return refuseSetupRestore(http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "Choose a backup to restore.", nil)
	}
	work := restoreWorkDir(app.DataDir())
	if pending, _, err := readRestoreStatus(app.DataDir()); err != nil {
		return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	} else if pending != nil {
		return refuseSetupRestore(http.StatusConflict, errorCodeScheduledBackupRestorePending, "A restore waits for the server to start again.", nil)
	}
	if app.Store().Has(core.StoreKeyActiveBackup) {
		return refuseSetupRestore(http.StatusConflict, errorCodeScheduledBackupBusy, "A backup or restore is running.", nil)
	}
	app.Store().Set(core.StoreKeyActiveBackup, "leafen-setup-restore")
	defer app.Store().Remove(core.StoreKeyActiveBackup)
	// How far it has got shows on the screen and in the agent's status, as
	// a restore in the app does (backup_progress.go).
	progress := startBackupProgress(app, backupProgressStoreKey, backupProgressKindRestore, "")
	defer endBackupProgress(app, backupProgressStoreKey, progress)
	if ofFile {
		err := stageSetupFileRestore(withBackupProgress(ctx, progress), app, input, file, work)
		if err == nil && input.Target == setupRestoreTargetFile {
			_ = dropSetupRestoreUpload(app) // dropped error: a day on it goes with the work folder's rest
		}
		return err
	}
	if choice == setupRestoreChoiceReplica {
		return stageSetupReplicaRestore(withBackupProgress(ctx, progress), app, store, place, input, work)
	}
	source, err := openScheduledBackupSnapshotWith(store, scheduledBackupRootName,
		scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupSnapshotsName, choice), "", input.secret())
	if err != nil && restoreUnopened(err) != "" {
		return setupRestoreAssembleRefusal(app, "restore-open", err, errorCodeScheduledBackupSnapshotUnavailable, restoreDamagedMessage)
	} else if err != nil {
		return refuseSetupRestore(http.StatusNotFound, errorCodeScheduledBackupSnapshotUnavailable, "That backup can't be opened.", nil)
	}
	source.progress, source.firstSetup = progress, input.firstSetup()
	// The restored server keeps backing up where the person found its
	// backups: a folder may be mounted at another path on this machine.
	keepFolder := func(staged string) error {
		if place.Target != scheduledBackupTargetFolder {
			return nil
		}
		return keepBackupFolderAfterRestore(filepath.Join(staged, dataDatabaseFile), place.Folder)
	}
	var refused restoreRefused
	if err := stageRestore(work, source, choice, time.Now(), keepFolder); errors.As(err, &refused) {
		return refuseSetupRestore(http.StatusUnprocessableEntity, refused.codeOr(errorCodeScheduledBackupSnapshotUnavailable),
			"That backup can't be restored here: "+refused.message+".", nil)
	} else if errors.Is(err, errRestoreAssemble) {
		return setupRestoreAssembleRefusal(app, "restore-assemble", err, errorCodeScheduledBackupSnapshotUnavailable,
			restoreDamagedMessage)
	} else if err != nil {
		return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the backup together.", err)
	}
	return nil
}

// stageSetupReplicaRestore puts the place's replica together, takes it over
// — from a server still sending to it, only when asked to — and leaves the
// note, as a replica restore asked for in the app does (replica_restore.go).
func stageSetupReplicaRestore(ctx context.Context, app core.App, store scheduledBackupStore, place storedScheduledBackup,
	input setupRestoreInput, work string) error {
	if err := requireRestoreSwitch(app.DataDir()); err != nil {
		return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err)
	}
	source, err := readReplicaSource(store, input.secret())
	if err != nil {
		return refuseSetupRestore(http.StatusServiceUnavailable, errorCodeScheduledBackupFolderUnavailable, "Couldn't read the backup place.", nil)
	}
	if source.owner == nil {
		return refuseSetupRestore(http.StatusNotFound, errorCodeReplicaUnavailable, "There's no replica in this place.", nil)
	}
	if !source.readable {
		return refuseSetupRestore(http.StatusUnprocessableEntity, errorCodeReplicaUnavailable, "The backup password doesn't open this replica.", nil)
	}
	var watch *replicaPrimaryWatch
	source.without = input.WithoutMissing
	if !input.TakeOver {
		watch = watchReplicaPrimary(ctx, source, "")
	}
	staged := filepath.Join(work, restoreStagedName)
	if err := newRestoreFolder(staged); err != nil {
		return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err)
	}
	if _, _, err := source.assemble(ctx, app, staged); err != nil {
		_ = dropRestoreFolder(staged)
		var lacking errReplicaLacks
		if errors.As(err, &lacking) {
			return refuseSetupRestore(http.StatusUnprocessableEntity, errorCodeReplicaIncomplete, lacking.message(), err)
		}
		return setupRestoreAssembleRefusal(app, "replica-assemble", err, errorCodeReplicaUnavailable, restoreDamagedReplicaMessage)
	}
	backupProgressFrom(ctx).step(backupProgressStepFinishing, 0, 0)
	var refused restoreRefused
	if err := stagedRestoreRefusal(staged); errors.As(err, &refused) {
		_ = dropRestoreFolder(staged)
		return refuseSetupRestore(http.StatusUnprocessableEntity, refused.codeOr(errorCodeReplicaUnavailable),
			"The replica can't be restored here: "+refused.message+".", nil)
	}
	if place.Target == scheduledBackupTargetFolder {
		if err := keepBackupFolderAfterRestore(filepath.Join(staged, dataDatabaseFile), place.Folder); err != nil {
			_ = dropRestoreFolder(staged)
			return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err)
		}
	}
	if err := watch.refuseIfSending(ctx); err != nil {
		_ = dropRestoreFolder(staged)
		if errors.Is(err, errReplicaPrimarySending) {
			return refuseSetupRestore(http.StatusConflict, errorCodeReplicaPrimarySending, replicaPrimarySendingMessage, nil)
		}
		return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err)
	}
	if err := source.takeOver(app.DataDir(), replicaPlace(place)); err != nil {
		_ = dropRestoreFolder(staged)
		return refuseSetupRestore(http.StatusServiceUnavailable, errorCodeScheduledBackupFolderUnavailable, "Couldn't take the replica over.", nil)
	}
	now := time.Now()
	if err := leaveRestoreNote(staged, work, pendingRestore{
		Kind: restoreKindRestore, Phase: restorePhaseReady, Snapshot: replicaRestoreName(now),
		Source: restoreStagedName, Keep: restoreBeforePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(), TakesOver: true,
		FirstSetup: input.firstSetup(), Without: source.lacks.project(), filesSettled: true,
	}); err != nil {
		_ = dropRestoreFolder(staged)
		return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the replica together.", err)
	}
	return nil
}

// setupRestoreAssembleRefusal is a backup that couldn't be put together:
// what its place or this server said, where that is why, else that the backup
// is damaged (damaged, under backupCode) — with the reason after the message
// and in the log (backup_failure_reason.go).
func setupRestoreAssembleRefusal(app core.App, stage string, err error, backupCode, damaged string) error {
	code, status, message := backupCode, http.StatusUnprocessableEntity, damaged
	if placeCode := restorePlaceFailureCode(err); placeCode != "" {
		code, status, message = placeCode, http.StatusServiceUnavailable, "Couldn't read the backup from its place"
		if placeCode == errorCodeScheduledBackupNoSpace {
			status, message = http.StatusInsufficientStorage, "There's no room on this server to put the backup together"
		}
	} else if !damagedBackup(err) {
		code, status, message = errorCodeScheduledBackupRestoreFailed, http.StatusInternalServerError, "Couldn't put the backup together"
	}
	reason := backupFailureReason(err)
	logBackupFailure(app, code, "setup-restore", stage, err, reason)
	if reason != "" {
		message += ": " + reason
	}
	return refuseSetupRestore(status, code, message+".", err)
}
