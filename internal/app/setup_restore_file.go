package app

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// A backup file, the zip Settings makes and gives to download, restored at a
// new server's first start: one on the server's computer, named itself or by
// the folder it is in, or one sent from the browser (setup_restore_upload.go).
// Whoever lost a server and has that file alone was told its folder held no
// backups. A file is told of only once it reads as a Leafen backup, or has
// the name Leafen gives one: the screen is open before anyone has signed in,
// and says of any other path what it says of one that isn't there.

const (
	// setupRestoreTargetFile is a file sent from the browser.
	setupRestoreTargetFile = "file"
	// setupRestoreChoiceFile begins the choice of a file, before its name.
	setupRestoreChoiceFile = "file:"
	// setupRestoreFilesMost is how many zips of a folder are looked into.
	setupRestoreFilesMost = 100
	backupFileNameBegins  = "leafen-server-backup-"
)

// setupRestoreFile is a backup file found.
type setupRestoreFile struct {
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	Bytes     int64  `json:"bytes"`
	// Named as Leafen's and not whole: cut short, or damaged.
	Damaged bool `json:"damaged,omitzero"`
}

func isZipName(name string) bool { return strings.EqualFold(filepath.Ext(name), ".zip") }

// setupRestoreFileAt looks into one file: false for anything but a backup.
func setupRestoreFileAt(path string) (setupRestoreFile, bool) {
	return setupRestoreFileNamed(path, filepath.Base(path))
}

// setupRestoreFileNamed is setupRestoreFileAt for a file kept under another
// name than its own.
func setupRestoreFileNamed(path, name string) (setupRestoreFile, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || !isZipName(name) {
		return setupRestoreFile{}, false
	}
	file := setupRestoreFile{Name: name, Bytes: info.Size()}
	manifest, err := readBackupArchive(path)
	if err != nil {
		// Data a restore can't take is a backup still, refused with why once chosen.
		file.Damaged = !errors.Is(err, errRetiredProductData) && !errors.Is(err, datafiles.ErrUnsupported)
		return file, strings.HasPrefix(file.Name, backupFileNameBegins) || !file.Damaged
	}
	file.CreatedAt = momentSaid(manifest.Made)
	return file, true
}

// setupRestoreFilesIn are the backup files at a path the person named: the
// file itself, or those in the folder and in its "Leafen backups", the last
// made first.
func setupRestoreFilesIn(path string) []setupRestoreFile {
	files := []setupRestoreFile{}
	if file, found := setupRestoreFileAt(path); found {
		return append(files, file)
	}
	looked := 0
	for _, folder := range []string{path, filepath.Join(path, scheduledBackupRootName)} {
		entries, err := os.ReadDir(folder)
		if err != nil {
			continue
		}
		for _, entry := range slices.Backward(entries) {
			if !isZipName(entry.Name()) || looked >= setupRestoreFilesMost {
				continue
			}
			looked++
			if file, found := setupRestoreFileAt(filepath.Join(folder, entry.Name())); found {
				files = append(files, file)
			}
		}
	}
	slices.SortStableFunc(files, func(a, b setupRestoreFile) int { return strings.Compare(b.CreatedAt, a.CreatedAt) })
	return files
}

// setupRestoreFilePath is where a chosen file is, among those the place has.
func (input setupRestoreInput) setupRestoreFilePath(app core.App) (string, bool) {
	name, chosen := strings.CutPrefix(strings.TrimSpace(input.Choice), setupRestoreChoiceFile)
	if !chosen || name == "" || name != filepath.Base(name) {
		return "", false
	}
	if input.Target == setupRestoreTargetFile {
		sent, whole := setupRestoreUploadsOf(app).whole(app)
		return sent.path(app), whole && sent.Name == name
	}
	place, ok := input.place(app)
	if !ok || place.Target != scheduledBackupTargetFolder {
		return "", false
	}
	for _, path := range []string{place.Folder, filepath.Join(place.Folder, name), filepath.Join(place.Folder, scheduledBackupRootName, name)} {
		if _, found := setupRestoreFileAt(path); found && filepath.Base(path) == name {
			return path, true
		}
	}
	return "", false
}

