package app

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an import takes in — the text of a batch's documents, a Leafen bundle,
// what a moved workspace brought — is in a folder of its own until it is all
// in its pages, and no one makes it again: the screen that sent it may be
// long closed. So a backup and the replica carry the files of the imports
// under way, which then go on where the data goes: on a server restored from
// the backup, on the standby that takes over, on the server this one moves
// to. Left out, 300 documents an import was putting in ended as 24 there.
//
// Only those: an import that ended, failed or was canceled takes its files
// with it, and what is left of one doesn't make a backup larger. Neither goes
// what an import makes again itself: the file of each document of a batch as
// its turn comes (workspaceImportBatchAgain), and what a bundle is made ready
// in, written to all the while. A file larger than importFileCarriedMost
// stays: its import ends saying its file isn't there, and is begun again from
// the file it was sent from.
//
// None of it holds up a backup or a restore. One that can't be read is left
// out, one that a backup or a replica lacks or holds damaged is passed over
// as it is put back, and the import says so of what it can't put in.

const (
	// workspaceImportFormerDirectory is what the folder was called before
	// backups carried it. Versions that call it so take no backup with
	// anything in it, so the folder has another name since.
	workspaceImportFormerDirectory = "workspace-imports"
	// importFileCarriedMost keeps an archive of many gigabytes, which is there
	// for as long as its import runs, out of a backup kept for weeks.
	importFileCarriedMost = 1 << 30
)

// importFileOwn are the names an import gives its files. Another may keep its
// own in the folder, and clears them itself.
var importFileOwn = regexp.MustCompile(`\.(ndjson|leafen\.zip|batch-[A-Za-z0-9]+|archive-map(\.tmp)?\.sqlite(-wal|-shm|-journal)?)(\.(tmp|prepare|assemble))?$|^` +
	workspaceMoveFilePrefix + `[a-z0-9]+-file-`)

// importFilePath says whether a file of the data folder is an import's.
func importFilePath(path string) bool {
	return strings.HasPrefix(path, workspaceImportDirectory+"/")
}

// importFilesUnderWay are the files of the imports under way: those their
// records name, and those that begin with the ID of one.
type importFilesUnderWay struct {
	keys map[string]bool
	jobs map[string]bool
	// all says it couldn't be read: every file is taken for one of them.
	all bool
}

// carried says whether a file of the folder goes with the data.
func (files importFilesUnderWay) carried(name string) bool {
	job, _, batch := strings.Cut(name, workspaceImportBatchStorageInfix)
	return files.all || files.keys[name] || batch && files.jobs[job]
}

// used says whether an import under way has the file, or makes it.
func (files importFilesUnderWay) used(name string) bool {
	job, _, _ := strings.Cut(strings.TrimPrefix(name, "."), ".")
	return files.all || files.keys[name] || files.jobs[job]
}

// readImportFilesUnderWay reads them, those of a batch's documents, which are
// imports of their own, only where they are asked for. Nothing is read where
// the folder holds nothing, as mostly.
func readImportFilesUnderWay(app core.App, withDocuments bool) importFilesUnderWay {
	under := importFilesUnderWay{keys: map[string]bool{}, jobs: map[string]bool{}}
	if entries, err := os.ReadDir(filepath.Join(app.DataDir(), workspaceImportDirectory)); err == nil && len(entries) == 0 || errors.Is(err, fs.ErrNotExist) {
		return under
	}
	documents := ""
	if !withDocuments {
		documents = ` AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_import_batch_items}} AS [[item]] WHERE [[item]].[[child_job_id]] = [[job]].[[id]])`
	}
	jobs := []struct {
		storedJob
		Staged  sql.NullString `db:"staged_key"`
		Archive sql.NullString `db:"archive_key"`
		Index   sql.NullString `db:"index_key"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[job]].[[id]], [[job]].[[kind]], [[job]].[[status]], [[job]].[[payload_json]],
			[[source]].[[storage_key]] AS [[staged_key]], [[source]].[[archive_storage_key]] AS [[archive_key]], [[source]].[[file_index_storage_key]] AS [[index_key]]
		FROM {{leafen_jobs}} AS [[job]] LEFT JOIN {{leafen_workspace_import_sources}} AS [[source]] ON [[source]].[[job_id]] = [[job]].[[id]]
		WHERE [[job]].[[status]] = 'queued' AND [[job]].[[kind]] = {:import}` + documents).Bind(dbx.Params{"import": workspaceImportJobKind}).All(&jobs); err != nil {
		app.Logger().Warn("The imports under way couldn't be read; all their folder holds is kept.", "error", err)
		under.all = true
		return under
	}
	// The file of what is being brought in by a link, or put in as its file, till its parts are in (bring_in_run.go).
	brought := []string{}
	if err := app.DB().NewQuery(`SELECT [[file_key]] FROM {{leafen_bring_ins}} WHERE [[file_key]] != '' AND [[state]] IN ({:reading}, {:running}, {:waiting})`).
		Bind(dbx.Params{"reading": bringInReading, "running": bringInRunning, "waiting": bringInWaiting}).Column(&brought); err != nil {
		app.Logger().Warn("The imports by a link couldn't be read; all the folder of imports holds is kept.", "error", err)
		under.all = true
		return under
	}
	for _, key := range brought {
		under.keys[key] = true
	}
	for _, job := range jobs {
		under.jobs[job.ID] = true
		keys := []string{job.Staged.String, job.Archive.String, job.Index.String}
		// dropped read: one that can't be read has no other files it could name
		if payload, err := decodeWorkspaceImportPayload(job.storedJob); err == nil {
			keys = append(keys, workspaceMoveSourceKeys(payload, true)...)
		}
		for _, key := range keys {
			under.keys[key] = key != ""
		}
	}
	return under
}

