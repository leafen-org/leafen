package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The replica's files: everything of the data folder a
// snapshot keeps — the files people put in, the secrets, the keys — goes
// into the backups' contents as it changes, every few seconds, beside the
// snapshots' own, and a piece, a short list of what changed, says which
// content each path now holds. Once enough pieces gather, a whole one says
// all of it and the earlier ones go. Restoring reads the last whole piece
// and the ones after it. What this server has sent is kept in its log
// database, which nothing copies, so a server restored elsewhere starts by
// comparing its files with the replica's list rather than sending them
// again. Here is the list; what the replica lacks is found in
// replica_files_look.go and sent in replica_files_send.go, the long files
// in replica_files_lane.go.

const (
	replicaFilesName       = "files"
	replicaFilesFormat     = "leafen.replica-files"
	replicaFilesVersion    = 1
	replicaFilesWholeEvery = 200
	replicaFilesWholeTag   = "-whole"
)

// What belongs to this machine rather than to the data — a downloaded
// program, the desktop app's updates and window, diagnostics, scratch bodies,
// apps' files kept gzipped, their screenshots downloaded again when asked for
// (data_files.go), the replica's own working state — is left out of new
// snapshots, the replica and one-off backups; an older snapshot that holds
// some of it still restores.
var scheduledBackupMachineOnly = map[string]bool{
	"bin": true, "updates": true, ".diagnostics": true, ".app-endpoint-bodies": true, frameGzipDirName: true,
	"desktop.json": true, "window-background": true, leafenTempDirName: true, appScreenshotsFolder: true,
	".data.db-litestream": true, ".auxiliary.db-litestream": true,
	replicaHolderName: true, replicaFencedName: true, serverMovedInName: true, dataDiskLowName: true,
	// The serving process's lock (server_data_lock.go), which Windows keeps
	// from being read while it is held.
	serverDataLockName: true,
	// The note of a service's restore being switched in, and the one of where
	// stored files are.
	serviceSwitchName: true, storedFilesThereName: true,
	// The backups folder's part that stays on the data folder's disk.
	dataDiskWorkName: true,
}

// replicaFilesPiece is one piece of the list.
type replicaFilesPiece struct {
	Format  string                 `json:"format"`
	Version int                    `json:"version"`
	Whole   bool                   `json:"whole"`
	Set     []scheduledBackupEntry `json:"set"`
	Removed []string               `json:"removed,omitempty"`
}

// replicaFileState is what the replica holds for a path, and the file's
// size and time when it was sent.
type replicaFileState struct {
	Bytes      int64
	ModifiedNS int64
	SHA256     string
}

type replicaFileSync struct {
	app   core.App
	store scheduledBackupStore
	// root is the backup root, where the contents are; the pieces are in
	// its replica folder.
	root  string
	key   *scheduledBackupKey
	known map[string]replicaFileState
	// missing are the files on the list that aren't in the data folder though
	// a record names them still, and when that was asked (replica_files_look.go).
	missing    map[string]time.Time
	next       int64
	sinceWhole int
	// guard says, before the list is written, that the replica is still
	// this server's to write.
	guard func(context.Context) error
	// sending is what waits and how it goes (replica_files_send.go). One
	// goroutine has it, the list above and what this server knows was sent:
	// the files' own, then, at the end, the session's closing one.
	sending replicaFilesSending
}

func replicaFilesFolder(root string) string {
	return scheduledBackupStoreJoin(root, replicaFolderName, replicaFilesName)
}

// ensureReplicaFileTable makes the log database's table of what was sent.
func ensureReplicaFileTable(app core.App) error {
	_, err := app.AuxDB().NewQuery(`CREATE TABLE IF NOT EXISTS {{leafen_replica_files}} (
		[[path]] TEXT PRIMARY KEY NOT NULL,
		[[bytes]] INTEGER NOT NULL,
		[[modified_ns]] INTEGER NOT NULL,
		[[sha256]] TEXT NOT NULL
	)`).Execute()
	return err
}

// openReplicaFileSync reads what was sent: the log database's table where
// the replica's list goes on from it, else the replica's own list with no
// file times, so each file is compared by its content.
func openReplicaFileSync(app core.App, store scheduledBackupStore, root string, key *scheduledBackupKey) (*replicaFileSync, error) {
	if err := ensureReplicaFileTable(app); err != nil {
		return nil, err
	}
	sync := &replicaFileSync{app: app, store: store, root: root, key: key, known: map[string]replicaFileState{},
		missing: map[string]time.Time{}}
	sync.sending.start(time.Now())
	pieces, err := listReplicaFilePieces(store, root, key)
	if err != nil {
		return nil, err
	}
	if len(pieces) == 0 {
		// A replica starting afresh gets everything.
		_, err := app.AuxDB().NewQuery(`DELETE FROM {{leafen_replica_files}}`).Execute()
		return sync, err
	}
	sync.next = pieces[len(pieces)-1].number + 1
	for _, piece := range pieces {
		if !piece.whole {
			sync.sinceWhole++
		}
	}
	if sync.known, err = replicaFilesSent(app); err != nil || len(sync.known) > 0 {
		return sync, err
	}
	held, err := readReplicaFileList(store, root, key)
	if err != nil {
		return nil, err
	}
	for path, entry := range held {
		sync.known[path] = replicaFileState{Bytes: entry.Bytes, SHA256: entry.SHA256}
	}
	return sync, nil
}

