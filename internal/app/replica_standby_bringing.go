package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leafen.org/leafen/internal/storedfiles"
)

// A standby brings the replica's files some at a time. Those of a time are
// kept as on their way first, then written in their places, then the disk is
// waited for, and only then are they kept as there (replica_standby_applied.go):
// however it is cut off, no file is taken for whole that isn't, and what came
// before the last wait isn't received again. Nothing reads the folder before
// all of it came (takesOver).

const (
	// standbyFilesAtOnce and standbyBytesAtOnce are how many files, or how much
	// of them, are brought at a time.
	standbyFilesAtOnce = restoredFilesWindow
	standbyBytesAtOnce = restoredBytesWindow
	// standbyDiskEvery is how long files come from a slow place before the
	// disk is waited for all the same.
	standbyDiskEvery = 10 * time.Second
)

type standbyBringing struct {
	session *standbySession
	store   scheduledBackupStore
	coming  *standbyComing
	changes []standbyFileChange
	bytes   int64
	// lacking are the files the replica turned out to lack: the others come
	// all the same, and these are asked for again at the next turn.
	lacking *replicaLacks
	// gap is a list some of whose pieces are gone: a file it doesn't name may
	// be one they did, and stays here.
	gap bool
}

func (bringing *standbyBringing) add(change standbyFileChange) error {
	if bringing.gap && !change.listed {
		return nil
	}
	bringing.changes, bringing.bytes = append(bringing.changes, change), bringing.bytes+change.entry.Bytes
	if len(bringing.changes) < standbyFilesAtOnce && bringing.bytes < standbyBytesAtOnce {
		return nil
	}
	return bringing.bring()
}

// bring brings and takes away the files gathered.
func (bringing *standbyBringing) bring() (err error) {
	changes, applied, root := bringing.changes, bringing.session.applied, bringing.session.files()
	bringing.changes, bringing.bytes = bringing.changes[:0], 0
	came, gone := make([]standbyAppliedFile, 0, len(changes)), []string{}
	for _, change := range changes {
		came = append(came, standbyAppliedFile{path: change.path})
	}
	if err := applied.keep(came); err != nil {
		return err
	}
	came = came[:0]
	files, waited := restoredStoredFiles(root), time.Now()
	settle := func() error {
		err := files.finish()
		files.close()
		if err == nil {
			err = applied.keep(came)
		}
		files, waited, came = restoredStoredFiles(root), time.Now(), came[:0]
		return err
	}
	// What came is kept however the rest goes.
	defer func() {
		if settled := settle(); settled != nil {
			err = errors.Join(err, settled)
			return
		}
		err = errors.Join(err, applied.forget(gone))
	}()
	for _, change := range changes {
		if !change.listed {
			// One that can't be taken away now is tried again with the next whole list.
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(change.path))); err == nil || errors.Is(err, fs.ErrNotExist) {
				gone = append(gone, change.path)
			}
			continue
		}
		if err := bringing.receive(files, root, change.entry); errors.Is(err, errReplicaLacksFile) {
			// A place that is away lacks everything, its owner's mark too.
			if err := replicaWriteHeld(bringing.store, replicaRoot()); err != nil {
				return err
			}
			bringing.lacking.lack(change.path)
			continue
		} else if err != nil {
			return err
		}
		came = append(came, standbyAppliedFile{path: change.path, content: change.entry.SHA256})
		bringing.coming.files.Add(-1)
		if time.Since(waited) >= standbyDiskEvery {
			if err := settle(); err != nil {
				return err
			}
		}
	}
	return nil
}

// receive writes one file in its place, checked against its SHA-256.
func (bringing *standbyBringing) receive(files *restoredFiles, root string, entry scheduledBackupEntry) error {
	key := bringing.session.key
	content, err := key.reader(bringing.store, scheduledBackupBlobStorePath(scheduledBackupRootName, key.blobName(entry.SHA256)))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s: %w", errReplicaLacksFile, entry.Path, err)
	}
	if err != nil {
		return err
	}
	defer content.Close()
	return files.putInDataFolder(root, entry.Path, entry.Bytes, func(path string) error {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := restoreScheduledBackupFile(comingReader{content, bringing.coming}, path, entry); damagedBackup(err) {
			return fmt.Errorf("%w: %w", errReplicaLacksFile, err)
		} else if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Path, storedfiles.Folder+"/") {
			return nil
		}
		return errors.Join(syncPath(path), syncPath(filepath.Dir(path)))
	})
}
