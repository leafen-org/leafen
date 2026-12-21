package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// What one Leafen process does in the data folder doesn't go from under
// another's (2026-11-06: a server bringing its data up stopped with
// "LEAFEN_SCHEMA_MIGRATION_RECOVERY_FAILED: unable to open database …
// .pb_temp_to_delete/auxiliary.db" as `account device-code` started beside
// it). PocketBase empties its temporary folder at every process's start,
// whatever another process has there. So Leafen keeps its own work — a
// database copied for a snapshot or a backup file, files on their way to
// WebDAV, the replica's spool — in a folder of its own, which a start empties
// only of what has lain there a day. And one process opens the folder's
// databases at a time, as PocketBase makes its own tables there
// (takeDataOpeningTurn).

// leafenTempDirName is Leafen's own work folder in the data folder, left out
// of backups and snapshots as PocketBase's is: the services' scratch folder
// too (datafiles.Scratch), where each keeps what is only its for a while.
const leafenTempDirName = datafiles.ScratchFolder

const (
	dataOpeningLockName = ".leafen-temp.lock"
	// A start waits this long at most for another process's.
	dataOpeningWait     = 30 * time.Minute
	dataOpeningSaidEach = 15 * time.Second
	// What has lain in Leafen's own folder this long is left from a process
	// that stopped; nothing at work keeps a file there that long.
	leafenTempAbandonedAge = 24 * time.Hour
)

func leafenTempDir(dataDir string) string { return filepath.Join(dataDir, leafenTempDirName) }

// takeDataOpeningTurn waits while another process opens the data folder's
// databases, saying so now and then, and gives what ends this one's turn.
func takeDataOpeningTurn(dataDir string) (func(), error) {
	root := filepath.Join(dataDir, core.LocalBackupsDirName)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	file, err := openBackupLockFile(filepath.Join(root, dataOpeningLockName))
	if err != nil {
		return nil, err
	}
	started := time.Now()
	said := started
	for {
		unlock, taken, err := tryExclusiveBackupFileLock(file)
		if err != nil {
			_ = file.Close()
			return nil, err
		}
		if taken {
			return func() {
				_ = unlock()
				_ = file.Close()
			}, nil
		}
		if time.Since(started) > dataOpeningWait {
			_ = file.Close()
			return nil, errors.New("another Leafen process is still starting on this data folder")
		}
		if time.Since(said) >= dataOpeningSaidEach {
			said = time.Now()
			fmt.Fprintln(os.Stderr, "leafen: waiting for another Leafen process to start on this data folder")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// dropAbandonedLeafenTemp clears what a stopped process left in Leafen's own
// folder (and a container's temporary files there).
func dropAbandonedLeafenTemp(dataDir string) {
	root := leafenTempDir(dataDir)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && time.Since(info.ModTime()) > leafenTempAbandonedAge {
			_ = os.RemoveAll(filepath.Join(root, entry.Name()))
		}
	}
}