// replicaFilesSent is what this server's log database says was sent.
func replicaFilesSent(app core.App) (map[string]replicaFileState, error) {
	rows := []struct {
		Path       string `db:"path"`
		Bytes      int64  `db:"bytes"`
		ModifiedNS int64  `db:"modified_ns"`
		SHA256     string `db:"sha256"`
	}{}
	err := app.AuxDB().NewQuery(`SELECT [[path]], [[bytes]], [[modified_ns]], [[sha256]] FROM {{leafen_replica_files}}`).All(&rows)
	sent := make(map[string]replicaFileState, len(rows))
	for _, row := range rows {
		sent[row.Path] = replicaFileState{Bytes: row.Bytes, ModifiedNS: row.ModifiedNS, SHA256: row.SHA256}
	}
	return sent, err
}

type replicaFilePieceName struct {
	name   string
	number int64
	whole  bool
}

// listReplicaFilePieces lists the pieces from the last whole one on, in
// order.
func listReplicaFilePieces(store scheduledBackupStore, root string, key *scheduledBackupKey) ([]replicaFilePieceName, error) {
	entries, err := store.List(replicaFilesFolder(root))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pieces := []replicaFilePieceName{}
	for _, entry := range entries {
		name := entry.Name
		if key != nil {
			if !strings.HasSuffix(name, ".sealed") {
				continue
			}
			name = strings.TrimSuffix(name, ".sealed")
		}
		stem, ok := strings.CutSuffix(name, ".json")
		if entry.Dir || !ok {
			continue
		}
		whole := strings.HasSuffix(stem, replicaFilesWholeTag)
		number, err := strconv.ParseInt(strings.TrimSuffix(stem, replicaFilesWholeTag), 10, 64)
		if err != nil || number < 0 {
			continue
		}
		pieces = append(pieces, replicaFilePieceName{name: entry.Name, number: number, whole: whole})
	}
	sort.Slice(pieces, func(left, right int) bool { return pieces[left].number < pieces[right].number })
	for index := len(pieces) - 1; index >= 0; index-- {
		if pieces[index].whole {
			return pieces[index:], nil
		}
	}
	return pieces, nil
}

// readReplicaFileList is what the replica holds now, path by path. A piece
// gone since the pieces were listed gave way to a whole one written
// meanwhile, so they are listed again.
func readReplicaFileList(store scheduledBackupStore, root string, key *scheduledBackupKey) (map[string]scheduledBackupEntry, error) {
	for try := 1; ; try++ {
		held, err := readReplicaFileListOnce(store, root, key)
		if try == 3 || !errors.Is(err, fs.ErrNotExist) {
			return held, err
		}
	}
}

func readReplicaFileListOnce(store scheduledBackupStore, root string, key *scheduledBackupKey) (map[string]scheduledBackupEntry, error) {
	pieces, err := listReplicaFilePieces(store, root, key)
	if err != nil {
		return nil, err
	}
	held := map[string]scheduledBackupEntry{}
	for _, piece := range pieces {
		if err := readReplicaFilePiece(store, key, scheduledBackupStoreJoin(replicaFilesFolder(root), piece.name), held); err != nil {
			return nil, err
		}
	}
	return held, nil
}

var errReplicaFileListInvalid = errors.New("the replica's file list is not valid")

