package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// What a folder given to `restore` is when it holds no backup to restore. The
// command used to call every folder without a snapshot's plain list an
// encrypted backup and ask for a recovery code or password it never had
// (2026-12-09: a data folder kept before an update, given to bring that data
// back). A folder with a snapshot's list, plain or sealed, is a snapshot; any
// other is said for what it is, with what to give or do instead.

// errScheduledBackupNotSnapshot is a place with no snapshot list at all,
// plain or sealed, whatever opens it.
var errScheduledBackupNotSnapshot = errors.New("the folder is not a Leafen folder snapshot")

// restoreTakes is what `restore --input` takes, said after what a folder is.
const restoreTakes = "restore takes a backup zip with its --sha256, or one snapshot folder from \"" +
	scheduledBackupRootName + "/" + scheduledBackupSnapshotsName + "\""

// openRestoreFolderOrNothing opens a snapshot folder given to restore, or
// says why there's nothing to restore at the path: nothing there at all (a
// path typed wrong used to be asked for a zip's SHA-256), what the system
// said of it, or what the folder is when it holds no snapshot.
func openRestoreFolderOrNothing(dataDir, input, expectedSHA256 string, secret scheduledBackupSecret, statErr error) (scheduledBackupSnapshotSource, error) {
	if errors.Is(statErr, fs.ErrNotExist) {
		return scheduledBackupSnapshotSource{}, fmt.Errorf("there's nothing at %s; %s", input, restoreTakes)
	}
	if statErr != nil {
		return scheduledBackupSnapshotSource{}, statErr
	}
	if pathWithin(dataDir, input) {
		return scheduledBackupSnapshotSource{}, errors.New("input path must be outside the Leafen data root")
	}
	source, err := openScheduledBackupSnapshot(input, expectedSHA256, secret)
	if errors.Is(err, errScheduledBackupNotSnapshot) {
		return scheduledBackupSnapshotSource{}, restoreFolderNotSnapshot(input)
	}
	return source, err
}

// restoreFolderNotSnapshot says what folder is, given to restore as a
// snapshot that it isn't: a data folder (one kept before an update named so),
// a backup place or its snapshots folder, or a folder with nothing of
// Leafen's.
func restoreFolderNotSnapshot(folder string) error {
	if said := dataFolderNotBackup(folder); said != "" {
		return errors.New(said)
	}
	if filepath.Base(folder) == scheduledBackupSnapshotsName && filepath.Base(filepath.Dir(folder)) == scheduledBackupRootName {
		return errors.New("the folder holds the backup place's snapshots, not one of them: give one snapshot folder in it to --input")
	}
	backups := folder
	if filepath.Base(folder) != scheduledBackupRootName && restoreFolderHas(filepath.Join(folder, scheduledBackupRootName)) {
		backups = filepath.Join(folder, scheduledBackupRootName)
	}
	snapshots, replica := filepath.Join(backups, scheduledBackupSnapshotsName), restoreFolderHas(filepath.Join(backups, replicaFolderName))
	if restoreFolderHas(snapshots) || replica {
		said := "the folder is a backup place, not one snapshot: give one snapshot folder in " + snapshots + " to --input"
		if replica {
			said += ", or restore its replica with --replica"
		}
		return errors.New(said)
	}
	return fmt.Errorf("%w: it holds no Leafen backup; %s", errScheduledBackupNotSnapshot, restoreTakes)
}

// dataFolderNotBackup says a folder holding a Leafen database is a data folder,
// and how to start Leafen on it; "" for any other.
func dataFolderNotBackup(folder string) string {
	if info, err := os.Stat(filepath.Join(folder, dataDatabaseFile)); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	if match := migrationRecoveryNamePattern.FindStringSubmatch(filepath.Base(folder)); match != nil && match[4] == "" {
		return fmt.Sprintf("the folder is the data kept before the update from schema %s to %s, a data folder of its own and not a backup: "+
			"to go back to it, copy the folder whole as a new data folder and start the earlier release on the copy with --dir; %s",
			match[1], match[2], restoreTakes)
	}
	return "the folder is a Leafen data folder, not a backup: to start Leafen on it, copy the folder whole as a new data folder and give the copy to --dir; " +
		restoreTakes
}

func restoreFolderHas(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
