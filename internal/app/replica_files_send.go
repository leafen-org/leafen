package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// The replica's files go on their own goroutine, apart from the session's
// turn, which meanwhile goes on checking the place, answering a standby that
// asks to take over and saying how far behind the replica is. Each round
// goes through the data folder where it is due (replica_files_look.go),
// sends the quick files for a moment, starts the long ones beside it
// (replica_files_lane.go) and writes what got there into the list: so a file
// someone puts in goes within seconds, whatever else is on its way. A file
// is named in the list only once its content is whole at the place, and a
// round that fails leaves the list as true as it was.

const (
	// replicaFilesRetry is how soon a round that failed is tried again.
	replicaFilesRetry = 5 * time.Second
	// replicaStuckAfter is how long nothing of what is on its way, the
	// database's or a file, may move before the replica counts as stuck:
	// longer than a place may take over a request that doesn't move before
	// it is given up (WebDAV's ten minutes, webdavBackupStill).
	replicaStuckAfter = 15 * time.Minute
	// replicaStopListEvery is how often a closing session writes what went
	// into the list, so one cut off has listed most of it.
	replicaStopListEvery = 250 * time.Millisecond
)

// errReplicaFileChanged is a file that changed while it was being sent; the
// next look finds it as it is then.
var errReplicaFileChanged = errors.New("the file changed while it was sent")

// replicaFilesSending is what waits to go to the replica and how it goes.
// Only the goroutine sending has its parts down to the lane's.
type replicaFilesSending struct {
	// waits is since when each path waits, and quick, long and removed are
	// the last look's finds, in their order; beyond is what waits past those
	// (replica_files_queue.go).
	waits       map[string]replicaFileWait
	quick, long []replicaFile
	removed     []string
	beyond      replicaFilesBeyond
	// lost are those of the last look that go off the list as neither the
	// place nor this server has them (replica_files_lost.go).
	lost []string
	// failed are those whose last sending failed, the place answering.
	failed map[string]bool
	// lookedAt is when the last look began, or when the session did, with
	// looked telling the two apart; the next is due rest after restFrom.
	lookedAt, restFrom time.Time
	// firstLook is when the first look that was gone through began.
	firstLook time.Time
	looked    bool
	rest      time.Duration
	// away is a place that didn't answer, or wasn't this server's, when
	// something last waited for it.
	away bool

	lane replicaFilesLane

	// ask has the next round come now, and lookNow look through the folder.
	ask     chan struct{}
	lookNow atomic.Bool
	// came are files just put in, sent ahead of the next look
	// (replica_files_came.go).
	came replicaFilesCame
	// readAt is when a file on its way was last read from or last went on to
	// the place, and pace how fast the files go (replica_files_waiting.go).
	readAt atomic.Int64
	pace   replicaPace

	mu     sync.Mutex
	status replicaFilesStatus
}

// replicaFilesStatus is how far the files are.
type replicaFilesStatus struct {
	// waitingSince is since when the file waiting longest waits, zero with
	// none waiting.
	waitingSince time.Time
	// allThereAt is the last moment whose files are all at the place, and
	// handedAt the last whose are but built-in apps' (onlyBuiltinWaits).
	allThereAt, handedAt time.Time
	// once is that every file the first look found is there.
	once bool
	// stuck is files that wait with nothing of them going.
	stuck bool
	err   error
	// left is what waits, and about how long it takes.
	left replicaFilesLeft
	// lacking are the files the place turned out to lack and didn't get yet,
	// and lost those it won't (replica_files_lost.go).
	lacking, lost int
}

func (sending *replicaFilesSending) start(now time.Time) {
	sending.waits, sending.failed = map[string]replicaFileWait{}, map[string]bool{}
	sending.ask = make(chan struct{}, 1)
	// Not looked through yet, the files count as waiting.
	sending.lookedAt, sending.status.waitingSince = now, now
	sending.readAt.Store(now.UnixNano())
}

// lookSoon has the files looked through now rather than when due.
func (sending *replicaFilesSending) lookSoon() {
	sending.lookNow.Store(true)
	sending.comeNow()
}

func (sending *replicaFilesSending) comeNow() {
	select {
	case sending.ask <- struct{}{}:
	default:
	}
}