// readReplicaFilePiece reads a piece of the list into held an entry at a
// time (replica_list_read.go): a whole piece says all of it, so what held had
// goes; another removes and sets, a path it both removes and sets being as
// set. What says the piece's form, and whether it is whole, are written before
// its entries and known before any of them is taken.
func readReplicaFilePiece(store scheduledBackupStore, key *scheduledBackupKey, path string, held map[string]scheduledBackupEntry) error {
	reader, err := key.reader(store, path)
	if err != nil {
		return err
	}
	defer reader.Close()
	list := newReplicaListReader(reader, errReplicaFileListInvalid)
	format, version, whole, began := "", 0, false, false
	known := func() bool { return format == replicaFilesFormat && version == replicaFilesVersion }
	begin := func() error {
		if !known() {
			return errReplicaFileListInvalid
		}
		if whole && !began {
			clear(held)
		}
		began = true
		return nil
	}
	// The paths this piece sets, which its removals leave as set. Of a whole
	// one, removals remove nothing: held was cleared before what it sets.
	set := map[string]bool{}
	err = list.object(func(name string) error {
		switch name {
		case "format":
			return list.value(&format)
		case "version":
			return list.value(&version)
		case "whole":
			if began {
				return errReplicaFileListInvalid
			}
			return list.value(&whole)
		case "set":
			if err := begin(); err != nil {
				return err
			}
			return list.values(func() error {
				entry := scheduledBackupEntry{}
				if err := list.value(&entry); err != nil {
					return err
				}
				if !sha256Pattern.MatchString(entry.SHA256) || !scheduledBackupEntryPathValid(entry.Path) || entry.Bytes < 0 {
					return errors.New("the replica's file list names a file it can't hold")
				}
				held[entry.Path] = entry
				if !whole {
					set[entry.Path] = true
				}
				return nil
			})
		case "removed":
			if err := begin(); err != nil {
				return err
			}
			return list.values(func() error {
				removed := ""
				if err := list.value(&removed); err != nil {
					return err
				}
				if !whole && !set[removed] {
					delete(held, removed)
				}
				return nil
			})
		}
		return list.skip()
	})
	if err == nil {
		// One that sets and removes nothing says as much.
		err = begin()
	}
	return err
}

// writePiece writes the next piece of the list.
func (sync *replicaFileSync) writePiece(piece replicaFilesPiece, whole bool) error {
	piece.Whole = whole
	raw, err := json.Marshal(piece)
	if err != nil {
		return err
	}
	name := fmt.Sprintf("%016d", sync.next)
	if whole {
		name += replicaFilesWholeTag
	}
	folder := replicaFilesFolder(sync.root)
	if err := sync.store.MakeDir(folder); err != nil {
		return err
	}
	target := scheduledBackupStoreJoin(folder, sync.key.fileName(name+".json"))
	output, err := sync.store.Create(target)
	if errors.Is(err, fs.ErrExist) {
		if err = sync.store.RemoveAll(target); err == nil {
			output, err = sync.store.Create(target)
		}
	}
	if err != nil {
		return err
	}
	sealed, err := sync.key.writer(output)
	if err != nil {
		return errors.Join(err, output.Close(), sync.store.RemoveAll(target))
	}
	_, writeErr := sealed.Write(raw)
	if err := errors.Join(writeErr, sealed.Close(), output.Close()); err != nil {
		return errors.Join(err, sync.store.RemoveAll(target))
	}
	sync.next++
	return nil
}

// writeWhole writes a piece with all of the list and lets the earlier ones
// go.
func (sync *replicaFileSync) writeWhole() error {
	earlier, err := listReplicaFilePieces(sync.store, sync.root, sync.key)
	if err != nil {
		return err
	}
	piece := replicaFilesPiece{Format: replicaFilesFormat, Version: replicaFilesVersion, Set: []scheduledBackupEntry{}}
	paths := make([]string, 0, len(sync.known))
	for path := range sync.known {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		state := sync.known[path]
		entry := scheduledBackupEntry{Path: path, SHA256: state.SHA256, Bytes: state.Bytes}
		if sync.key != nil {
			entry.Blob = sync.key.blobName(state.SHA256)
		}
		piece.Set = append(piece.Set, entry)
	}
	if err := sync.writePiece(piece, true); err != nil {
		return err
	}
	sync.sinceWhole = 0
	for _, old := range earlier {
		_ = sync.store.RemoveAll(scheduledBackupStoreJoin(replicaFilesFolder(sync.root), old.name))
	}
	return nil
}

// remember keeps what was sent in the log database.
func (sync *replicaFileSync) remember(updates map[string]replicaFileState, removed []string) error {
	err := sync.app.AuxRunInTransaction(func(txApp core.App) error {
		tx := txApp.AuxDB()
		for _, path := range removed {
			if _, err := tx.NewQuery(`DELETE FROM {{leafen_replica_files}} WHERE [[path]] = {:path}`).
				Bind(dbx.Params{"path": path}).Execute(); err != nil {
				return err
			}
		}
		for path, state := range updates {
			if _, err := tx.NewQuery(`INSERT INTO {{leafen_replica_files}} ([[path]], [[bytes]], [[modified_ns]], [[sha256]])
				VALUES ({:path}, {:bytes}, {:modified}, {:sha256})
				ON CONFLICT ([[path]]) DO UPDATE SET [[bytes]] = excluded.[[bytes]],
					[[modified_ns]] = excluded.[[modified_ns]], [[sha256]] = excluded.[[sha256]]`).
				Bind(dbx.Params{"path": path, "bytes": state.Bytes, "modified": state.ModifiedNS, "sha256": state.SHA256}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, path := range removed {
		delete(sync.known, path)
	}
	for path, state := range updates {
		sync.known[path] = state
	}
	return nil
}
