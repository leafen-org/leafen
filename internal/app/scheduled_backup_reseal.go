package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// This server's snapshots a place holds unsealed though the backups there
// now have a key: ones made before a recovery code or a password was first
// given, and the first snapshot a server before 0.7.0 often wrote unsealed
// although the save that turned backups on gave a password. Each sealed
// backup seals the ones
// it keeps in place, with the key it sealed its own snapshot with, before its
// prune, and its last run says how many. It seals rather than removes them:
// no sealed snapshot of the same moment exists, so removing one would lose
// that moment. Their unsealed contents go with the prune that follows, as no
// kept snapshot names them any more.

// sealEarlierScheduledBackups seals the unsealed snapshots among the newest
// keep, and answers how many it sealed. One it can't seal stays as it was,
// readable as before, and the next backup tries it again.
func sealEarlierScheduledBackups(ctx context.Context, app core.App, store scheduledBackupStore, root string, keep int,
	key *scheduledBackupKey, ownership scheduledBackupOwnership, now time.Time) int {
	all, err := wholeScheduledBackupSnapshots(store, root, now)
	if err != nil {
		app.Logger().Warn("scheduled backup: earlier unencrypted backups are encrypted with the next backup", "error", err)
		return 0
	}
	// Only this server's: another server's stay as it wrote them, readable
	// by it (scheduled_backup_writer.go).
	names := scheduledBackupSnapshotsOf(store, root, all, ownership, false).own
	sealed := 0
	for _, name := range names[max(len(names)-keep, 0):] {
		if ctx.Err() != nil {
			break
		}
		done, err := sealScheduledBackupSnapshot(app.DataDir(), store, root, scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName, name), key)
		if err != nil {
			app.Logger().Warn("scheduled backup: an earlier unencrypted backup is encrypted with the next backup",
				"snapshot", name, "error", err)
			continue
		}
		if done {
			sealed++
		}
	}
	return sealed
}

// sealScheduledBackupSnapshot seals one snapshot in place if it is unsealed:
// the contents it names first, then its database, then its list, and only
// then are its unsealed list and database removed — a stop midway leaves it
// readable as before, and the next backup finishes it. The files its list
// names are kept beside the data meanwhile, so the list is read at once,
// however long sealing the contents takes, and never held whole.
func sealScheduledBackupSnapshot(dataDir string, store scheduledBackupStore, root, snapshot string, key *scheduledBackupKey) (bool, error) {
	plainList := scheduledBackupStoreJoin(snapshot, scheduledBackupManifestName)
	plainDatabase := scheduledBackupStoreJoin(snapshot, scheduledBackupDatabaseName)
	sealedList := scheduledBackupStoreJoin(snapshot, key.fileName(scheduledBackupManifestName))
	sealedDatabase := scheduledBackupStoreJoin(snapshot, key.fileName(scheduledBackupDatabaseName))
	files := scheduledBackupFilesFound{dataDir: dataDir}
	defer files.drop()
	manifest, _, err := readScheduledBackupManifestAt(store, plainList, nil, func(file scheduledBackupEntry) error {
		file.Blob = key.blobName(file.SHA256)
		return files.add(file)
	})
	if errors.Is(err, fs.ErrNotExist) {
		// One stopped after its list was sealed: only its unsealed
		// database and services' files are left to go.
		if scheduledBackupStoreExists(store, plainDatabase) && scheduledBackupStoreExists(store, sealedList) &&
			scheduledBackupStoreExists(store, sealedDatabase) {
			return true, errors.Join(store.RemoveAll(plainDatabase), removePlainScheduledBackupServices(store, snapshot, key))
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := files.each(func(file scheduledBackupEntry) error {
		if scheduledBackupBlobExists(store, root, file.SHA256, file.Bytes, key) {
			return nil
		}
		return sealScheduledBackupContent(store, root, file, key)
	}); err != nil {
		return false, err
	}
	if err := sealScheduledBackupFile(store, plainDatabase, sealedDatabase, key); err != nil {
		return false, err
	}
	for _, service := range manifest.Services {
		packed := scheduledBackupServiceFile(service.Path)
		if err := sealScheduledBackupFile(store, scheduledBackupStoreJoin(snapshot, packed),
			scheduledBackupStoreJoin(snapshot, key.fileName(packed)), key); err != nil {
			return false, err
		}
	}
	// Over what an earlier try left there, as each of its files.
	if err := store.RemoveAll(sealedList); err != nil {
		return false, err
	}
	if _, err := writeScheduledBackupManifestAt(store, sealedList, key, manifest, files.each); err != nil {
		return false, errors.Join(err, store.RemoveAll(sealedList))
	}
	if err := store.Sync(snapshot); err != nil {
		return false, err
	}
	if err := store.RemoveAll(plainList); err != nil {
		return false, err
	}
	return true, errors.Join(store.RemoveAll(plainDatabase), removePlainScheduledBackupServices(store, snapshot, key), store.Sync(snapshot))
}

// removePlainScheduledBackupServices takes away a sealed snapshot's unsealed
// services' files, each once its sealed one is there.
func removePlainScheduledBackupServices(store scheduledBackupStore, snapshot string, key *scheduledBackupKey) error {
	entries, err := store.List(snapshot)
	if err != nil {
		return err
	}
	removals := []error{}
	for _, entry := range entries {
		name, packed := strings.CutSuffix(entry.Name, ".gz")
		if entry.Dir || !packed || !datafiles.ValidName(name) || entry.Name == scheduledBackupDatabaseName ||
			!scheduledBackupStoreExists(store, scheduledBackupStoreJoin(snapshot, key.fileName(entry.Name))) {
			continue
		}
		removals = append(removals, store.RemoveAll(scheduledBackupStoreJoin(snapshot, entry.Name)))
	}
	return errors.Join(removals...)
}

// sealScheduledBackupContent copies an unsealed content into the contents
// sealed, under the name the key gives it.
func sealScheduledBackupContent(store scheduledBackupStore, root string, file scheduledBackupEntry, key *scheduledBackupKey) error {
	source, err := store.Open(scheduledBackupBlobStorePath(root, file.SHA256))
	if err != nil {
		return err
	}
	defer source.Close()
	digest, _, err := copyScheduledBackupBlobFrom(store, root, source, key)
	if err == nil && digest != file.SHA256 {
		err = errors.New("the content for " + file.Path + " doesn't match the snapshot's list")
	}
	return err
}

// sealScheduledBackupFile writes from's content sealed as to, over what an
// earlier try left there.
func sealScheduledBackupFile(store scheduledBackupStore, from, to string, key *scheduledBackupKey) error {
	source, err := store.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	if err := store.RemoveAll(to); err != nil {
		return err
	}
	output, err := store.Create(to)
	if err != nil {
		return err
	}
	sealed, err := key.sealing(output)
	if err != nil {
		return errors.Join(err, output.Close())
	}
	_, copyErr := io.Copy(sealed, source)
	return errors.Join(copyErr, sealed.Close(), output.Close())
}