// stageSetupFileRestore puts a backup file together beside the data and
// leaves the note the next start follows, as a snapshot's restore does.
func stageSetupFileRestore(ctx context.Context, app core.App, input setupRestoreInput, path, work string) error {
	if err := requireRestoreSwitch(app.DataDir()); err != nil {
		return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the backup together.", err)
	}
	manifest, err := readBackupArchive(path)
	if errors.Is(err, errRetiredProductData) {
		return refuseSetupRestore(http.StatusUnprocessableEntity, errorCodeDataBeforeSchemaBaseline, "That backup can't be restored here: "+err.Error()+".", nil)
	} else if errors.Is(err, datafiles.ErrUnsupported) {
		return refuseSetupRestore(http.StatusUnprocessableEntity, errorCodeDataFromNewerLeafen, "That backup can't be restored here: a newer Leafen made it; update this Leafen first.", nil)
	} else if err != nil {
		return setupRestoreAssembleRefusal(app, "restore-file-open", err, errorCodeScheduledBackupSnapshotUnavailable, restoreDamagedMessage)
	}
	if err := roomForBackupFile(app.DataDir(), path); err != nil {
		return err
	}
	staged := filepath.Join(work, restoreStagedName)
	if err := newRestoreFolder(staged); err != nil {
		return refuseSetupRestore(http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't put the backup together.", err)
	}
	err = fillFromBackupFile(ctx, path, staged, manifest)
	var refused restoreRefused
	if err == nil {
		backupProgressFrom(ctx).step(backupProgressStepFinishing, 0, 0)
		err = stagedRestoreRefusal(staged)
	}
	now := time.Now()
	if err == nil {
		made := manifest.Made
		if made.IsZero() {
			made = now
		}
		err = leaveRestoreNote(staged, work, pendingRestore{
			Kind: restoreKindRestore, Phase: restorePhaseReady, Snapshot: restoreStamp(made), Source: restoreStagedName,
			Keep: restoreBeforePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(), FirstSetup: input.firstSetup(),
			Made: momentSaid(manifest.Made), filesSettled: true,
		})
	}
	if err == nil {
		return nil
	}
	_ = dropRestoreFolder(staged)
	if errors.As(err, &refused) {
		return refuseSetupRestore(http.StatusUnprocessableEntity, refused.codeOr(errorCodeScheduledBackupSnapshotUnavailable),
			"That backup can't be restored here: "+refused.message+".", nil)
	}
	return setupRestoreAssembleRefusal(app, "restore-file", err, errorCodeScheduledBackupSnapshotUnavailable, restoreDamagedMessage)
}

// fillFromBackupFile puts what a backup file holds into a folder, without
// what is only of the file's own.
func fillFromBackupFile(ctx context.Context, path, folder string, manifest datafiles.Manifest) error {
	if err := extractBackupArchive(ctx, path, folder); err != nil {
		return err
	}
	if err := dropUnlistedDataFiles(folder, manifest); err != nil {
		return err
	}
	list := filepath.Join(folder, filepath.FromSlash(datafiles.ManifestPath))
	if err := os.Remove(list); err != nil {
		return err
	}
	// dropped error: other files may be in its folder
	_ = os.Remove(filepath.Dir(list))
	return nil
}

// roomForBackupFile refuses a backup file whose content the server's disk has
// no room for, before any of it is put there.
func roomForBackupFile(dataDir, path string) error {
	var bytes uint64
	if err := eachBackupZipFile(path, func(entry *zip.File) error { bytes += entry.UncompressedSize64; return nil }); err != nil {
		return nil // the restore says what is wrong with it
	}
	return roomForRestore(dataDir, bytes)
}

// restoreRoomLeft is what a restore leaves of the disk.
const restoreRoomLeft = 64 << 20

func roomForRestore(dataDir string, bytes uint64) error {
	free, _, ok := dataDiskSpace(dataDir)
	if !ok || free >= bytes+restoreRoomLeft {
		return nil
	}
	return refuseSetupRestore(http.StatusInsufficientStorage, errorCodeScheduledBackupNoSpace,
		fmt.Sprintf("There's no room on this server to put the backup together: it takes %.1f GB, and %.1f GB is free.", float64(bytes)/1e9, float64(free)/1e9), nil)
}