// state is how far the files are, for the session's turn.
func (sending *replicaFilesSending) state(now time.Time) replicaFilesStatus {
	sending.mu.Lock()
	defer sending.mu.Unlock()
	status := sending.status
	status.stuck = !status.waitingSince.IsZero() && now.Sub(time.Unix(0, sending.readAt.Load())) >= replicaStuckAfter
	return status
}

// note keeps how far the files are after a round; handed is whether nothing
// waits that a server taking over would miss.
func (sending *replicaFilesSending) note(err error, handed bool) {
	if err == nil {
		err = sending.lane.err()
	}
	since := sending.beyond.since
	for _, wait := range sending.waits {
		if since.IsZero() || wait.since.Before(since) {
			since = wait.since
		}
	}
	if !sending.looked {
		since = sending.lookedAt
	}
	sending.pace.look(time.Now(), sending.pace.partway.Load() > 0)
	left := sending.leftNow()
	sending.mu.Lock()
	defer sending.mu.Unlock()
	sending.status.err, sending.status.waitingSince, sending.status.left = err, since, left
	// What came since the first look may always have some of it waiting: all
	// before the one waiting longest is there.
	sending.status.once = sending.status.once || sending.looked && (since.IsZero() || since.After(sending.firstLook))
	if since.IsZero() {
		sending.status.allThereAt = sending.lookedAt
	} else if sending.status.once {
		sending.status.allThereAt = since
	}
	if sending.looked && handed {
		sending.status.handedAt = sending.lookedAt
	}
}

// noteLacks keeps how many files the place turned out to lack.
func (sending *replicaFilesSending) noteLacks(lacking, lost int) {
	sending.mu.Lock()
	defer sending.mu.Unlock()
	sending.status.lacking, sending.status.lost = lacking, lost
}

// run sends what the replica lacks, round after round, until ctx ends.
func (sync *replicaFileSync) run(ctx context.Context) {
	for ctx.Err() == nil {
		pause := replicaFilesRetry
		// A defect in one round is logged; the next goes on (panic_guard.go).
		runGuarded(sync.app, "replica files", func() { pause = sync.round(ctx) })
		select {
		case <-ctx.Done():
		case <-sync.sending.ask:
		case <-time.After(pause):
		}
	}
}

// round sends for a moment and answers how soon the next one comes.
func (sync *replicaFileSync) round(ctx context.Context) time.Duration {
	sending := &sync.sending
	err := sync.sendSome(ctx)
	if ctx.Err() != nil {
		// Cut short by the session's end, whose last send follows.
		return 0
	}
	sending.note(err, sync.onlyBuiltinWaits())
	sending.noteLacks(sync.sent.lacking, len(sync.sent.lostPaths))
	switch {
	case sending.away:
		return replicaFilesEvery
	case err != nil:
		return replicaFilesRetry
	case len(sending.quick) > 0, sending.ranOut():
		return 0
	}
	return replicaFilesEvery
}

// ranOut is whether those held of a line have gone while more wait past them:
// the folder is looked through again for the next.
func (sending *replicaFilesSending) ranOut() bool {
	return sending.beyond.quick > 0 && len(sending.quick) == 0 || sending.beyond.long > 0 && sending.lane.idle()
}

// sendSome looks for what waits where it is due, and sends some of it. With
// nothing waiting it asks nothing of the place.
func (sync *replicaFileSync) sendSome(ctx context.Context) error {
	sending := &sync.sending
	sync.sendCame(ctx)
	if err := sync.takeCompared(ctx); err != nil {
		return err
	}
	if sending.lookNow.Swap(false) || sending.ranOut() || sinceBoth(sending.restFrom, time.Now()) >= sending.rest {
		if err := sync.look(ctx); err != nil {
			// Looked through again at the next round.
			sending.rest = 0
			return err
		}
		sending.lane.give(sending.long)
	}
	if len(sending.waits) == 0 && sending.beyond.files() == 0 {
		sending.away = false
		return nil
	}
	if err := sync.guard(ctx); err != nil {
		sending.away = true
		return err
	}
	if sending.away {
		// A place that answers again is sent what waits at once: what failed
		// as it went away failed for that alone.
		sending.away = false
		clear(sending.failed)
		sending.lane.tryNow()
	}
	sync.startLane(ctx)
	sent := sync.fromLane()
	var failure error
	for began := time.Now(); len(sending.quick) > 0 && time.Since(began) < replicaFilesEvery && ctx.Err() == nil; {
		file := sending.quick[0]
		sending.quick = sending.quick[1:]
		one, err := sync.put(ctx, file)
		if replicaFileNotAsFound(err) {
			sending.rest = min(sending.rest, replicaFilesEvery)
			continue
		}
		if err != nil && ctx.Err() != nil {
			break
		}
		if err != nil {
			// It goes again after the others.
			sending.failed[file.path] = true
			sending.quick = append(sending.quick, file)
			failure = fmt.Errorf("sending %s: %w", file.path, err)
			break
		}
		sent = append(sent, one)
	}
	return errors.Join(failure, sync.list(ctx, sent))
}

