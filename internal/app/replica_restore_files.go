package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// The files of a replica put back into a data folder being put together: each
// the list names, checked against its SHA-256. Whether the place holds them is
// looked at first, a folder of contents at a time, so a restore that has to
// stop for what is lacking stops before it has read them all; what turns out
// damaged as it is read is told at the end. Where the list lost a piece
// (replicaFilePiecesWhole), or a database goes back only so far, the databases put together say which files
// there are besides those the list names: one whose content they know is put
// back like the others, and the rest are lacking.

// replicaFilesRestoring is one such putting back.
type replicaFilesRestoring struct {
	store scheduledBackupStore
	root  string
	key   *scheduledBackupKey
	// spool is where a long list is gathered, and target the data folder being
	// put together.
	spool, target string
	progress      *backupProgress
	// without has the restore go on without what is lacking.
	without bool
	lacks   *replicaLacks

	beside []scheduledBackupEntry
	left   map[string]bool
}

// run puts the files back, and answers how many and their bytes.
func (restoring *replicaFilesRestoring) run(ctx context.Context) (int, int64, error) {
	listed, err := gatherReplicaFiles(restoring.store, restoring.root, restoring.key, restoring.spool)
	if err != nil {
		return 0, 0, err
	}
	defer listed.drop()
	// A replica with no list at all lost all of it, or was never whole.
	restoring.lacks.gap = listed.gap || listed.piece == 0
	// The databases' last changes are there before the files put in with them,
	// and as a replica starts, long before.
	if err := restoring.askRecords(ctx, listed); err != nil {
		return 0, 0, fmt.Errorf("finding the files the replica's list doesn't name: %w", err)
	}
	restoring.left = map[string]bool{}
	// Gone through once to look, once to count and once to put back.
	each := func(file func(scheduledBackupEntry) error) error {
		if err := listed.each(func(entry scheduledBackupEntry) error {
			// A service's file a server sent as a file before its service's
			// file had a replica of its own is none of the set's.
			if replicaServiceFile(entry.Path) || restoring.left[entry.Path] {
				return nil
			}
			return file(entry)
		}); err != nil {
			return err
		}
		for _, entry := range restoring.beside {
			if !restoring.left[entry.Path] {
				if err := file(entry); err != nil {
					return err
				}
			}
		}
		return nil
	}
	absent, err := restoring.absent(ctx, each)
	if err != nil {
		return 0, 0, err
	}
	restoring.leave(absent)
	if restoring.lacks.any() && !restoring.without {
		return 0, 0, errReplicaLacks{restoring.lacks}
	}
	files, bytes := 0, int64(0)
	if err := each(func(entry scheduledBackupEntry) error {
		files, bytes = files+1, bytes+entry.Bytes
		return nil
	}); err != nil {
		return 0, 0, err
	}
	restoring.progress.step(backupProgressStepFiles, bytes, files)
	stored, unread := restoredStoredFiles(restoring.target), []scheduledBackupEntry{}
	defer stored.close()
	put := func(entry scheduledBackupEntry) error {
		err := restoring.put(stored, entry)
		if errors.Is(err, errReplicaContentUnread) {
			unread = append(unread, entry)
			return nil
		}
		return err
	}
	if err := each(put); err != nil {
		return 0, 0, err
	}
	if len(unread) > 0 {
		if err := restoring.wait(ctx); err != nil {
			return 0, 0, err
		}
		again := unread
		unread = nil
		for _, entry := range again {
			if err := put(entry); err != nil {
				return 0, 0, err
			}
		}
		if err := restoring.here(); err != nil {
			return 0, 0, err
		}
		restoring.leave(unread)
		for _, entry := range unread {
			files, bytes = files-1, bytes-entry.Bytes
		}
		if restoring.lacks.any() && !restoring.without {
			return 0, 0, errReplicaLacks{restoring.lacks}
		}
	}
	if restoring.lacks.gap {
		if err := each(func(entry scheduledBackupEntry) error { return restoring.putAttributes(stored, entry.Path) }); err != nil {
			return 0, 0, err
		}
	}
	if err := stored.finish(); err != nil {
		return 0, 0, err
	}
	return files, bytes, nil
}

