package app

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// Packing the data folder for a backup file: read in the order its records
// and files fit (readDataFolder), into one zip.

// errBackupFileUnderWay refuses a backup file while this server makes
// another, or backs up, restores or moves its data.
var errBackupFileUnderWay = errors.New("try again later - another backup/restore operation has already been started")

// backupPackSpool names the work folder a backup file copies the SQLite
// files in, which dropServerSpools leaves while its backup runs.
const backupPackSpool = "backup-data-files"

// packBackupArchive packs the data folder into packed, the zip
// writeVersionedBackupArchive makes a backup file of, and says which SQLite
// files it holds.
func packBackupArchive(ctx context.Context, app core.App, packed io.Writer) ([]datafiles.Entry, error) {
	if app.Store().Has(core.StoreKeyActiveBackup) {
		return nil, errBackupFileUnderWay
	}
	app.Store().Set(core.StoreKeyActiveBackup, "leafen-backup-file")
	defer app.Store().Remove(core.StoreKeyActiveBackup)
	root, err := filepath.Abs(app.DataDir())
	if err != nil {
		return nil, err
	}
	parts, err := serverSpoolDir(root, backupPackSpool)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(parts)
	writer, err := newBackupZipWriter(packed, parts)
	if err != nil {
		return nil, err
	}
	defer writer.drop()
	pack := &backupPack{root: root, writer: writer, progress: backupProgressFrom(ctx)}
	entries := []datafiles.Entry{}
	err = readDataFolder(ctx, app, root, dataFolderWalk{
		leavesOut: backupFileLeavesOut,
		keep:      func(path, name string, _ fs.DirEntry) error { return pack.addFile(ctx, path, name) },
	}, func() error {
		// Made while the stored files' lease is held, so a server's start
		// leaves it (dropServerSpools).
		work, err := serverSpoolDir(root, backupPackSpool)
		if err != nil {
			return err
		}
		defer os.RemoveAll(work)
		entries, err = pack.addDataFiles(ctx, app, work)
		return err
	})
	if err != nil {
		return nil, err
	}
	return entries, pack.writer.close()
}

// backupPack is a data folder on its way into a zip.
type backupPack struct {
	root   string
	writer *backupZipWriter
	// progress counts the files as they are read, if any follows them.
	progress *backupProgress
}

// addFile packs the file at path under name.
func (pack *backupPack) addFile(ctx context.Context, path, name string) error {
	source, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return errors.Join(errScheduledBackupFileGone, err)
	}
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name, header.Method = name, zip.Deflate
	target, err := pack.writer.create(header)
	if err != nil {
		return err
	}
	if _, err := io.Copy(target, pack.progress.reader(contextReader{ctx: ctx, source: source})); err != nil {
		return err
	}
	pack.progress.done(0, 1)
	return nil
}

// countBackupArchiveFiles is how many bytes and files a backup file of the
// data folder packs, for its progress: its files, and the SQLite files as
// they are before they are copied.
func countBackupArchiveFiles(ctx context.Context, app core.App) (int64, int) {
	dataDir := app.DataDir()
	bytes, files := countScheduledBackupDataFiles(dataDir)
	bytes, files = bytes+dataFileBytes(dataDir, logDatabaseFile), files+1
	_ = dataFolderWalk{leavesOut: backupFileLeavesOut, keep: func(_, _ string, entry fs.DirEntry) error {
		if info, err := entry.Info(); err == nil {
			bytes, files = bytes+info.Size(), files+1
		}
		return nil
	}}.carryingImportFiles(app).walk(ctx, dataDir)
	return bytes, files
}

// addDataFiles packs each SQLite file of the data folder, copied into work as
// it is at one moment — the log database, the services' files and the
// documents' — and lists the copies a restore opens: all but the log's. A
// service that made no file yet has none.
func (pack *backupPack) addDataFiles(ctx context.Context, app core.App, work string) ([]datafiles.Entry, error) {
	copied := filepath.Join(work, logDatabaseFile)
	if _, err := app.AuxConcurrentDB().NewQuery("VACUUM INTO {:path}").WithContext(ctx).Bind(dbx.Params{"path": copied}).Execute(); err != nil {
		return nil, err
	}
	if err := errors.Join(pack.addFile(ctx, copied, logDatabaseFile), os.Remove(copied)); err != nil {
		return nil, err
	}
	services := []datafiles.Entry{}
	if err := datafiles.EachToCopy(func(file datafiles.File) (bool, error) {
		copied := filepath.Join(work, file.Name)
		if made, err := datafiles.CopyService(ctx, pack.root, file, copied); err != nil || !made {
			return false, err
		}
		entry, err := pack.addDataFile(ctx, file, copied)
		if err == nil {
			services = append(services, entry)
		}
		return true, err
	}); err != nil {
		return nil, err
	}
	copied = filepath.Join(work, datafiles.DocumentsFile)
	if err := copyDocuments(app)(ctx, copied); err != nil {
		return nil, err
	}
	documents, err := pack.addDataFile(ctx, datafiles.File{
		Service: datafiles.Documents, Name: datafiles.DocumentsFile, Version: documentsSchemaVersion,
	}, copied)
	if err != nil {
		return nil, err
	}
	return append([]datafiles.Entry{documents}, services...), nil
}

// addDataFile packs a SQLite file's copy, which then goes, and gives its
// place in the backup's list.
func (pack *backupPack) addDataFile(ctx context.Context, file datafiles.File, copied string) (datafiles.Entry, error) {
	version, err := datafiles.VersionOfCopy(ctx, file, copied)
	if err != nil {
		return datafiles.Entry{}, err
	}
	if err := pack.addFile(ctx, copied, file.Name); err != nil {
		return datafiles.Entry{}, err
	}
	return datafiles.Entry{Service: file.Service, Name: file.Name, Version: version}, os.Remove(copied)
}

// documentsSchemaVersion is the newest schema step a copy of data.db holds.
func documentsSchemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	version := 0
	err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM "+productMigrationsTable).Scan(&version)
	return version, err
}

// backupFileLeavesOut says whether a backup file leaves a top-level entry of
// the data folder out: what a folder snapshot does (dataFolderLeftOut), but
// the folders of exports, which the backup's records point to, and what an
// earlier version's imports left where it kept it: the backup command runs
// before the first start takes that over (takeImportFiles).
func backupFileLeavesOut(top string) bool {
	switch top {
	case workspaceExportDirectory, instanceProductExportDirectory, workspaceImportFormerDirectory:
		return false
	}
	return dataFolderLeftOut(top)
}
