package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/tryapps"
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
// again. Here is the list, read in replica_files_read.go; what the replica
// lacks is found in replica_files_look.go and sent in replica_files_send.go,
// the long files in replica_files_lane.go.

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
	// Apps are tried in this folder (try_apps.go), not in what is made of its backup.
	tryapps.MarkName: true,
	// The note of a service's restore being switched in, and the one of where
	// stored files are.
	serviceSwitchName: true, storedFilesThereName: true,
	// The backups folder's part that stays on the data folder's disk.
	dataDiskWorkName: true,
	// The room kept on that disk for deleting (kept_room.go).
	keptRoomName: true,
}

// replicaFilesPiece is one piece of the list.
type replicaFilesPiece struct {
	Format  string                 `json:"format"`
	Version int                    `json:"version"`
	Whole   bool                   `json:"whole"`
	Set     []scheduledBackupEntry `json:"set"`
	Removed []string               `json:"removed,omitempty"`
}

type replicaFileSync struct {
	app   core.App
	store scheduledBackupStore
	// root is the backup root, where the contents are; the pieces are in
	// its replica folder.
	root string
	key  *scheduledBackupKey
	// sent is what the list says now, as this server sent it (replica_files_sent.go).
	sent *replicaFilesSent
	// missing are the files on the list that aren't in the data folder though
	// a record names them still, and when that was asked (replica_files_look.go).
	missing map[replicaFileMark]time.Time
	// lostAskedAt is when a record was last asked of the files the replica
	// lost (replica_files_lost.go).
	// lost, and lostSoughtAt when their contents were last looked for there.
	lostAskedAt, lostSoughtAt time.Time
	// back brings those missing here back from the place (replica_files_back.go).
	back       replicaFilesBack
	next       int64
	sinceWhole int
	// last is the last piece's name there, which the beat says (replica_quiet.go).
	last atomic.Value
	// mayGo is a place that may go and leave an empty folder where it was
	// (replica_files_place_held.go).
	mayGo bool
	// guard says, before the list is written, that the replica is still
	// this server's to write.
	guard func(context.Context) error
	// databases compares the databases beside the files, as the session gives it.
	databases func(context.Context, *replicaComparePace) error
	// sending is what waits and how it goes (replica_files_send.go). One
	// goroutine has it, the list above and what this server knows was sent:
	// the files' own, then, at the end, the session's closing one.
	sending replicaFilesSending
	// comparing goes through the replica beside it (replica_files_compare.go).
	comparing replicaComparing
}

func replicaFilesFolder(root string) string {
	return scheduledBackupStoreJoin(root, replicaFolderName, replicaFilesName)
}

// openReplicaFileSync reads what was sent: the log database's table where
// the replica's list goes on from it, else the replica's own list with no
// file times, so each file is compared by its content.
func openReplicaFileSync(app core.App, store scheduledBackupStore, root string, key *scheduledBackupKey) (*replicaFileSync, error) {
	pieces, err := listReplicaFilePieces(store, root, key)
	if err != nil {
		return nil, err
	}
	return openReplicaFileSyncOn(app, store, root, key, pieces)
}

// openReplicaFileSyncOn is that with the list's pieces, as they were listed.
func openReplicaFileSyncOn(app core.App, store scheduledBackupStore, root string, key *scheduledBackupKey, pieces []replicaFilePieceName) (*replicaFileSync, error) {
	sent, err := openReplicaFilesSent(app)
	if err != nil {
		return nil, err
	}
	sync := &replicaFileSync{app: app, store: store, root: root, key: key, sent: sent, missing: map[replicaFileMark]time.Time{}}
	sync.sending.start(time.Now())
	if len(pieces) == 0 {
		// A replica starting afresh gets everything.
		return sync, sent.forgetAll()
	}
	sync.next = pieces[len(pieces)-1].number + 1
	sync.last.Store(pieces[len(pieces)-1].name)
	for _, piece := range pieces {
		if !piece.whole {
			sync.sinceWhole++
		}
	}
	if len(sent.held) > 0 {
		sayReplicaFilesLost(slices.Sorted(maps.Keys(sent.lostPaths)))
		sync.keepLostContents()
		return sync, nil
	}
	listed, err := gatherReplicaFiles(store, root, key, app.DataDir())
	if err != nil {
		return nil, err
	}
	defer listed.drop()
	if err := sent.takeOver(listed); err != nil {
		return nil, err
	}
	return sync, nil
}

type replicaFilePieceName struct {
	name   string
	number int64
	whole  bool
	// size and modified are as the place listed it: a piece written again
	// under its name says so there (replica_files_followed.go).
	size     int64
	modified time.Time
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
		pieces = append(pieces, replicaFilePieceName{name: entry.Name, number: number, whole: whole, size: entry.Size, modified: entry.Modified})
	}
	// A whole piece that took the place of another under its number says all.
	sort.Slice(pieces, func(left, right int) bool {
		one, other := pieces[left], pieces[right]
		return one.number < other.number || one.number == other.number && !one.whole && other.whole
	})
	for index := len(pieces) - 1; index >= 0; index-- {
		if pieces[index].whole {
			return pieces[index:], nil
		}
	}
	return pieces, nil
}

// writePiece writes the next piece of the list.
func (sync *replicaFileSync) writePiece(piece replicaFilesPiece, whole bool) error {
	piece.Whole = whole
	raw, err := json.Marshal(piece)
	if err != nil {
		return err
	}
	return sync.writePieceFrom(bytes.NewReader(raw), whole)
}

func (sync *replicaFileSync) writePieceFrom(raw io.Reader, whole bool) error {
	name := fmt.Sprintf("%016d", sync.next)
	if whole {
		name += replicaFilesWholeTag
	}
	folder := replicaFilesFolder(sync.root)
	if err := sync.store.MakeDir(folder); err != nil {
		return err
	}
	name = sync.key.fileName(name + ".json")
	target := scheduledBackupStoreJoin(folder, name)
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
	_, writeErr := io.Copy(sealed, raw)
	if err := errors.Join(writeErr, sealed.Close(), output.Close()); err != nil {
		return errors.Join(err, sync.store.RemoveAll(target))
	}
	if err := sync.pieceHeld(target); err != nil {
		return err
	}
	sync.next++
	sync.last.Store(name)
	return nil
}

// lastPiece is the name of the list's last piece in the place, "" for none yet.
func (sync *replicaFileSync) lastPiece() string {
	name, _ := sync.last.Load().(string)
	return name
}

// writeWhole writes a piece with all of the list and lets the earlier ones
// go. It is put together beside the data first, so what fails while it is
// leaves the place as it was.
func (sync *replicaFileSync) writeWhole(ctx context.Context) error {
	earlier, err := listReplicaFilePieces(sync.store, sync.root, sync.key)
	if err != nil {
		return err
	}
	spool, err := serverSpoolFile(sync.app.DataDir(), "replica-whole")
	if err != nil {
		return err
	}
	defer func() {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
	}()
	if err := sync.sent.writeWholeTo(ctx, spool, sync.key); err != nil {
		return err
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := sync.writePieceFrom(spool, true); err != nil {
		return err
	}
	sync.sinceWhole = 0
	for _, old := range earlier {
		_ = sync.store.RemoveAll(scheduledBackupStoreJoin(replicaFilesFolder(sync.root), old.name))
	}
	return nil
}
