package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/storedfiles"
)

// What is switched with the data by renames has to lie on the data folder's
// own disk, as nothing is renamed to another: a restore put together and the
// data it replaces, a standby's copy of its primary, the data as it was before
// an update, what a service's restore replaces. It lies in the backups folder —
// unless that is on another disk, linked or mounted there because backups
// filled this one, where an update's start failed and a restore's start did
// so every time: then in a folder of the data folder's own.

// dataDiskWorkName is that folder of the data folder. It stays as the backups
// folder does through a restore, and no copy holds it.
const dataDiskWorkName = ".leafen-backups"

// dataDiskWork keeps which it is for each data folder, so one process goes by
// one folder however its disks change.
var dataDiskWork sync.Map

// dataDiskWorkPlace is the folder for what is renamed in and out of the data,
// as its name in the data folder.
func dataDiskWorkPlace(dataDir string) string {
	if place, known := dataDiskWork.Load(dataDir); known {
		return place.(string)
	}
	backups := filepath.Join(dataDir, core.LocalBackupsDirName)
	if _, err := os.Stat(backups); err != nil {
		// Made when first needed, on this disk.
		return core.LocalBackupsDirName
	}
	place := core.LocalBackupsDirName
	if onOtherDisk(tryRename(dataDir, backups)) {
		place = dataDiskWorkName
	}
	dataDiskWork.Store(dataDir, place)
	return place
}

func dataDiskWorkFolder(dataDir string) string {
	return filepath.Join(dataDir, dataDiskWorkPlace(dataDir))
}

// tryRename tries a rename from one folder into another with a file of its
// own: two folders on one disk may still be mounted apart, where nothing
// renames across either, so only a rename tells.
func tryRename(from, to string) error {
	trial, err := os.CreateTemp(from, ".leafen-trial-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(trial.Name())
	if err := trial.Close(); err != nil {
		return err
	}
	there := filepath.Join(to, filepath.Base(trial.Name()))
	if err := os.Rename(trial.Name(), there); err != nil {
		return err
	}
	return os.Remove(there)
}

// onOtherDisk says whether a rename failed for going to another disk.
func onOtherDisk(err error) bool {
	const notSameDevice = syscall.Errno(17) // Windows' ERROR_NOT_SAME_DEVICE
	return errors.Is(err, syscall.EXDEV) || runtime.GOOS == "windows" && errors.Is(err, notSameDevice)
}

// requireRestoreSwitch is an error where a restore couldn't put the data held
// now aside: a folder of it is a disk of its own mounted there, which can't be
// renamed and whose files don't go to another disk in a moment. The
// large-file folder's files are switched on their disk
// (restore_storage_disk.go), and a folder linked to another disk goes as its
// link. It is asked before the backup is put together, rather than found by
// the start that would switch them.
func requireRestoreSwitch(dataDir string) error {
	left, err := restoreLeftInPlace(pendingRestore{Kind: restoreKindRestore}, dataDir)
	if err != nil {
		return err
	}
	stays := map[string]bool{}
	for _, name := range left {
		stays[name] = true
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || stays[entry.Name()] || entry.Name() == storedfiles.Folder {
			continue
		}
		path := filepath.Join(dataDir, entry.Name())
		if onOtherDisk(tryRename(path, dataDir)) {
			return fmt.Errorf("%s is a disk of its own, mounted there, and a restore can't put the files on it aside: "+
				"stop the server and restore into a new, empty data folder with leafen restore", path)
		}
	}
	return nil
}

// giveUpRestore settles a restore, its undoing or a reset whose start couldn't
// move the data held now aside, for cause, with all of it where it was: the
// start goes on with that data, as after any restore that couldn't finish,
// and the screen says so — it failed at every start before, and the server
// stayed down. One that takes the replica over keeps the server down: what
// it held before isn't the primary's.
func giveUpRestore(work string, pending pendingRestore, cause error, now time.Time) error {
	keep := filepath.Join(work, pending.Keep)
	if err := os.Remove(keep); err != nil || pending.TakesOver {
		return errors.Join(cause, err)
	}
	if err := writeRestoreFile(work, restoreFailedName, restoreFailure{
		Kind: pending.Kind, Snapshot: pending.Snapshot, RequestedAt: pending.RequestedAt, FailedAt: now.UnixMilli(),
		Cause: restoreFailureCause(cause),
	}); err != nil {
		return errors.Join(cause, err)
	}
	// Put together here it is of no use; data kept from before an earlier
	// restore stays to its time.
	if pending.Source == restoreStagedName {
		if err := dropRestoreFolder(filepath.Join(work, pending.Source)); err != nil {
			return errors.Join(cause, err)
		}
	}
	if err := errors.Join(removeIfThere(filepath.Join(work, restorePendingName)), syncPath(work)); err != nil {
		return errors.Join(cause, err)
	}
	log.Printf("leafen: the restore asked for before the server stopped couldn't finish: %v; nothing was restored, "+
		"and the server starts on the data it held before", cause)
	return nil
}