// carryingImportFiles is a walk that keeps, of the folder of imports, the
// files of those under way as it is called, and any other file as it did.
func (walk dataFolderWalk) carryingImportFiles(app core.App) dataFolderWalk {
	under, keep := readImportFilesUnderWay(app, false), walk.keep
	walk.keep = func(path, name string, entry fs.DirEntry) error {
		if !importFilePath(name) {
			return keep(path, name, entry)
		}
		if !under.carried(strings.TrimPrefix(name, workspaceImportDirectory+"/")) {
			return nil
		}
		if info, err := entry.Info(); err != nil || info.Size() > importFileCarriedMost {
			return nil
		}
		err := keep(path, name, entry)
		if unread := (*fs.PathError)(nil); errors.As(err, &unread) && unread.Path == path {
			app.Logger().Warn("A file of an import under way couldn't be read; the copy of the data goes without it.", "file", name, "error", err)
			return nil
		}
		return err
	}
	return walk
}

// walkImportFiles goes through the folder of imports alone.
func walkImportFiles(ctx context.Context, app core.App, root string, walk dataFolderWalk) error {
	return walk.carryingImportFiles(app).walkTop(ctx, root, workspaceImportDirectory)
}

// tellReplicaImportCame tells the replica of what an import under way was just
// sent: the records of it go at once, and a server lost before the folder is
// next looked through would leave them without it.
func tellReplicaImportCame(app core.App, keys ...string) {
	for _, key := range keys {
		// dropped read: not there, or not read, the next look finds it
		if info, err := os.Stat(filepath.Join(app.DataDir(), workspaceImportDirectory, key)); err == nil && info.Mode().IsRegular() && info.Size() <= importFileCarriedMost {
			tellReplicaCame(app, workspaceImportDirectory+"/"+key)
		}
	}
}

// takeImportFiles readies the folder of imports as the server starts, before
// any import goes on: what a version that called it otherwise left is taken
// into it, and an import's own file that none under way names is let go of —
// of one that ended while a backup or a replica being restored was made, or
// as the server stopped.
func takeImportFiles(app core.App) {
	root := app.DataDir()
	former, folder := filepath.Join(root, workspaceImportFormerDirectory), filepath.Join(root, workspaceImportDirectory)
	if entries, err := os.ReadDir(former); err == nil {
		if _, err := os.Lstat(folder); errors.Is(err, fs.ErrNotExist) && os.Rename(former, folder) == nil {
			entries = nil
		}
		for _, entry := range entries {
			if err := os.Rename(filepath.Join(former, entry.Name()), filepath.Join(folder, entry.Name())); err != nil {
				app.Logger().Warn("A file of an import couldn't be taken over from the earlier version's folder.", "file", entry.Name(), "error", err)
			}
		}
		_ = os.Remove(former)
	}
	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) == 0 {
		return
	}
	under := readImportFilesUnderWay(app, true)
	for _, entry := range entries {
		if !entry.IsDir() && importFileOwn.MatchString(entry.Name()) && !under.used(entry.Name()) {
			_ = os.Remove(filepath.Join(folder, entry.Name()))
		}
	}
}
