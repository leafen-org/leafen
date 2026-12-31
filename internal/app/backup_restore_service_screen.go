package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// Putting one service's data back from a backup from the server's page, as
// restore-service does from the command line (backup_restore_service.go):
// an administrator picks, in Restore and move, a backup that holds the
// service's file; the server puts that file together beside the data, and the
// service's files in the large-file folder, when it keeps some, in a folder
// of their area, and leaves a restore's note of its own kind. The next start
// follows it before any service opens its file: what is there goes aside,
// the backup's comes in, both together or neither
// (backup_restore_service_switch.go), and the rest of the
// server's data stays as it is, the documents' data.db with every account
// and page among it. One restore waits at a time, the whole server's or a
// service's, so neither undoes the other; the server starts itself again
// for it as for any restore, or the app's own server waits for "지금 다시
// 시작". The page then says, for each service, whether its file opened at
// that start — and why not, when it didn't (datafiles.Failed) — and how its
// last restore went.

const (
	serviceRestorePath = "/admin/backups/schedule/restore/service"
	restoreKindService = "service"
	// serviceRestoreRecordName keeps, for each service, how its last
	// restore alone went.
	serviceRestoreRecordName = "service-restore.json"
	// serviceRestoreStagedFiles, in the put-together folder, held the
	// service's files before they were put together in their area: a restore
	// the version before asked for, which this one's start follows.
	serviceRestoreStagedFiles = "stored-files"
)

// requestServiceRestore puts a service's file from the chosen snapshot
// together beside the data and leaves the note the next start follows, then
// starts the server again where it can.
func requestServiceRestore(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	input := administratorServiceRestoreInput{}
	if err := event.BindBody(&input); err != nil || !restoreSnapshotNameValid(strings.TrimSpace(input.Snapshot)) {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "Choose a backup to restore.")
	}
	file, found := datafiles.Lookup(strings.TrimSpace(input.Service))
	if !found {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid,
			"Choose a service that keeps its data in a file of its own; the pages, accounts and settings come back only with the whole server.")
	}
	// A service that is off keeps its file closed; its data comes back with the whole server, or alone once it is on (service_switches.go).
	if datafiles.Resting(file) {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupInputInvalid,
			"Turn the service on first in Server admin → Apps; its data stays as it is while it is off.")
	}
	// Its line is the restore's own, which the start that brings the data in
	// keeps, naming the service and who asked (recordServiceRestoreAudit): the
	// server's data stays, and a line of the asking beside it would say one
	// restore twice, and one of a restore that never came in.
	keptOwnAuditLine(event)
	return restoreFromSnapshot(event, strings.TrimSpace(input.Snapshot),
		func(work string, source scheduledBackupSnapshotSource, name string, now time.Time) error {
			return stageServiceRestore(work, source, name, file, now)
		})
}

