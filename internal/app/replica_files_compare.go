package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The replica compared with what is at its place. This server goes by its own
// note of what it sent (replica_files_sent.go), and nothing looked at the
// place again: where a folder had gone for a moment while files were sent, or
// a disk lost some, the list went on naming contents that weren't there, the
// replica was said to be up to date, and only the restore it was kept for
// told. So a replica an earlier version wrote, one this server comes back to
// after another place, and one it takes over is gone through once: its list
// against this server's note, the databases (replica_compare_databases.go),
// then the contents the list names against those there
// (replica_files_compare_contents.go). What is there costs nothing; what isn't
// goes again.
//
// It is gone through beside the sending, at a tenth of the time, and goes on
// where it was once the server starts again. What it finds is taken by the
// sending's own goroutine, which has the list and the note (takeCompared).

// replicaCompared is how far a replica was compared, kept in this server's
// mark.
type replicaCompared struct {
	// Place is the replica's, as replicaPlace names it.
	Place string `json:"place"`
	// Folders is how many of the contents' folders were gone through.
	Folders int `json:"folders"`
	// At is when all of them were (replica_compare_weekly.go).
	At int64 `json:"at,omitempty"`
}

// replicaContentFolders is how many folders the contents are in, by the first
// two letters of their names.
const replicaContentFolders = 256

func replicaComparedWhole(place string) replicaCompared {
	return replicaCompared{Place: place, Folders: replicaContentFolders, At: time.Now().UnixMilli()}
}

// comparedAsClaimed is how far the replica at place was compared, as a session
// begins with it: all of one written afresh is as sent, and one left for
// another place meanwhile is gone through anew.
func (holder replicaHolder) comparedAsClaimed(place string, afresh bool) replicaCompared {
	switch {
	case afresh:
		return replicaComparedWhole(place)
	case holder.Claimed != place || holder.Compared.Place != place:
		return replicaCompared{Place: place}
	}
	return holder.Compared
}

const (
	// replicaCompareWork is how long the comparing works before it rests nine
	// times as long, replicaCompareRest at most: a folder that takes longer to
	// list keeps its place at work, not this server.
	replicaCompareWork = 20 * time.Millisecond
	replicaCompareRest = 5 * time.Second
	// replicaCompareGiven is how many findings are handed over at once, and
	// replicaCompareEvery how long fewer wait.
	replicaCompareGiven = 1000
	replicaCompareEvery = 20 * time.Second
)

// replicaComparing is a session's comparing of its replica.
type replicaComparing struct {
	mu sync.Mutex
	// going is that the replica isn't gone through yet, and folders how many
	// folders of its contents are.
	going   bool
	folders int
	// changed are the files the list took in or let go since its pieces were
	// read to be compared, nil while they aren't.
	changed map[replicaFileMark]bool
	// given waits to be taken, and found is that something was.
	given *replicaCompareFound
	found atomic.Bool
	// tally is what was found lacking, to be told (replica_compared_notice.go).
	tally replicaCompareTally
}

// replicaCompareFound is what the comparing hands over.
type replicaCompareFound struct {
	// unknown are files the list names and this server doesn't know.
	unknown []scheduledBackupEntry
	// lacking are files whose contents aren't there.
	lacking []scheduledBackupEntry
	// relist is that the list isn't what this server says of it.
	relist bool
	taken  chan error
}

func (found *replicaCompareFound) nothing() bool {
	return len(found.unknown) == 0 && len(found.lacking) == 0 && !found.relist
}

// goneThrough keeps how many of the folders were gone through, for the status.
func (comparing *replicaComparing) goneThrough(folders int) {
	comparing.mu.Lock()
	defer comparing.mu.Unlock()
	comparing.going, comparing.folders = folders < replicaContentFolders, folders
}

// status is whether the replica is still gone through, and how much of it in
// a hundred was by then.
func (comparing *replicaComparing) status() (going bool, percent int) {
	comparing.mu.Lock()
	defer comparing.mu.Unlock()
	if !comparing.going {
		return false, 0
	}
	return true, comparing.folders * 100 / replicaContentFolders
}

// lists notes the files the list takes in or lets go, before it does.
func (comparing *replicaComparing) lists(entries []scheduledBackupEntry, removed []string) {
	comparing.mu.Lock()
	defer comparing.mu.Unlock()
	if comparing.changed == nil {
		return
	}
	for _, entry := range entries {
		comparing.changed[replicaFileMarkOf(entry.Path)] = true
	}
	for _, path := range removed {
		comparing.changed[replicaFileMarkOf(path)] = true
	}
}

func (comparing *replicaComparing) follow(on bool) {
	comparing.mu.Lock()
	defer comparing.mu.Unlock()
	comparing.changed = nil
	if on {
		comparing.changed = map[replicaFileMark]bool{}
	}
}

func (comparing *replicaComparing) changedSince(path string) bool {
	comparing.mu.Lock()
	defer comparing.mu.Unlock()
	return comparing.changed[replicaFileMarkOf(path)]
}