// sendLast sends what is left as a session closes, until ctx ends: first
// what the lane got there, then what the folder holds now, in the order it
// always goes, the apps' files last. What went is in the list however it
// ends; the rest goes first when this server sends again.
func (sync *replicaFileSync) sendLast(ctx context.Context) error {
	sending := &sync.sending
	sync.back.end()
	failure := sync.list(ctx, sync.fromLane())
	for {
		if err := sync.look(ctx); err != nil {
			return errors.Join(failure, err)
		}
		files, beyond := append(sending.quick, sending.long...), sending.beyond.files()
		sending.quick, sending.long = nil, nil
		if err := sync.sendAll(ctx, files, beyond); err != nil || beyond == 0 {
			return errors.Join(failure, err)
		}
	}
}

// sendAll sends files one after another until ctx ends, with so many more
// waiting beyond them.
func (sync *replicaFileSync) sendAll(ctx context.Context, files []replicaFile, beyond int) (failure error) {
	sent, went, failures := []replicaFileSent{}, 0, 0
	listed := time.Now()
	for _, file := range files {
		one, err := sync.put(ctx, file)
		if err != nil && ctx.Err() != nil {
			failure = errors.Join(failure, fmt.Errorf("%d of %d changed files not sent: %w", len(files)-went+beyond, len(files)+beyond, ctx.Err()))
			break
		}
		if replicaFileNotAsFound(err) {
			went++
			continue
		}
		if err != nil {
			failure = errors.Join(failure, fmt.Errorf("sending %s: %w", file.path, err))
			// One file may be the reason; a place that takes none isn't asked on.
			if failures++; failures == 3 {
				break
			}
			continue
		}
		went++
		if sent = append(sent, one); time.Since(listed) >= replicaStopListEvery {
			if err := sync.list(ctx, sent); err != nil {
				return errors.Join(failure, err)
			}
			sent, listed = nil, time.Now()
		}
	}
	return errors.Join(failure, sync.list(ctx, sent))
}

// close waits for the lane to stop, its session's place ended, and lets go
// of what it put there since.
func (sync *replicaFileSync) close() {
	sync.back.end()
	sync.sending.lane.runs.Wait()
	sync.back.runs.Wait()
	for _, sent := range sync.fromLane() {
		scheduledBackupContents.done(sent.name, false)
	}
}

// replicaFileSent is a file whose content is whole at the place. Until the
// list takes it, pruning leaves the content (scheduledBackupContents).
type replicaFileSent struct {
	path  string
	state replicaFileState
	// name is the content's in the place, and copied whether it wasn't
	// there before.
	name   string
	copied bool
}

// replicaFileNotAsFound is a file gone or changed since it was looked at:
// the next look finds how it is.
func replicaFileNotAsFound(err error) bool {
	return errors.Is(err, errScheduledBackupFileGone) || errors.Is(err, errReplicaFileChanged)
}

