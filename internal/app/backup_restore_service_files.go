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

// settled makes what was put together last, before the switch.
func (take *serviceFilesTake) settled() error {
	if take == nil {
		return nil
	}
	return syncRestoredTree(take.staged, syncPath)
}

// drop takes away what was put together and isn't switched in.
func (take *serviceFilesTake) drop() {
	if take != nil {
		_ = os.RemoveAll(take.staged)
	}
}

// fromArchive stages the area as a backup file holds it, its entries
// checked already (readBackupArchive), until ctx ends.
func (take *serviceFilesTake) fromArchive(ctx context.Context, archivePath string) error {
	if take == nil {
		return nil
	}
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, entry := range reader.File {
		relative, ok := take.within(filepath.ToSlash(entry.Name))
		if !ok || entry.FileInfo().IsDir() {
			continue
		}
		if err := validateBackupArchiveEntry(entry); err != nil {
			return err
		}
		source, err := entry.Open()
		if err != nil {
			return err
		}
		err = take.write(relative, func(output io.Writer) error {
			_, err := io.Copy(output, contextReader{ctx: ctx, source: source})
			return err
		})
		source.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// fromSnapshot stages the area as a snapshot holds it, each file checked
// against the SHA-256 its list gives.
func (take *serviceFilesTake) fromSnapshot(source scheduledBackupSnapshotSource) error {
	if take == nil {
		return nil
	}
	key := source.key
	for _, file := range source.manifest.Files {
		relative, ok := take.within(file.Path)
		if !ok {
			continue
		}
		content, err := key.reader(source.store, scheduledBackupBlobStorePath(source.root, key.blobName(file.SHA256)))
		if err != nil {
			return errors.Join(errors.New("the snapshot's content for "+file.Path+" is missing"), err)
		}
		path := filepath.Join(take.staged, filepath.FromSlash(relative))
		err = errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), restoreScheduledBackupFile(content, path, file))
		content.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// within is a backup's path within the area, false for one outside it.
func (take *serviceFilesTake) within(path string) (string, bool) {
	relative, ok := strings.CutPrefix(path, take.place+"/")
	if !ok || relative == "" || !scheduledBackupEntryPathValid(path) {
		return "", false
	}
	return relative, true
}

// write stages one file of the area.
func (take *serviceFilesTake) write(relative string, copy func(io.Writer) error) error {
	path := filepath.Join(take.staged, filepath.FromSlash(relative))
	if !pathWithin(take.staged, path) {
		return errors.New("backup contains an invalid path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(copy(output), output.Sync(), output.Close())
}