// compare goes through the replica from where it was left, until ctx ends; a
// place that doesn't answer is asked again later.
func (sync *replicaFileSync) compare(ctx context.Context, compared replicaCompared) {
	if compared.Folders >= replicaContentFolders {
		return
	}
	for ctx.Err() == nil {
		// A defect in it is its error (panic_guard.go).
		err := guardedError(sync.app, "replica comparing", func() error { return sync.compareFrom(ctx, &compared) })
		if err == nil || ctx.Err() != nil {
			return
		}
		sync.app.Logger().Warn("replica: couldn't compare it with what is at its place; trying again", "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(replicaRetryDelay):
		}
	}
}

func (sync *replicaFileSync) compareFrom(ctx context.Context, compared *replicaCompared) error {
	pace := &replicaComparePace{ctx: ctx, since: time.Now()}
	if compared.Folders == 0 {
		if err := sync.compareList(ctx, pace); err != nil {
			return fmt.Errorf("the list: %w", err)
		}
		if sync.databases != nil {
			if err := sync.databases(ctx, pace); err != nil {
				return fmt.Errorf("the databases: %w", err)
			}
		}
	}
	if err := sync.compareContents(ctx, pace, compared); err != nil {
		return err
	}
	if sync.comparing.found.Load() {
		sync.sending.lookSoon()
	}
	return nil
}

// keepCompared keeps how far the replica was gone through, unless it is
// another's or elsewhere by now.
func (sync *replicaFileSync) keepCompared(compared replicaCompared) error {
	_, err := updateReplicaHolder(sync.app.DataDir(), func(holder *replicaHolder) error {
		if compared.Folders == replicaContentFolders {
			compared.At = time.Now().UnixMilli()
		}
		if holder.Claimed == compared.Place {
			holder.Compared = compared
		}
		return nil
	})
	return err
}

// compareList goes through the replica's list beside what this server says is
// on it, both in the order of the paths.
func (sync *replicaFileSync) compareList(ctx context.Context, pace *replicaComparePace) error {
	sync.comparing.follow(true)
	defer sync.comparing.follow(false)
	listed, err := gatherReplicaFiles(replicaPacedStore{sync.store, pace}, sync.root, sync.key, sync.app.DataDir())
	if err != nil {
		return err
	}
	defer listed.drop()
	// A place that went as it was read has no list.
	if err := sync.guard(ctx); err != nil {
		return err
	}
	// One that isn't whole is written anew, though what it says be all there is.
	found, sent := &replicaCompareFound{relist: listed.gap}, sync.sent.inOrder(ctx)
	differs := func(path string) { found.relist = found.relist || !sync.comparing.changedSince(path) }
	err = listed.each(func(entry scheduledBackupEntry) error {
		for {
			file, more, err := sent.first()
			if err != nil {
				return err
			}
			if !more || file.Path > entry.Path {
				break
			}
			sent.pass()
			if file.Path == entry.Path {
				if file.SHA256 != entry.SHA256 {
					differs(file.Path)
				}
				return pace.rest()
			}
			differs(file.Path)
		}
		if !sync.comparing.changedSince(entry.Path) {
			found.unknown = append(found.unknown, entry)
		}
		if len(found.unknown) == replicaCompareGiven {
			if err := sync.give(ctx, pace, found); err != nil {
				return err
			}
			found = &replicaCompareFound{relist: found.relist}
		}
		return pace.rest()
	})
	for err == nil {
		file, more, readErr := sent.first()
		if err = readErr; err != nil || !more {
			break
		}
		sent.pass()
		differs(file.Path)
		err = pace.rest()
	}
	if err != nil {
		return err
	}
	return sync.give(ctx, pace, found)
}

// give hands over what was found, and waits until it is taken.
func (sync *replicaFileSync) give(ctx context.Context, pace *replicaComparePace, found *replicaCompareFound) error {
	if found.nothing() {
		return nil
	}
	found.taken = make(chan error, 1)
	sync.comparing.mu.Lock()
	sync.comparing.given = found
	sync.comparing.mu.Unlock()
	sync.sending.comeNow()
	defer pace.again()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-found.taken:
		return err
	}
}

