package app

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"
)

// restoreScheduledBackupSnapshot puts a folder snapshot, opened with its
// list checked (openRestoreFolderOrNothing), in a fresh data folder's place:
// the database unpacked, and every file it names from the contents beside
// it, each checked against its SHA-256. A SHA-256 given is the one its list
// file (snapshot.json, or snapshot.json.sealed) must have; a sealed snapshot
// opens with the password it was made under. It is given up once ctx ends.
func restoreScheduledBackupSnapshot(ctx context.Context, pb *pocketbase.PocketBase, snapshot string, source scheduledBackupSnapshotSource) (restoreReceipt, error) {
	if err := requireFreshRestoreTarget(pb); err != nil {
		return restoreReceipt{}, err
	}
	source.store = storeReadUntil{scheduledBackupStore: source.store, ctx: ctx}
	source.progress = backupProgressFrom(ctx)
	var bytes int64
	dataRoot, err := restoreDataRoot(ctx, pb, &restoreEpochMarker{Backup: filepath.Base(snapshot), Made: source.manifest.CreatedAt}, func(extractedRoot string) error {
		var err error
		if bytes, err = source.assemble(extractedRoot); err != nil {
			return restoreStoppedSaid(err, restoreDamagedMessage)
		}
		// It starts knowing it is the backup it was restored from
		// (restored_last_backup.go).
		return noteRestoredBackup(filepath.Join(extractedRoot, dataDatabaseFile), source, filepath.Base(snapshot))
	})
	if err != nil {
		return restoreReceipt{}, err
	}
	return restoreReceipt{Status: "restored", Path: dataRoot, Bytes: bytes, SHA256: source.manifestSHA256}, nil
}

// scheduledBackupSnapshotSource is a snapshot opened to restore: the store
// it is in, its place there and the backup root's its contents and keys sit
// in, the key a sealed one opens with, and its checked list. Of the files the
// list names only how many there are and how much they hold is kept: half a
// million files make a hundred megabytes of them, which a small server
// doesn't hold, so they are read from the list again as they are put back
// (eachFile).
type scheduledBackupSnapshotSource struct {
	store          scheduledBackupStore
	snapshot       string
	root           string
	key            *scheduledBackupKey
	manifest       scheduledBackupManifest
	manifestSHA256 string
	files          int
	filesBytes     int64
	// What a restore asked for in the app shows of its progress, if any.
	progress *backupProgress
	// The server a restore in Settings brings it back to, as its
	// snapshots name it (scheduled_backup_writer.go); none elsewhere.
	writers scheduledBackupWriters
	// requestedBy is the administrator who asked for it there.
	requestedBy string
	// firstSetup is how one made in a server's first setup was asked for
	// (setupRestoreInput), where there is no administrator to name.
	firstSetup string
}

// openScheduledBackupSnapshot opens a snapshot folder on the server's own
// file system, its contents and keys two folders up (in "Leafen backups"
// where the server wrote it).
func openScheduledBackupSnapshot(snapshot, expectedSHA256 string, secret scheduledBackupSecret) (scheduledBackupSnapshotSource, error) {
	store := newAnsweringBackupFolder(nil, newFolderBackupStore(filepath.Dir(filepath.Dir(snapshot))))
	relative := scheduledBackupStoreJoin(filepath.Base(filepath.Dir(snapshot)), filepath.Base(snapshot))
	return openScheduledBackupSnapshotWith(store, "", relative, expectedSHA256, secret)
}

// openScheduledBackupSnapshotIn reads a snapshot's list with a password.
func openScheduledBackupSnapshotIn(store scheduledBackupStore, root, snapshot, expectedSHA256, password string) (scheduledBackupSnapshotSource, error) {
	return openScheduledBackupSnapshotWith(store, root, snapshot, expectedSHA256, passwordBackupSecret(password))
}