// putAttributes makes anew what the file store keeps beside a stored file that
// a gap in the list left without it (attributesByBytes).
func (restoring *replicaFilesRestoring) putAttributes(stored *restoredFiles, path string) error {
	if !strings.HasPrefix(path, storedfiles.Folder+"/") {
		return nil
	}
	attributes, err := attributesByBytes(filepath.Join(restoring.target, filepath.FromSlash(path)))
	if err != nil || attributes == nil {
		return err
	}
	return stored.putInDataFolder(restoring.target, path+storedFileAttributesSuffix, int64(len(attributes)), func(beside string) error {
		return os.WriteFile(beside, attributes, 0o600)
	})
}

// attributesByBytes is what the file store keeps beside a stored file, nil for
// one that has it: the file's kind, as its bytes say. Without it the store
// gives out a picture or a PDF only to save. A kind the bytes don't tell, a
// page or a drawing with a script in it among them, stays one to save.
func attributesByBytes(path string) ([]byte, error) {
	if strings.HasSuffix(path, storedFileAttributesSuffix) {
		return nil, nil
	}
	if _, err := os.Lstat(path + storedFileAttributesSuffix); !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	head := make([]byte, 512)
	read, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	return json.Marshal(map[string]any{"user.content_type": http.DetectContentType(head[:read]), "user.metadata": map[string]string{}})
}

// leave has files be lacking.
func (restoring *replicaFilesRestoring) leave(files []scheduledBackupEntry) {
	for _, file := range files {
		restoring.left[file.Path] = true
		restoring.lacks.lack(file.Path)
	}
}

// here is an error unless the place shows a replica still: one that went for a
// moment shows nothing, and lacks nothing for that.
func (restoring *replicaFilesRestoring) here() error {
	owner, err := readReplicaOwner(restoring.store)
	if err == nil && owner == nil {
		return errReplicaMissing
	}
	return err
}

// wait is the while before what wasn't there is asked for again.
func (restoring *replicaFilesRestoring) wait(ctx context.Context) error {
	if err := restoring.here(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(replicaContentAskAgain):
	}
	return restoring.here()
}

// put writes one file in its place, checked; errReplicaContentUnread is a
// content that isn't at the place, or isn't what the list says.
func (restoring *replicaFilesRestoring) put(stored *restoredFiles, entry scheduledBackupEntry) error {
	content, err := restoring.key.reader(restoring.store, scheduledBackupBlobStorePath(restoring.root, restoring.key.blobName(entry.SHA256)))
	if damagedBackup(err) {
		return fmt.Errorf("%w: %w", errReplicaContentUnread, err)
	} else if err != nil {
		return backupContentUnopened("the replica's content for "+entry.Path, err)
	}
	defer content.Close()
	if err := stored.putInDataFolder(restoring.target, entry.Path, entry.Bytes, func(path string) error {
		err := restoreScheduledBackupFile(restoring.progress.reader(content), path, entry)
		if damagedBackup(err) {
			return errors.Join(fmt.Errorf("%w: %w", errReplicaContentUnread, err), os.Remove(path))
		}
		return err
	}); err != nil {
		return err
	}
	restoring.progress.done(0, 1)
	return nil
}

