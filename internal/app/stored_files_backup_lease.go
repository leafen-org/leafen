package app

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The stored files' clean-up (sweepStoredFiles) lets go of no bytes while a
// backup is reading the data folder. A backup reads the bytes put in since it
// began only after it copied the services' records (readDataFolder); bytes
// whose record went in between — the drive's hourly upkeep forgetting what
// was deleted 25 days before, a version no longer kept — and that the
// clean-up let go of before the backup reached them were missing from a
// backup whose records still pointed to them. So each backup — the
// administrator's and the command line's file, a scheduled snapshot — holds a
// lease, shared, while it reads the folder, and the clean-up takes it alone
// for each service's area without waiting: while a backup holds it, the area
// waits for the next hour, and a backup that starts while an area is being
// cleared waits for that area. The lease is a lock on a file in the backups
// folder, which backups leave out, so it holds across processes: a command
// line backup beside a running server.

const (
	storedFilesReadLeaseName = ".leafen-stored-files.lock"
	storedFilesReadLeaseWait = 200 * time.Millisecond
)

func openStoredFilesReadLease(dataDir string) (*os.File, error) {
	root := filepath.Join(dataDir, core.LocalBackupsDirName)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	return openBackupLockFile(filepath.Join(root, storedFilesReadLeaseName))
}

// holdStoredFilesReadLease takes the lease a backup holds while it reads the
// data folder, beside other backups, waiting while an area is being cleared.
func holdStoredFilesReadLease(ctx context.Context, dataDir string) (func(), error) {
	file, err := openStoredFilesReadLease(dataDir)
	if err != nil {
		return nil, err
	}
	for {
		unlock, taken, err := trySharedBackupFileLock(file)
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
		select {
		case <-ctx.Done():
			_ = file.Close()
			return nil, ctx.Err()
		case <-time.After(storedFilesReadLeaseWait):
		}
	}
}

// tryStoredFilesClearLease takes the lease alone for clearing an area, or
// says a backup holds it.
func tryStoredFilesClearLease(dataDir string) (func(), bool, error) {
	file, err := openStoredFilesReadLease(dataDir)
	if err != nil {
		return nil, false, err
	}
	unlock, taken, err := tryExclusiveBackupFileLock(file)
	if err != nil || !taken {
		_ = file.Close()
		return nil, false, err
	}
	return func() {
		_ = unlock()
		_ = file.Close()
	}, true, nil
}