// takeCompared takes what the comparing found, on the sending's goroutine, once
// the place is there as this server's. What was found lacking is looked for
// once more: the file may have changed since, or its content come.
func (sync *replicaFileSync) takeCompared(ctx context.Context) error {
	comparing := &sync.comparing
	comparing.mu.Lock()
	found := comparing.given
	comparing.mu.Unlock()
	if found == nil {
		return nil
	}
	// The place is asked whose it is before and after.
	if err := sync.guard(ctx); err != nil {
		return err
	}
	lacking, unsaid := []string{}, error(nil)
	for _, entry := range found.lacking {
		if err := ctx.Err(); err != nil {
			return err
		}
		content, err := sync.sent.content(entry.Path)
		if err != nil {
			return err
		}
		if content != entry.SHA256 {
			continue
		}
		if held, err := sync.contentThere(entry); err != nil {
			// One the place doesn't let be asked for isn't known to be gone.
			unsaid = err
		} else if !held {
			lacking = append(lacking, entry.Path)
		}
	}
	for _, entry := range found.unknown {
		_, lost := sync.sent.lostPaths[entry.Path]
		found.relist = found.relist || lost
	}
	if err := sync.guard(ctx); err != nil {
		return err
	}
	if unsaid != nil {
		sync.app.Logger().Warn("replica: its place didn't say whether it holds some files' contents", "error", unsaid)
	}
	if err := errors.Join(sync.sent.adopt(found.unknown), sync.sent.markFiles(lacking, replicaFileLacking)); err != nil {
		return err
	}
	for _, path := range lacking {
		// One gone from the data folder too is asked about at the next look.
		delete(sync.missing, replicaFileMarkOf(path))
	}
	if found.relist {
		if err := sync.writeWhole(ctx); err != nil {
			return err
		}
	}
	if len(lacking) > 0 || len(found.unknown) > 0 || found.relist {
		comparing.found.Store(true)
		comparing.tally.addFiles(len(lacking))
		sync.app.Logger().Warn("replica: it wasn't as this server said; sending again what it lacks",
			"files", len(lacking), "unknown", len(found.unknown), "listed again", found.relist)
	}
	comparing.mu.Lock()
	comparing.given = nil
	comparing.mu.Unlock()
	found.taken <- nil
	return nil
}

// contentThere is whether the place holds a file's content, whole.
func (sync *replicaFileSync) contentThere(entry scheduledBackupEntry) (bool, error) {
	there, err := sync.store.Stat(scheduledBackupBlobStorePath(sync.root, sync.key.blobName(entry.SHA256)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && scheduledBackupContentWhole(there, entry.Bytes, sync.key), err
}

// replicaSentInOrder reads the files on the list, as this server sent them, in
// the order of their paths.
type replicaSentInOrder struct {
	ctx  context.Context
	sent *replicaFilesSent
	rows []scheduledBackupEntry
	last string
	over bool
}

func (sent *replicaFilesSent) inOrder(ctx context.Context) *replicaSentInOrder {
	return &replicaSentInOrder{ctx: ctx, sent: sent}
}

// first is the next file, false once all are passed.
func (read *replicaSentInOrder) first() (scheduledBackupEntry, bool, error) {
	if len(read.rows) == 0 && !read.over {
		rows := []struct {
			Path   string `db:"path"`
			Bytes  int64  `db:"bytes"`
			SHA256 string `db:"sha256"`
		}{}
		if err := read.sent.app.AuxDB().NewQuery(`SELECT [[path]], [[bytes]], [[sha256]] FROM {{leafen_replica_files}}
			WHERE [[path]] > {:last} AND [[modified_ns]] <> {:lost} ORDER BY [[path]] LIMIT {:most}`).WithContext(read.ctx).
			Bind(dbx.Params{"last": read.last, "lost": replicaFileLost, "most": replicaFilesSentRead}).All(&rows); err != nil {
			return scheduledBackupEntry{}, false, err
		}
		for _, row := range rows {
			read.rows = append(read.rows, scheduledBackupEntry{Path: row.Path, Bytes: row.Bytes, SHA256: row.SHA256})
		}
		if read.over = len(rows) < replicaFilesSentRead; len(rows) > 0 {
			read.last = rows[len(rows)-1].Path
		}
	}
	if len(read.rows) == 0 {
		return scheduledBackupEntry{}, false, nil
	}
	return read.rows[0], true, nil
}

func (read *replicaSentInOrder) pass() { read.rows = read.rows[1:] }

// replicaComparePace rests after a moment's work.
type replicaComparePace struct {
	ctx   context.Context
	since time.Time
}

func (pace *replicaComparePace) again() { pace.since = time.Now() }

func (pace *replicaComparePace) rest() error {
	worked := time.Since(pace.since)
	if worked < replicaCompareWork {
		return nil
	}
	defer pace.again()
	select {
	case <-pace.ctx.Done():
		return pace.ctx.Err()
	case <-time.After(min(9*worked, replicaCompareRest)):
		return nil
	}
}

// replicaPacedStore is a store whose files are read at that pace.
type replicaPacedStore struct {
	scheduledBackupStore
	pace *replicaComparePace
}

func (store replicaPacedStore) Open(path string) (io.ReadCloser, error) {
	file, err := store.scheduledBackupStore.Open(path)
	if err != nil {
		return nil, err
	}
	return replicaPacedReader{file, store.pace}, nil
}

type replicaPacedReader struct {
	io.ReadCloser
	pace *replicaComparePace
}

func (reader replicaPacedReader) Read(buffer []byte) (int, error) {
	if err := reader.pace.rest(); err != nil {
		return 0, err
	}
	return reader.ReadCloser.Read(buffer)
}
