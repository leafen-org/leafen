package app

import (
	"compress/gzip"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// A snapshot packs each service's file beside the documents' database, in
// its folder as "<name>.gz" — a copy at one moment, as data.db's — and names
// it in its list's services, with the service, the upgrade step it was at,
// and the copy's SHA-256 and size. A snapshot from before holds the documents
// alone: a service's file among its other files is none of the set's, and a
// restore leaves it out.

// scheduledBackupServiceEntry is a service's file a snapshot holds.
type scheduledBackupServiceEntry struct {
	Service string `json:"service"`
	Version int    `json:"version"`
	scheduledBackupEntry
}

// scheduledBackupServiceFile is the name a service's file is packed under.
func scheduledBackupServiceFile(name string) string { return name + ".gz" }

// writeScheduledBackupServices packs each service's file into a snapshot
// being written; a service that made no file yet has none in it.
func writeScheduledBackupServices(ctx context.Context, app core.App, store scheduledBackupStore, snapshot string,
	key *scheduledBackupKey) ([]scheduledBackupServiceEntry, error) {
	progress := backupProgressFrom(ctx)
	entries := []scheduledBackupServiceEntry{}
	err := datafiles.EachToCopy(func(file datafiles.File) (bool, error) {
		path := filepath.Join(app.DataDir(), file.Name)
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return false, nil
		} else if err != nil {
			return false, err
		}
		version, err := datafiles.VersionOf(ctx, file, path)
		if err != nil {
			return false, err
		}
		progress.step(backupProgressStepDatabase, 0, 0)
		entry, err := packScheduledBackupDataFile(ctx, app, store, scheduledBackupStoreJoin(snapshot, key.fileName(scheduledBackupServiceFile(file.Name))),
			key, file.Name, func(ctx context.Context, target string) error { return datafiles.Copy(ctx, path, target) })
		if err != nil {
			return false, err
		}
		progress.done(0, 1)
		entry.Path = file.Name
		entries = append(entries, scheduledBackupServiceEntry{Service: file.Service, Version: version, scheduledBackupEntry: entry})
		return true, nil
	})
	return entries, err
}

// countScheduledBackupDataFiles is how many SQLite files, and bytes, a
// snapshot packs, for its progress.
func countScheduledBackupDataFiles(dataDir string) (int64, int) {
	bytes, files := dataFileBytes(dataDir, datafiles.DocumentsFile), 1
	for _, file := range datafiles.Services() {
		if size := dataFileBytes(dataDir, file.Name); size > 0 {
			bytes, files = bytes+size, files+1
		}
	}
	return bytes, files
}

// dataFileBytes is the size of a file of the data set now, 0 for one not
// made yet.
func dataFileBytes(dataDir, name string) int64 {
	info, err := os.Stat(filepath.Join(dataDir, name))
	if err != nil {
		return 0
	}
	return info.Size()
}

// scheduledBackupPackedBytes is what a snapshot's packed files take: its
// database's and its services'.
func scheduledBackupPackedBytes(store scheduledBackupStore, snapshot string, key *scheduledBackupKey,
	services []scheduledBackupServiceEntry) (int64, error) {
	names := []string{scheduledBackupDatabaseName}
	for _, service := range services {
		names = append(names, scheduledBackupServiceFile(service.Path))
	}
	var bytes int64
	for _, name := range names {
		packed, err := store.Stat(scheduledBackupStoreJoin(snapshot, key.fileName(name)))
		if err != nil {
			return 0, err
		}
		bytes += packed.Size
	}
	return bytes, nil
}

// checkScheduledBackupServices refuses a list naming a service's file it
// couldn't hold, or one twice.
func checkScheduledBackupServices(services []scheduledBackupServiceEntry) error {
	names, owners := map[string]bool{}, map[string]bool{}
	for _, service := range services {
		if service.Service == "" || service.Service == datafiles.Documents || !datafiles.ValidName(service.Path) ||
			service.Path == datafiles.DocumentsFile || service.Version < 0 || service.Bytes < 0 ||
			!sha256Pattern.MatchString(service.SHA256) || names[service.Path] || owners[service.Service] {
			return errors.New("the snapshot names a service's file it can't hold")
		}
		names[service.Path], owners[service.Service] = true, true
	}
	return nil
}

// unpackService writes a service's file the snapshot holds into target, a
// path where nothing is yet, checked against its SHA-256.
func (source scheduledBackupSnapshotSource) unpackService(service scheduledBackupServiceEntry, target string) error {
	packed, err := source.key.reader(source.store, scheduledBackupStoreJoin(source.snapshot, source.key.fileName(scheduledBackupServiceFile(service.Path))))
	if err != nil {
		return errors.Join(errors.New("the snapshot's "+service.Path+" is missing"), err)
	}
	defer packed.Close()
	unpacked, err := gzip.NewReader(packed)
	if err != nil {
		return err
	}
	return restoreScheduledBackupFile(source.progress.reader(unpacked), target, service.scheduledBackupEntry)
}

// serviceEntry is the file a snapshot holds for a service, false for none.
func (manifest scheduledBackupManifest) serviceEntry(service string) (scheduledBackupServiceEntry, bool) {
	for _, entry := range manifest.Services {
		if entry.Service == service {
			return entry, true
		}
	}
	return scheduledBackupServiceEntry{}, false
}
