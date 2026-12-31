package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	gopath "path"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// walkScheduledBackupFiles calls keep for every file of the data folder a
// snapshot, or the replica, keeps, by its place in the folder.
func walkScheduledBackupFiles(ctx context.Context, app core.App, dataRoot string, keep func(path, relative string, entry fs.DirEntry) error) error {
	return dataFolderWalk{leavesOut: dataFolderLeftOut, keep: keep}.carryingImportFiles(app).walk(ctx, dataRoot)
}

// countScheduledBackupFiles is how many files, and bytes, a snapshot of the
// data folder goes through, for its progress; a file it can't read counts
// as the run finds it.
func countScheduledBackupFiles(ctx context.Context, app core.App, dataRoot string) (int64, int) {
	var bytes int64
	files := 0
	_ = walkScheduledBackupFiles(ctx, app, dataRoot, func(_, _ string, entry fs.DirEntry) error {
		if info, err := entry.Info(); err == nil {
			bytes += info.Size()
			files++
		}
		return nil
	})
	return bytes, files
}

// scheduledBackupFiles are the files a snapshot being written names, each by
// its content, which is copied where the store lacks it.
type scheduledBackupFiles struct {
	app   core.App
	store scheduledBackupStore
	root  string
	key   *scheduledBackupKey
	// seen is the run's mark on the hashes of the files it found.
	seen     int64
	progress *backupProgress
	found    scheduledBackupFilesFound
	added    int64
	// held is an error where a content just copied isn't at the place, nor the
	// snapshot it is for (scheduled_backup_place_went.go).
	held func(path string) error
}

// keep names a file of the data folder. One whose size and time are as last
// seen keeps the hash read then. The run's progress counts it as it is found
// already there or copied.
func (files *scheduledBackupFiles) keep(path, relativeKey string, entry fs.DirEntry) error {
	info, err := entry.Info()
	if errors.Is(err, fs.ErrNotExist) {
		err = errors.Join(errScheduledBackupFileGone, err)
	}
	digest, copied := "", int64(0)
	if err == nil {
		digest, copied, err = keepScheduledBackupFile(files.app, files.store, files.root, path, relativeKey, info, files.key, files.seen, files.progress)
	}
	// A file deleted while the run goes through the folder (2026-11-22: one
	// deleted midway failed the whole backup) is left out, and the run
	// counts it (lastRun.filesSkipped).
	if errors.Is(err, errScheduledBackupFileGone) {
		files.progress.skipped(0)
	}
	if err == nil && copied > 0 {
		err = files.held(scheduledBackupBlobStorePath(files.root, files.key.blobName(digest)))
	}
	if err != nil {
		return err
	}
	files.added += copied
	files.progress.sent(copied)
	kept := scheduledBackupEntry{Path: relativeKey, SHA256: digest, Bytes: info.Size()}
	if files.key != nil {
		kept.Blob = files.key.blobName(digest)
	}
	return files.found.add(kept)
}

// forgetGone takes files gone from the data folder off the hash list.
func (files *scheduledBackupFiles) forgetGone() error {
	_, err := files.app.DB().NewQuery(`DELETE FROM {{leafen_scheduled_backup_file_hashes}} WHERE [[seen_at]] < {:seen}`).
		Bind(dbx.Params{"seen": files.seen}).Execute()
	return err
}