// stageServiceRestore puts a service's file from a snapshot, and its files
// in the large-file folder, together in the restore's work folder, checked
// as the start would open it, and leaves the note the next start follows.
func stageServiceRestore(work string, source scheduledBackupSnapshotSource, name string, file datafiles.File, now time.Time) error {
	entry, held := source.manifest.serviceEntry(file.Service)
	if !held {
		return restoreRefused{"", "it holds no data of " + file.Service + ": it was made before " + file.Service + " kept any",
			errors.New("the snapshot holds no file of " + file.Service)}
	}
	staged := filepath.Join(work, restoreStagedName)
	if err := errors.Join(dropRestoreFolder(staged), os.MkdirAll(staged, 0o700)); err != nil {
		return err
	}
	dataDir := restoreWorkDataDir(work)
	if serviceSwitchWaits(dataDir) {
		return restoreRefused{"", errServiceSwitchHalf.Error(), errServiceSwitchHalf}
	}
	var files *serviceFilesTake
	fail := func(err error) error {
		_ = dropRestoreFolder(staged)
		files.drop()
		return err
	}
	copied := filepath.Join(staged, file.Name)
	source.progress.step(backupProgressStepDatabase, entry.Bytes, 1)
	if err := source.unpackService(entry, copied); err != nil {
		return fail(errors.Join(errRestoreAssemble, err))
	}
	source.progress.done(0, 1)
	if version, err := datafiles.Check(context.Background(), file, copied); version > file.Newest {
		return fail(restoreRefused{errorCodeDataFromNewerLeafen, "it holds data a newer Leafen brought up to date; update this Leafen first", err})
	} else if err != nil {
		return fail(restoreRefused{"", "its copy of " + file.Service + "'s data doesn't open", err})
	}
	files, err := takeServiceFiles(dataDir, file.Service)
	if err != nil {
		return fail(err)
	}
	if err := files.fromSnapshot(source); err != nil {
		return fail(errors.Join(errRestoreAssemble, err))
	}
	source.progress.step(backupProgressStepFinishing, 0, 0)
	if err := leaveRestoreNote(staged, work, pendingRestore{
		Kind: restoreKindService, Service: file.Service, ServiceFiles: files.name(), Phase: restorePhaseReady, Snapshot: name, SHA256: source.manifestSHA256,
		Source: restoreStagedName, Keep: restoreBeforePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(),
		RequestedBy: source.requestedBy, Made: source.manifest.CreatedAt,
	}); err != nil {
		return fail(err)
	}
	return nil
}

// dropServiceRestore lets go of what a service's restore that is taken back
// put together in the service's area.
func dropServiceRestore(dataDir string, pending pendingRestore) {
	if pending.ServiceFiles == "" {
		return
	}
	if files, err := pendingServiceFiles(dataDir, pending); err == nil {
		files.drop()
	}
}

// dropAbandonedServiceRestores clears what service restores put together and
// never switched in — a command or a server stopped meanwhile — as the server
// starts serving, its own restores followed by then: it names the folders at
// once, before the page can ask for another, and clears them behind the
// server.
func dropAbandonedServiceRestores(app core.App) {
	dataDir := app.DataDir()
	if serviceSwitchWaits(dataDir) {
		return
	}
	for _, file := range datafiles.Services() {
		if err := datafiles.DropStagedRestore(dataDir, file); err != nil {
			app.Logger().Warn("a service's restore that didn't finish left its file", "service", file.Service, "error", err)
		}
	}
	abandoned := []string{}
	for _, area := range storedfiles.Areas() {
		abandoned = append(abandoned, area.Restoring(dataDir)...)
	}
	if len(abandoned) == 0 {
		return
	}
	serverBackgroundOf(app).run("service restores that didn't finish", func(context.Context) {
		for _, folder := range abandoned {
			if err := os.RemoveAll(folder); err != nil {
				app.Logger().Warn("a service's restore that didn't finish left its files", "folder", folder, "error", err)
			}
		}
	})
}

