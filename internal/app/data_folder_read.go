package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/storedfiles"
)

// Reading the data folder for a backup — a backup file
// (backup_archive_pack.go) or a folder snapshot (scheduled_backup_snapshot.go)
// — while the server goes on working in it and, for the command line's, in
// another process than the server's. The order it reads in makes the records
// in the backup and the files they point to fit:
//
//  1. the large-file folder, which takes as long as its files are large, and
//     at once again for what came meanwhile, which takes a moment;
//  2. the files of the imports under way (import_files_carried.go), a few,
//     which go as their imports end;
//  3. each SQLite file, copied as it is at one moment, the documents' last;
//  4. the large-file folder once more, for what came since;
//  5. the rest of the data folder, the imports' files that came since too.
//
// A stored file is written before the record that points to it, whole under
// its own name, and never changes under that name; it goes after its record
// or a moment before. So a file put in before the records are copied is there
// for one read or another, and one deleted while the backup runs was read
// before the records were copied, or had gone with its record by then. With
// the records read first, a file deleted before its turn left its record in
// the backup without its bytes. What the order leaves: a file put in after
// the second read and deleted for good before the third, its record copied
// between the two.
//
// So a file that was listed and is gone when its turn comes is passed over:
// no record the backup holds points to it. Any other file that can't be read
// stops the backup, which says which one and why — and so does a folder whose
// files went with the disk they were on, before the backup or while it ran
// (stored_files_away.go).

// readDataFolder reads app's data folder, at root, for a backup: walk says what
// it holds and keeps each file, once, and records keeps the SQLite files. A
// file gone before its turn is errScheduledBackupFileGone from walk's keep.
// The stored files' clean-up waits all the while (stored_files_backup_lease.go).
func readDataFolder(ctx context.Context, app core.App, root string, walk dataFolderWalk, records func() error) error {
	leave, err := holdStoredFilesReadLease(ctx, root)
	if err != nil {
		return err
	}
	defer leave()
	// A service halfway through its restore isn't backed up so (service_restored_halfway.go).
	if err := requireServicesWhole(app); err != nil {
		return err
	}
	if err := requireStoredFiles(ctx, app); err != nil {
		return err
	}
	// The files kept, by the SHA-256 of their place in the data folder: a
	// folder of many files has long places, a third of which this takes.
	held, keep := map[[sha256.Size]byte]struct{}{}, walk.keep
	walk.keep = func(path, name string, entry fs.DirEntry) error {
		place := sha256.Sum256([]byte(name))
		if _, kept := held[place]; kept {
			return nil
		}
		err := keep(path, name, entry)
		if errors.Is(err, errScheduledBackupFileGone) {
			return nil
		}
		if err == nil {
			held[place] = struct{}{}
		}
		return err
	}
	for range 2 {
		if err := walk.walkTop(ctx, root, storedfiles.Folder); err != nil {
			return err
		}
	}
	if err := walkImportFiles(ctx, app, root, walk); err != nil {
		return err
	}
	if err := records(); err != nil {
		return err
	}
	if err := walk.walkTop(ctx, root, storedfiles.Folder); err != nil {
		return err
	}
	leavesOut := walk.leavesOut
	walk.leavesOut = func(top string) bool { return top == storedfiles.Folder || leavesOut(top) }
	if err := walk.carryingImportFiles(app).walk(ctx, root); err != nil {
		return err
	}
	return requireStoredFiles(ctx, app)
}