// absent are the files whose contents the place's listings don't show whole,
// each asked for itself, twice.
func (restoring *replicaFilesRestoring) absent(ctx context.Context, each func(func(scheduledBackupEntry) error) error) ([]scheduledBackupEntry, error) {
	names := recordsInOrder[replicaContentNamed]{}
	defer names.drop()
	if err := each(func(entry scheduledBackupEntry) error {
		name, ok := backupContentNameOf(restoring.key.blobName(entry.SHA256))
		if !ok {
			return nil
		}
		return names.gather(replicaContentNamed{name, entry}, replicaFilesListedHeld, restoring.spool, "replica-contents")
	}); err != nil {
		return nil, err
	}
	read, err := names.readInOrder()
	if err != nil {
		return nil, err
	}
	look := &replicaFileSync{store: restoring.store, root: restoring.root, key: restoring.key, guard: func(context.Context) error { return restoring.here() }}
	found := &replicaCompareFound{}
	for folder := range replicaContentFolders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := look.compareFolder(ctx, byte(folder), read, found); err != nil {
			return nil, err
		}
	}
	absent := found.lacking
	for asked := 0; len(absent) > 0; asked++ {
		still := []scheduledBackupEntry{}
		for _, entry := range absent {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if held, err := restoring.holds(look, entry); err != nil {
				return nil, err
			} else if !held {
				still = append(still, entry)
			}
		}
		if absent = still; asked > 0 {
			return absent, restoring.here()
		}
		if len(absent) > 0 {
			if err := restoring.wait(ctx); err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

// holds is whether the place holds a file's content: there and as long as it
// is, or, of another length as its place tells it, the same once it is read.
func (restoring *replicaFilesRestoring) holds(look *replicaFileSync, entry scheduledBackupEntry) (bool, error) {
	if whole, err := look.contentThere(entry); err != nil || whole {
		return whole, err
	}
	content, err := restoring.key.reader(restoring.store, scheduledBackupBlobStorePath(restoring.root, restoring.key.blobName(entry.SHA256)))
	if errors.Is(err, fs.ErrNotExist) || damagedBackup(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	defer content.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, content); damagedBackup(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return hex.EncodeToString(hash.Sum(nil)) == entry.SHA256, nil
}

// askRecords finds the files the databases put together name and the list
// doesn't: those whose contents they know, which may be at the place still,
// and those that are lacking.
func (restoring *replicaFilesRestoring) askRecords(ctx context.Context, listed *replicaFilesListed) error {
	named := map[replicaFileMark]struct{}{}
	if err := listed.each(func(entry scheduledBackupEntry) error {
		named[replicaFileMarkOf(entry.Path)] = struct{}{}
		return nil
	}); err != nil {
		return err
	}
	kept := func(folder string) func(datafiles.KeptFile) error {
		return func(file datafiles.KeptFile) error {
			path := folder + "/" + file.Key
			if _, listed := named[replicaFileMarkOf(path)]; listed {
				return nil
			}
			if _, known := backupContentNameOf(file.SHA256); !known {
				restoring.lacks.lack(path)
				return nil
			}
			restoring.beside = append(restoring.beside, scheduledBackupEntry{Path: path, SHA256: file.SHA256, Bytes: file.Bytes})
			return nil
		}
	}
	if err := datafiles.OpenAt(restoring.target, datafiles.File{Name: datafiles.DocumentsFile}, func(db *sql.DB) error {
		folder, err := documentsFilesFolder(ctx, db)
		if err != nil {
			return err
		}
		return errors.Join(
			datafiles.QueryKept(`SELECT id || '/' || blob, size, sha256 FROM leafen_files WHERE blob <> ''`)(ctx, db, kept(folder)),
			datafiles.QueryKept(`SELECT DISTINCT '`+appPackageFileStorePrefix+`' || sha256, size, sha256 FROM leafen_app_package_files
				WHERE COALESCE(length(data), 0) < size`)(ctx, db, kept(storedfiles.Folder)),
			// A person's picture, by its record alone.
			datafiles.QueryKept(`SELECT c.id || '/' || u.id || '/' || u.avatar, 0, '' FROM users u JOIN _collections c ON c.name = 'users'
				WHERE u.avatar <> ''`)(ctx, db, kept(storedfiles.Folder)))
	}); err != nil {
		return err
	}
	for _, area := range storedfiles.Areas() {
		file, found := datafiles.Lookup(area.Service())
		if !found || file.Kept == nil {
			continue
		}
		if err := datafiles.OpenAt(restoring.target, file, func(db *sql.DB) error { return file.Kept(ctx, db, kept(area.Place())) }); err != nil {
			return err
		}
	}
	return nil
}