// followServiceRestore follows a service's restore as the server starts and
// before any service opens its file — one asked for before the server
// stopped, or one the program or the computer stopped in the middle of its
// switch. The switch keeps the restore's record, whose line of the audit log
// follows once the data is open (auditServiceRestores). What failed is kept for
// the page and the log, and the service's data is as it was: a service's
// restore never keeps the server from starting.
func followServiceRestore(app core.App, now time.Time) {
	dataDir := app.DataDir()
	work := restoreWorkDir(dataDir)
	waits := func() (pendingRestore, bool) {
		pending := pendingRestore{}
		asked := readRestoreFile(filepath.Join(work, restorePendingName), &pending) == nil && pending.Kind == restoreKindService
		return pending, asked
	}
	if _, asked := waits(); !asked && !serviceSwitchWaits(dataDir) {
		return
	}
	// Each app's data is in a file of its own, known once the folder is looked through (datafiles.Discover).
	datafiles.Found(dataDir)
	change, err := settleServiceSwitch(dataDir)
	if change != nil && change.Service == "" {
		log.Printf("leafen: %v", err)
		return
	}
	pending, asked := waits()
	switch {
	case change != nil:
		// What was asked for is this, its note not gone yet.
		pending = pendingRestore{Service: change.Service, Snapshot: change.Snapshot, RequestedBy: change.RequestedBy, Made: change.Made}
	case asked:
		change, err = applyServiceRestore(dataDir, work, pending, now)
	default:
		return
	}
	if errors.Is(err, errServiceSwitchHalf) {
		datafiles.Withhold(pending.Service, err)
	}
	var cleanErr error
	if err != nil {
		err = serviceAsItWas(pending.Service, err)
		cleanErr = noteServiceRestore(dataDir, pending.Service, serviceRestoreRecord{Snapshot: pending.Snapshot, At: now.UnixMilli(), Made: pending.Made,
			Failed: true, Error: err.Error(), Cause: restoreFailureCause(err)})
		log.Printf("leafen: %s's data couldn't be restored from the backup %s as asked before the server stopped: %v",
			pending.Service, pending.Snapshot, err)
	} else if change.FilesBefore != "" {
		log.Printf("leafen: %s's data was restored from the backup %s; what it replaced is in %s, and its files before in %s",
			pending.Service, pending.Snapshot, change.beforeIn(dataDir), change.filesBeforeIn(dataDir))
	}
	// Done or not, the note and what was put together go: one that
	// couldn't finish is asked for again from the page, not tried at each
	// start.
	if asked {
		cleanErr = errors.Join(cleanErr, os.RemoveAll(filepath.Join(work, restoreStagedName)),
			removeIfThere(filepath.Join(work, restorePendingName)), syncPath(work))
	}
	if cleanErr != nil {
		log.Printf("leafen: the note of %s's restore couldn't be let go of: %v", pending.Service, cleanErr)
	}
}

// auditServiceRestores keeps the line of the audit log of each service's
// restore that has none yet, once the server's data is open: a start that was
// cut off before it leaves it to the next.
func auditServiceRestores(app core.App) {
	for service, record := range readServiceRestores(app.DataDir()) {
		if !record.Unaudited {
			continue
		}
		recordServiceRestoreAudit(app, service, record.Snapshot, record.RequestedBy, record.CommandLine)
		record.Unaudited, record.RequestedBy, record.CommandLine = false, "", false
		if err := noteServiceRestore(app.DataDir(), service, record); err != nil {
			app.Logger().Warn("leafen restore: a service's restore may have a second line in the audit log", "service", service, "error", err)
		}
	}
}

// applyServiceRestore switches in what a restore asked for put together.
func applyServiceRestore(dataDir, work string, pending pendingRestore, now time.Time) (*serviceSwitch, error) {
	file, found := datafiles.Lookup(pending.Service)
	if !found {
		return nil, fmt.Errorf("no service named %q keeps its data in a file of its own on this server now", pending.Service)
	}
	files, err := pendingServiceFiles(dataDir, pending)
	if err != nil {
		return nil, err
	}
	change, _, err := switchServiceIn(context.Background(), dataDir, file, filepath.Join(work, restoreStagedName, file.Name), files,
		serviceSwitch{Snapshot: pending.Snapshot, RequestedBy: pending.RequestedBy, Made: pending.Made, At: now.UnixMilli()},
		func() error { return removeIfThere(filepath.Join(work, restorePendingName)) })
	return change, err
}