// put puts a file's content among the backups' contents where it isn't
// yet, reading the file for its SHA-256 first; both readings stop once ctx
// ends.
func (sync *replicaFileSync) put(ctx context.Context, file replicaFile) (replicaFileSent, error) {
	path := filepath.Join(sync.app.DataDir(), filepath.FromSlash(file.path))
	reading := sync.sending.reading(ctx)
	source, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return replicaFileSent{}, errors.Join(errScheduledBackupFileGone, err)
	}
	if err != nil {
		return replicaFileSent{}, err
	}
	hash := sha256.New()
	size, err := io.Copy(hash, reading(source))
	source.Close()
	if err != nil {
		return replicaFileSent{}, err
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	sent := replicaFileSent{path: file.path, state: replicaFileState{Bytes: size, ModifiedNS: file.modified.UnixNano(), SHA256: digest},
		name: sync.key.blobName(digest)}
	scheduledBackupContents.add(sent.name)
	if sync.back.mends(file.path, digest) {
		if err := sync.store.RemoveAll(scheduledBackupBlobStorePath(sync.root, sent.name)); err != nil {
			scheduledBackupContents.done(sent.name, false)
			return replicaFileSent{}, err
		}
	}
	if scheduledBackupBlobExists(sync.store, sync.root, digest, size, sync.key) {
		return sent, nil
	}
	part, end := sync.sending.pace.part()
	defer end()
	count := func(bytes int) {
		sync.sending.readAt.Store(time.Now().UnixNano())
		part(bytes)
	}
	copied, _, err := copyScheduledBackupBlob(countingBackupStore{sync.store, count}, sync.root, path, sync.key, reading)
	if err == nil && copied != digest {
		err = errReplicaFileChanged
	}
	if err != nil {
		scheduledBackupContents.done(sent.name, false)
		return replicaFileSent{}, err
	}
	sent.copied = true
	return sent, nil
}

// reading reads a file on its way until ctx ends, keeping when it last did.
func (sending *replicaFilesSending) reading(ctx context.Context) func(io.Reader) io.Reader {
	sending.readAt.Store(time.Now().UnixNano())
	until := readerUntil(ctx)
	return func(source io.Reader) io.Reader {
		return replicaFileReader{Reader: until(source), readAt: &sending.readAt}
	}
}

type replicaFileReader struct {
	io.Reader
	readAt *atomic.Int64
}

func (reader replicaFileReader) Read(buffer []byte) (int, error) {
	reader.readAt.Store(time.Now().UnixNano())
	return reader.Reader.Read(buffer)
}

// list writes what got to the place, and the paths whose files are gone,
// into the replica's list and this server's log database, while the replica
// is still this server's. What isn't listed for a failure is looked for
// again at the next round.
func (sync *replicaFileSync) list(ctx context.Context, sent []replicaFileSent) (err error) {
	sending := &sync.sending
	named := false
	defer func() {
		for _, one := range sent {
			scheduledBackupContents.done(one.name, named)
		}
		if err != nil {
			sending.rest = 0
		}
	}()
	removed := slices.Concat(sending.removed, sending.lost)
	if len(sent) == 0 && len(removed) == 0 {
		return nil
	}
	piece := replicaFilesPiece{Format: replicaFilesFormat, Version: replicaFilesVersion, Removed: removed}
	updates := map[string]replicaFileState{}
	for _, one := range sent {
		updates[one.path] = one.state
		// One whose time alone changed is as the list says already.
		if !one.copied {
			listed, err := sync.sent.content(one.path)
			if err != nil {
				return err
			}
			if listed == one.state.SHA256 {
				continue
			}
		}
		entry := scheduledBackupEntry{Path: one.path, SHA256: one.state.SHA256, Bytes: one.state.Bytes}
		if sync.key != nil {
			entry.Blob = one.name
		}
		piece.Set = append(piece.Set, entry)
	}
	if len(piece.Set) > 0 || len(piece.Removed) > 0 {
		// The place first: gone and back between the two, it would show its
		// owner after an empty folder had shown the contents.
		if err := sync.guard(ctx); err != nil {
			return err
		}
		if err := sync.contentsHeld(piece.Set); err != nil {
			return err
		}
		sync.comparing.lists(piece.Set, piece.Removed)
		if err := sync.writePiece(piece, false); err != nil {
			return err
		}
		sync.sinceWhole++
	}
	named = true
	if err := errors.Join(sync.sent.remember(updates, sending.removed), sync.sent.markFiles(sending.lost, replicaFileLost)); err != nil {
		return err
	}
	sayReplicaFilesLost(sending.lost)
	sending.removed, sending.lost = nil, nil
	for _, path := range removed {
		delete(sending.waits, path)
	}
	for path := range updates {
		delete(sending.waits, path)
		delete(sending.failed, path)
	}
	if sync.sinceWhole >= replicaFilesWholeEvery {
		return sync.writeWhole(ctx)
	}
	return nil
}
