package app

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"leafen.org/leafen/internal/storedfiles"
)

// A service that keeps files in the large-file folder (internal/storedfiles)
// gets their bytes back with its own file when it alone is restored: its
// records point to bytes by key, and bytes let go of since the backup would
// otherwise be missing, while bytes put in since would be left to no record.
// Every backup holds the large-file folder whole — the backup file in its
// zip, a snapshot in its contents — so the service's area comes out of it
// as it was, put together first in a folder of the area's own and so on the
// area's disk, and is switched in with the service's file
// (backup_restore_service_switch.go).

// serviceFilesTake is a service's area to take out of a backup: its place in
// the data folder, and the folder it is put together in. A service that
// keeps no files there has none, nil.
type serviceFilesTake struct {
	place  string
	staged string
}

// takeServiceFiles makes the folder a service's files are put together in.
func takeServiceFiles(dataDir, service string) (*serviceFilesTake, error) {
	area, keeps := storedfiles.Lookup(service)
	if !keeps {
		return nil, nil
	}
	staged, err := area.NewRestoring(dataDir)
	if err != nil {
		return nil, err
	}
	return &serviceFilesTake{place: area.Place(), staged: staged}, nil
}

// folder is where the files are put together, "" for a service without any.
func (take *serviceFilesTake) folder() string {
	if take == nil {
		return ""
	}
	return take.staged
}

// name is the folder's name in the service's area.
func (take *serviceFilesTake) name() string {
	if take == nil {
		return ""
	}
	return filepath.Base(take.staged)
}

// drop takes away what was put together and isn't switched in.
func (take *serviceFilesTake) drop() {
	if take != nil {
		_ = os.RemoveAll(take.staged)
	}
}

// fromArchive stages the area as a backup file holds it, its entries
// checked already (readBackupArchive), until ctx ends. The disk has it all
// once it is done, as after fromSnapshot, before anything is switched.
func (take *serviceFilesTake) fromArchive(ctx context.Context, archivePath string) error {
	if take == nil {
		return nil
	}
	progress, files, bytes := backupProgressFrom(ctx), 0, int64(0)
	if err := eachBackupZipFile(archivePath, func(entry *zip.File) error {
		if _, ok := take.within(filepath.ToSlash(entry.Name)); ok && !entry.FileInfo().IsDir() {
			files, bytes = files+1, bytes+int64(entry.UncompressedSize64)
		}
		return nil
	}); err != nil {
		return err
	}
	progress.step(backupProgressStepFiles, bytes, files)
	put := &restoredFiles{folder: take.staged}
	defer put.close()
	if err := eachBackupZipFile(archivePath, func(entry *zip.File) error {
		relative, ok := take.within(filepath.ToSlash(entry.Name))
		if !ok || entry.FileInfo().IsDir() {
			return nil
		}
		if err := validateBackupArchiveEntry(entry); err != nil {
			return err
		}
		source, err := entry.Open()
		if err != nil {
			return err
		}
		err = put.put(relative, int64(entry.UncompressedSize64), func(path string) error {
			output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(output, progress.reader(pacedRestoredFile(contextReader{ctx: ctx, source: source}, path)))
			return errors.Join(err, output.Close())
		})
		source.Close()
		if err == nil {
			progress.done(0, 1)
		}
		return err
	}); err != nil {
		return err
	}
	return put.finish()
}

// fromSnapshot stages the area as a snapshot holds it, each file checked
// against the SHA-256 its list gives.
func (take *serviceFilesTake) fromSnapshot(source scheduledBackupSnapshotSource) error {
	if take == nil {
		return nil
	}
	// Gone through once to count what there is, and once to put it back.
	files, bytes := 0, int64(0)
	if err := source.eachFile(func(file scheduledBackupEntry) error {
		if _, ok := take.within(file.Path); ok {
			files, bytes = files+1, bytes+file.Bytes
		}
		return nil
	}); err != nil {
		return err
	}
	source.progress.step(backupProgressStepFiles, bytes, files)
	key, put := source.key, &restoredFiles{folder: take.staged}
	defer put.close()
	err := source.eachFile(func(file scheduledBackupEntry) error {
		relative, ok := take.within(file.Path)
		if !ok {
			return nil
		}
		content, err := key.reader(source.store, scheduledBackupBlobStorePath(source.root, key.blobName(file.SHA256)))
		if err != nil {
			return errors.Join(errors.New("the snapshot's content for "+file.Path+" is missing"), err)
		}
		err = put.put(relative, file.Bytes, func(path string) error {
			return restoreScheduledBackupFile(source.progress.reader(content), path, file)
		})
		content.Close()
		if err == nil {
			source.progress.done(0, 1)
		}
		return err
	})
	if err != nil {
		return err
	}
	return put.finish()
}

// within is a backup's path within the area, false for one outside it.
func (take *serviceFilesTake) within(path string) (string, bool) {
	relative, ok := strings.CutPrefix(path, take.place+"/")
	if !ok || relative == "" || !scheduledBackupEntryPathValid(path) {
		return "", false
	}
	return relative, true
}