// pendingServiceFiles are the files put together for a service's restore
// that was asked for, where its note says they are.
func pendingServiceFiles(dataDir string, pending pendingRestore) (*serviceFilesTake, error) {
	area, keeps := storedfiles.Lookup(pending.Service)
	if !keeps {
		return nil, nil
	}
	if pending.ServiceFiles == "" {
		// Asked of the version before, which left them beside the data, or
		// none where the backup held none.
		files, err := takeServiceFiles(dataDir, pending.Service)
		if err != nil {
			return nil, err
		}
		before := filepath.Join(restoreWorkDir(dataDir), restoreStagedName, serviceRestoreStagedFiles)
		if _, err := os.Stat(before); err == nil {
			err = os.CopyFS(files.staged, os.DirFS(before))
			if err != nil {
				files.drop()
				return nil, err
			}
		}
		return files, nil
	}
	place := area.Place() + "/" + pending.ServiceFiles
	if !storedfiles.OfRestore(place) || strings.Contains(pending.ServiceFiles, "/") {
		return nil, errors.New("the restore's note names a folder it can't")
	}
	staged := placeIn(dataDir, place)
	if _, err := os.Stat(staged); err != nil {
		return nil, fmt.Errorf("the files put together for it aren't there (is the disk they are on connected?): %w", err)
	}
	return &serviceFilesTake{place: area.Place(), staged: staged}, nil
}

// serviceRestoreRecord is how a service's last restore alone went.
type serviceRestoreRecord struct {
	Snapshot string `json:"snapshot"`
	At       int64  `json:"at"`
	// Made is when the backup was made, as its own list says.
	Made   string `json:"made,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	Error  string `json:"error,omitempty"`
	// Cause is a restoreFailure's.
	Cause string `json:"cause,omitempty"`
	// Unaudited is one without its line in the audit log yet, which names
	// RequestedBy, the administrator who asked for it from the screen, or says
	// that the command line made it.
	Unaudited   bool   `json:"unaudited,omitempty"`
	RequestedBy string `json:"requestedBy,omitempty"`
	CommandLine bool   `json:"commandLine,omitempty"`
}

// readServiceRestores is each service's last restore alone, by service.
func readServiceRestores(dataDir string) map[string]serviceRestoreRecord {
	records := map[string]serviceRestoreRecord{}
	// dropped read: a record that can't be read says no restore
	_ = readRestoreFile(filepath.Join(restoreWorkDir(dataDir), serviceRestoreRecordName), &records)
	return records
}

// noteServiceRestore keeps how a service's last restore alone went.
func noteServiceRestore(dataDir, service string, record serviceRestoreRecord) error {
	records := readServiceRestores(dataDir)
	records[service] = record
	return writeRestoreFile(restoreWorkDir(dataDir), serviceRestoreRecordName, records)
}

// projectDataServices is each service that keeps a file of its own, as the
// page shows it: whether its file opened at this start, and why not, and
// its last restore alone while a restore's word stays (restoreKeepFor).
func projectDataServices(app core.App) []administratorDataService {
	files := datafiles.Services()
	if len(files) == 0 {
		return nil
	}
	records := readServiceRestores(app.DataDir())
	now := time.Now()
	services := make([]administratorDataService, 0, len(files))
	for _, file := range files {
		// A service that is off isn't among them: its file stays as it is, closed (service_switches.go).
		if datafiles.Resting(file) {
			continue
		}
		item := administratorDataService{Service: file.Service}
		item.LegalHold, _ = serviceHeldIn(context.Background(), app.DataDir(), file.Service) // dropped read: a file that can't say is told of above
		if failure, failed := datafiles.Failed(file.Service); failed {
			item.Maintenance, item.MaintenanceError = failure.Kind, failure.Error
		}
		// Opened, and found damaged after (data_damage.go).
		item.DamageFound, item.Damaged = serviceDamage(app, file.Service)
		if record, found := records[file.Service]; found && now.Sub(time.UnixMilli(record.At)) <= restoreKeepFor {
			item.LastRestoreAt = time.UnixMilli(record.At).UTC().Format(time.RFC3339)
			item.LastRestoreSnapshot, item.LastRestoreFailed = record.Snapshot, record.Failed
			item.LastRestoreError, item.LastRestoreCause = record.Error, record.Cause
		}
		services = append(services, item)
	}
	return services
}