func keepScheduledBackupFile(app core.App, store scheduledBackupStore, root, path, relativeKey string, info fs.FileInfo,
	key *scheduledBackupKey, seen int64, progress *backupProgress) (string, int64, error) {
	known := struct {
		Bytes      int64  `db:"bytes"`
		ModifiedNS int64  `db:"modified_ns"`
		SHA256     string `db:"sha256"`
	}{}
	err := app.DB().NewQuery(`SELECT [[bytes]], [[modified_ns]], [[sha256]] FROM {{leafen_scheduled_backup_file_hashes}}
		WHERE [[path]] = {:path}`).Bind(dbx.Params{"path": relativeKey}).One(&known)
	digest := ""
	if err == nil && known.Bytes == info.Size() && known.ModifiedNS == info.ModTime().UnixNano() && sha256Pattern.MatchString(known.SHA256) {
		digest = known.SHA256
	}
	var copied int64
	if digest != "" && scheduledBackupBlobExists(store, root, digest, info.Size(), key) {
		// Already there: the whole file is done at once.
		progress.done(info.Size(), 1)
	} else {
		// Reading the file for its hash also copies it, so a file that
		// changes meanwhile is named by what was copied; its bytes count as
		// they are read.
		digest, copied, err = copyScheduledBackupBlob(store, root, path, key, progress.reader)
		if err != nil {
			return "", 0, err
		}
		progress.done(0, 1)
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_scheduled_backup_file_hashes}} ([[path]], [[bytes]], [[modified_ns]], [[sha256]], [[seen_at]])
		VALUES ({:path}, {:bytes}, {:modified}, {:sha256}, {:seen})
		ON CONFLICT ([[path]]) DO UPDATE SET [[bytes]] = excluded.[[bytes]], [[modified_ns]] = excluded.[[modified_ns]],
			[[sha256]] = excluded.[[sha256]], [[seen_at]] = excluded.[[seen_at]]
	`).Bind(dbx.Params{"path": relativeKey, "bytes": info.Size(), "modified": info.ModTime().UnixNano(), "sha256": digest, "seen": seen}).Execute()
	return digest, copied, err
}

// scheduledBackupBlobExists is whether the store holds a content, whole.
func scheduledBackupBlobExists(store scheduledBackupStore, root, digest string, size int64, key *scheduledBackupKey) bool {
	entry, err := store.Stat(scheduledBackupBlobStorePath(root, key.blobName(digest)))
	return err == nil && scheduledBackupContentWhole(entry, size, key)
}

// scheduledBackupContentWhole is whether what lies where a content goes is a
// file as long as one of size bytes is there: one cut short — by a disk that
// went, a power that failed — isn't the content, sealed or not.
func scheduledBackupContentWhole(entry scheduledBackupStoreEntry, size int64, key *scheduledBackupKey) bool {
	length := entry.Size
	if key != nil {
		length = sealedPlainSize(length)
	}
	return !entry.Dir && length == size
}

// errScheduledBackupFileGone is a file of the data folder deleted before it
// could be read.
var errScheduledBackupFileGone = errors.New("the file was deleted before it was read")

// copyScheduledBackupBlob copies a file into the contents, named by its
// SHA-256 once whole; a content already there stays as it is. The file is
// read through what through makes of it: a backup's count of what was read,
// the replica's stop once its time is up.
func copyScheduledBackupBlob(store scheduledBackupStore, root, path string, key *scheduledBackupKey, through func(io.Reader) io.Reader) (string, int64, error) {
	source, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", 0, errors.Join(errScheduledBackupFileGone, err)
	}
	if err != nil {
		return "", 0, err
	}
	defer source.Close()
	return copyScheduledBackupBlobFrom(store, root, through(source), key)
}

// copyScheduledBackupBlobFrom copies what source reads into the contents,
// named by its SHA-256 once whole, as copyScheduledBackupBlob does a file.
func copyScheduledBackupBlobFrom(store scheduledBackupStore, root string, source io.Reader, key *scheduledBackupKey) (string, int64, error) {
	incoming := scheduledBackupStoreJoin(root, scheduledBackupBlobsName, "sha256")
	if err := store.MakeDir(incoming); err != nil {
		return "", 0, err
	}
	temporary := scheduledBackupStoreJoin(incoming, scheduledBackupIncomingPrefix+security.RandomString(16))
	output, err := store.Create(temporary)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = store.RemoveAll(temporary) }()
	sealed, err := key.writer(output)
	if err != nil {
		return "", 0, errors.Join(err, output.Close())
	}
	hash := sha256.New()
	bytes, copyErr := io.Copy(io.MultiWriter(sealed, hash), source)
	if err := errors.Join(copyErr, sealed.Close(), output.Close()); err != nil {
		return "", 0, err
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if scheduledBackupBlobExists(store, root, digest, bytes, key) {
		return digest, 0, nil
	}
	target := scheduledBackupBlobStorePath(root, key.blobName(digest))
	if err := store.MakeDir(gopath.Dir(target)); err != nil {
		return "", 0, err
	}
	err = store.Rename(temporary, target)
	if errors.Is(err, fs.ErrExist) && !scheduledBackupBlobExists(store, root, digest, bytes, key) {
		// A content there that doesn't match, as one cut short, gives way.
		if err = store.RemoveAll(target); err == nil {
			err = store.Rename(temporary, target)
		}
	}
	// The place has more than one writer: a backup run and the replica's
	// files send the same contents, all at once on a server's first start.
	// The same content put there by the other since it was looked for is
	// this one, there already.
	if errors.Is(err, fs.ErrExist) && scheduledBackupBlobExists(store, root, digest, bytes, key) {
		return digest, 0, nil
	}
	if err != nil {
		return "", 0, err
	}
	return digest, bytes, store.Sync(gopath.Dir(target))
}