// errScheduledBackupSealed is a sealed snapshot or replica given nothing to
// open it with.
var errScheduledBackupSealed = errors.New("the backup is encrypted: give its recovery code in " + scheduledBackupRecoveryCodeEnv +
	" or --recovery-code-file, or its password in " + scheduledBackupPasswordEnv + " or --password-file")

// openScheduledBackupSnapshotWith reads a snapshot's list: the plain one, or
// the sealed one with whichever key the secret opens it was made under. A
// place with neither is no snapshot, and asks for no secret. The files it
// names are counted as they are read (scheduled_backup_manifest_read.go).
func openScheduledBackupSnapshotWith(store scheduledBackupStore, root, snapshot, expectedSHA256 string, secret scheduledBackupSecret) (scheduledBackupSnapshotSource, error) {
	source := scheduledBackupSnapshotSource{store: store, snapshot: snapshot, root: root}
	counted := func(entry scheduledBackupEntry) error {
		source.files, source.filesBytes = source.files+1, source.filesBytes+entry.Bytes
		return nil
	}
	manifest, digest, err := readScheduledBackupManifestAt(store, scheduledBackupStoreJoin(snapshot, scheduledBackupManifestName), nil, counted)
	if errors.Is(err, fs.ErrNotExist) {
		if _, sealedErr := store.Stat(scheduledBackupStoreJoin(snapshot, scheduledBackupManifestName+".sealed")); errors.Is(sealedErr, fs.ErrNotExist) {
			return source, errScheduledBackupNotSnapshot
		}
		if secret.empty() {
			return source, errScheduledBackupSealed
		}
		keys, keysErr := scheduledBackupKeysIn(store, root, secret)
		if keysErr != nil {
			return source, keysErr
		}
		if len(keys) == 0 {
			return source, scheduledBackupNotOpened(store, root, secret)
		}
		// Each key names the list its own way: the one whose list is there
		// and opens sealed the snapshot. One under another key stops at its
		// head, before any of its files.
		var damaged error
		for _, key := range keys {
			source.files, source.filesBytes = 0, 0
			manifest, digest, err = readScheduledBackupManifestAt(store, scheduledBackupStoreJoin(snapshot, key.fileName(scheduledBackupManifestName)), key, counted)
			var unread scheduledBackupListUnread
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if errors.As(err, &unread) {
				return source, unread.error
			}
			if err == nil {
				source.key = key
				break
			}
			if errors.Is(err, errSealedFileDamaged) {
				damaged = fmt.Errorf("%w: %w", errBackupListDamaged, err)
			}
		}
		if source.key == nil && damaged != nil {
			return source, damaged
		}
		if source.key == nil {
			return source, scheduledBackupNotOpened(store, root, secret)
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return source, errScheduledBackupNotSnapshot
	}
	var unread scheduledBackupListUnread
	if errors.As(err, &unread) {
		err = unread.error
	}
	if err != nil {
		return source, err
	}
	source.manifestSHA256 = digest
	if expectedSHA256 != "" && expectedSHA256 != source.manifestSHA256 {
		return source, errors.New("snapshot SHA-256 receipt does not match")
	}
	source.manifest = manifest
	return source, nil
}

// assemble writes the snapshot's data folder into target: the database and
// each service's file unpacked, and every file from the contents, each
// checked as it is written. The disk has the stored files once it is done;
// for the rest it is waited for before the data goes in its place.
func (source scheduledBackupSnapshotSource) assemble(target string) (int64, error) {
	key, manifest, progress := source.key, source.manifest, source.progress
	total := manifest.Database.Bytes + source.filesBytes
	for _, service := range manifest.Services {
		total += service.Bytes
	}
	progress.step(backupProgressStepDatabase, total, source.files+len(manifest.Services)+1)
	packed, err := key.reader(source.store, scheduledBackupStoreJoin(source.snapshot, key.fileName(scheduledBackupDatabaseName)))
	if err != nil {
		return 0, err
	}
	defer packed.Close()
	unpacked, err := gzip.NewReader(packed)
	if err != nil {
		return 0, err
	}
	if err := restoreScheduledBackupFile(progress.reader(unpacked), filepath.Join(target, "data.db"), manifest.Database); err != nil {
		return 0, err
	}
	progress.done(0, 1)
	bytes := manifest.Database.Bytes
	for _, service := range manifest.Services {
		if err := source.unpackService(service, filepath.Join(target, service.Path)); err != nil {
			return 0, err
		}
		progress.done(0, 1)
		bytes += service.Bytes
	}
	progress.step(backupProgressStepFiles, 0, 0)
	stored := restoredStoredFiles(target)
	defer stored.close()
	err = source.eachFile(func(file scheduledBackupEntry) error {
		// What its list doesn't name as a service's file is none of the
		// set's (scheduled_backup_snapshot_services.go).
		if serviceDataFileEntry(strings.SplitN(file.Path, "/", 2)[0]) {
			progress.done(0, 1)
			return nil
		}
		err := source.putFile(stored, target, file)
		if importFilePath(file.Path) && damagedBackup(err) {
			progress.done(0, 1)
			return nil
		}
		if err != nil {
			return err
		}
		progress.done(0, 1)
		bytes += file.Bytes
		return nil
	})
	if err == nil {
		err = stored.finish()
	}
	if err != nil {
		return 0, err
	}
	return bytes, nil
}

// putFile puts one file of the snapshot in its place, checked; one that
// isn't as the list says isn't left there.
func (source scheduledBackupSnapshotSource) putFile(stored *restoredFiles, target string, file scheduledBackupEntry) error {
	content, err := source.key.reader(source.store, scheduledBackupBlobStorePath(source.root, source.key.blobName(file.SHA256)))
	if err != nil {
		return backupContentUnopened("the snapshot's content for "+file.Path, err)
	}
	defer content.Close()
	return stored.putInDataFolder(target, file.Path, file.Bytes, func(path string) error {
		err := restoreScheduledBackupFile(source.progress.reader(content), path, file)
		if damagedBackup(err) {
			_ = os.Remove(path)
		}
		return err
	})
}

// errBackupListChanged is a snapshot's list that, read again to put its files
// back, isn't the one it was opened by.
var errBackupListChanged = fmt.Errorf("%w: it changed at its place while the backup was put back", errBackupListDamaged)

// eachFile hands over each file the snapshot's list names, read again from
// its place a file at a time. It is the list opened, by its SHA-256 as kept
// and its count, or the files handed over were none of the snapshot's: what
// was put back from them goes with the restore that fails.
func (source scheduledBackupSnapshotSource) eachFile(file func(scheduledBackupEntry) error) error {
	handed := 0
	// What stopped a file is its own, not the list's.
	var stopped error
	_, digest, err := readScheduledBackupManifestAt(source.store, scheduledBackupStoreJoin(source.snapshot, source.key.fileName(scheduledBackupManifestName)),
		source.key, func(entry scheduledBackupEntry) error {
			handed++
			stopped = file(entry)
			return stopped
		})
	if stopped != nil {
		return stopped
	}
	var unread scheduledBackupListUnread
	if errors.As(err, &unread) {
		return unread.error
	}
	if err != nil {
		return err
	}
	if digest != source.manifestSHA256 || handed != source.files {
		return errBackupListChanged
	}
	return nil
}

// restoreScheduledBackupFile writes a file of a backup being put together,
// checked against its SHA-256. It doesn't wait for the disk, which its caller
// does before anything goes by the file: restoredFiles, for many together,
// syncRestoredTree or syncPath.
func restoreScheduledBackupFile(source io.Reader, target string, entry scheduledBackupEntry) error {
	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(output, hash), pacedRestoredFile(source, target))
	if err := errors.Join(copyErr, output.Close()); err != nil {
		return err
	}
	if written != entry.Bytes || hex.EncodeToString(hash.Sum(nil)) != entry.SHA256 {
		return errors.New("the snapshot's " + entry.Path + " does not match its SHA-256")
	}
	return nil
}
