package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"sync/atomic"
	"time"
)

// A place that takes a connection and answers nothing — a NAS whose disk
// hangs, a server behind a proxy that went on — keeps a request waiting for
// as long as the place's client lets it (WebDAV's ten minutes,
// webdavBackupStill; a mounted folder without end). The session's turn asks
// the place, so the replica's state was said from before the request the
// whole time: "running, 0 seconds behind" while nothing went, and no
// administrator told. A start or a turn is waited for here instead, beside
// the place: what waits counts on the screen meanwhile, and a place that
// answered nothing for replicaSilentAfter is in trouble since then, as one
// that refuses is.

const (
	// replicaSilentAfter is how long a place may answer nothing at all to a
	// start or a turn that waits for it, nothing sent to it moving either,
	// before it counts as not answering.
	replicaSilentAfter = 10 * time.Second
	// replicaWaitingLook is how often the state is said anew meanwhile.
	replicaWaitingLook = 2 * time.Second
	// replicaBeatWait is how long a beat waits for its place before it goes
	// on without it (beatOnce): well under replicaPauseAfter, so a primary
	// whose place is silent asks its standby directly in time.
	replicaBeatWait = 2 * time.Second
)

// errReplicaPlaceSilent is a place that takes requests and answers none.
var errReplicaPlaceSilent = errors.New("the replica's place takes requests and answers none")

// replicaPlaceHeard is when the replica's place last answered anything.
type replicaPlaceHeard struct {
	at atomic.Int64
	// excused counts what takes its time with nothing to hear: a folder being
	// removed, which a place may take minutes over in one answer, and the
	// start's own wait (startSession).
	excused atomic.Int32
	// came is how many bytes of its files were read.
	came atomic.Int64
}

// excuse has the place count as answering until the returned call.
func (heard *replicaPlaceHeard) excuse() func() {
	heard.excused.Add(1)
	return func() {
		heard.now()
		heard.excused.Add(-1)
	}
}

func (heard *replicaPlaceHeard) now() { heard.at.Store(time.Now().UnixNano()) }

// silentSince is since when the place answered nothing to one waiting since began.
func (heard *replicaPlaceHeard) silentSince(began, now time.Time) time.Time {
	if heard.excused.Load() > 0 {
		return now
	}
	if at := time.Unix(0, heard.at.Load()); at.After(began) {
		return at
	}
	return began
}

// over is a store whose answers are heard.
func (heard *replicaPlaceHeard) over(store scheduledBackupStore) scheduledBackupStore {
	return heardBackupStore{store, heard}
}

func (heard *replicaPlaceHeard) answer(err error) error {
	if err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrExist) {
		heard.now()
	}
	return err
}

type heardBackupStore struct {
	scheduledBackupStore
	heard *replicaPlaceHeard
}

func (store heardBackupStore) MakeDir(path string) error {
	return store.heard.answer(store.scheduledBackupStore.MakeDir(path))
}

func (store heardBackupStore) Create(path string) (io.WriteCloser, error) {
	writer, err := store.scheduledBackupStore.Create(path)
	return writer, store.heard.answer(err)
}

func (store heardBackupStore) Open(path string) (io.ReadCloser, error) {
	reader, err := store.scheduledBackupStore.Open(path)
	if store.heard.answer(err) != nil {
		return nil, err
	}
	return heardBackupReader{reader, store.heard}, nil
}

// heardBackupReader is a file as it comes from the place.
type heardBackupReader struct {
	io.ReadCloser
	heard *replicaPlaceHeard
}

func (reader heardBackupReader) Read(buffer []byte) (int, error) {
	read, err := reader.ReadCloser.Read(buffer)
	if read > 0 {
		reader.heard.now()
		reader.heard.came.Add(int64(read))
	}
	return read, err
}

func (store heardBackupStore) Stat(path string) (scheduledBackupStoreEntry, error) {
	entry, err := store.scheduledBackupStore.Stat(path)
	return entry, store.heard.answer(err)
}

func (store heardBackupStore) Rename(from, to string) error {
	return store.heard.answer(store.scheduledBackupStore.Rename(from, to))
}

func (store heardBackupStore) List(path string) ([]scheduledBackupStoreEntry, error) {
	entries, err := store.scheduledBackupStore.List(path)
	return entries, store.heard.answer(err)
}

func (store heardBackupStore) RemoveAll(path string) error {
	defer store.heard.excuse()()
	return store.scheduledBackupStore.RemoveAll(path)
}

func (store heardBackupStore) Replace(path string, content []byte) error {
	return store.heard.answer(store.scheduledBackupStore.Replace(path, content))
}

// Close lets the place go (closeScheduledBackupStore).
func (store heardBackupStore) Close() error {
	closeScheduledBackupStore(store.scheduledBackupStore)
	return nil
}

// errReplicaPlaceAnew is a start or a turn whose place answers anew but not
// what it was asked before.
var errReplicaPlaceAnew = errors.New("the replica's place answers again, but not what it was asked before")

// replicaPlaceWait is what a start or a turn says while its place keeps it.
type replicaPlaceWait struct {
	where  string
	stored storedScheduledBackup
	// silentSince is since when the place answered nothing, silent says that
	// it hasn't since then, and going what goes on while it isn't silent.
	silentSince func(now time.Time) time.Time
	silent      func(since time.Time)
	going       func()
	// cut ends what the place was asked.
	cut func()
}

// besidePlace runs a start or a turn, which asks the replica's place, and
// says meanwhile how the place keeps it. A place silent for
// replicaFailingAfter is asked anew, on a connection of its own: one that
// answers that is back and lost what it was asked before, so the work is cut
// short, to be begun again, rather than waiting for an answer that won't
// come. Else the work goes on until it ends, the runner's end ending the
// place for it (replica_session_stop.go).
func (runner *replicationRunner) besidePlace(ctx context.Context, wait replicaPlaceWait, work func() error) error {
	done, back := make(chan error, 1), make(chan bool, 1)
	// A defect in it is its error (panic_guard.go).
	go func() { done <- guardedError(runner.app, wait.where, work) }()
	look := time.NewTicker(replicaWaitingLook)
	defer look.Stop()
	asking, cut := false, false
	for {
		select {
		case err := <-done:
			if cut {
				return errors.Join(errReplicaPlaceAnew, err)
			}
			return err
		case answered := <-back:
			asking = false
			if answered && !cut && ctx.Err() == nil && time.Since(wait.silentSince(time.Now())) >= replicaFailingAfter {
				runner.app.Logger().Warn("replica: the place answers again, but not what it was asked before; asking it again")
				cut = true
				wait.cut()
			}
		case now := <-look.C:
			if ctx.Err() != nil || cut {
				continue
			}
			since := wait.silentSince(now)
			if now.Sub(since) < replicaSilentAfter {
				wait.going()
				continue
			}
			wait.silent(since)
			if now.Sub(since) >= replicaFailingAfter && !asking {
				asking = true
				go func() { back <- runner.placeAnswers(ctx, wait.stored) }()
			}
		}
	}
}

// placeAnswers is whether the place answers a small question now.
func (runner *replicationRunner) placeAnswers(ctx context.Context, stored storedScheduledBackup) bool {
	ctx, end := context.WithTimeout(ctx, replicaSilentAfter)
	defer end()
	err := guardedError(runner.app, "replica place ask", func() error {
		store, err := openScheduledBackupStore(ctx, runner.app, stored)
		if err != nil {
			return err
		}
		defer closeScheduledBackupStore(store)
		_, err = store.Stat(scheduledBackupStoreJoin(replicaRoot(), replicaOwnerName))
		return err
	})
	return err == nil || errors.Is(err, fs.ErrNotExist)
}

// turn is the session's turn, what the screen shows going on while its place
// keeps it waiting.
func (runner *replicationRunner) turn(ctx context.Context, session *replicationSession, stored storedScheduledBackup) error {
	began := time.Now()
	return runner.besidePlace(ctx, replicaPlaceWait{where: "replica turn", stored: stored, cut: session.ending.end, silent: runner.placeSilent,
		silentSince: func(now time.Time) time.Time { return session.silentSince(began, now) },
		going: func() {
			// A turn that waits brings no news of trouble ending.
			if replicationStatusOfRunner(runner).TroubleSince.IsZero() {
				runner.observe(session, nil)
			}
		},
	}, func() error { return session.tick(ctx) })
}

// start is startSession, the place not answering it said meanwhile.
func (runner *replicationRunner) start(ctx context.Context, stored storedScheduledBackup) (session *replicationSession, err error) {
	began, heard := time.Now(), &replicaPlaceHeard{}
	// The session's place ends with this context too, so it outlives the start.
	ctx, cut := context.WithCancel(ctx)
	err = runner.besidePlace(ctx, replicaPlaceWait{where: "replica start", stored: stored, cut: cut, silent: runner.placeSilent, going: func() {},
		silentSince: func(now time.Time) time.Time { return heard.silentSince(began, now) },
	}, func() (err error) {
		session, err = runner.startSession(ctx, stored, heard)
		return err
	})
	if err != nil && session != nil {
		// Begun just as it was cut short: its place has ended.
		session.close()
		session = nil
	}
	if err != nil {
		cut()
	}
	return session, err
}

// placeSilent notes a place that has answered nothing since then: what
// changes since waits for it at least that long.
func (runner *replicationRunner) placeSilent(since time.Time) {
	runner.setStatus(func(status *replicationStatus) {
		if status.BehindSince.IsZero() {
			status.BehindSince = since
		}
		if status.TroubleSince.IsZero() {
			status.TroubleSince = since
		}
	})
	runner.failed(errReplicaPlaceSilent)
}

// silentSince is since when nothing came from the place nor went to it, to a
// turn waiting since began.
func (session *replicationSession) silentSince(began, now time.Time) time.Time {
	since := session.heard.silentSince(began, now)
	for _, moved := range []int64{session.client.movedAt.Load(), session.files.sending.readAt.Load()} {
		if at := time.Unix(0, moved); at.After(since) {
			since = at
		}
	}
	return since
}

// replicaPlaceBeat is the part of a beat that asks the place: whose the
// replica is, the standby's beat, and this server's own.
type replicaPlaceBeat struct {
	paused bool
	err    error
}

// placeBeat does that part, waited for at most replicaBeatWait: one still
// waiting for its place then goes on beside the beats, none other begun
// before it ends, and the beat goes on without the place. Held by it, a
// paired primary whose place took its requests and answered none didn't ask
// its standby either, and stopped taking changes for as long.
func (session *replicationSession) placeBeat(ctx context.Context, now time.Time) replicaPlaceBeat {
	if session.placeBeating == nil {
		asked := make(chan replicaPlaceBeat, 1)
		session.placeBeating = asked
		session.catching.wait.Go(func() {
			beat := replicaPlaceBeat{err: errReplicaPlaceSilent}
			// A defect in it is logged; the next beat asks again (panic_guard.go).
			runGuarded(session.runner.app, "replica place beat", func() {
				err := session.guard(ctx)
				says := replicaBeatSays{joinToken: replicaJoinTokenNow(session.runner.app.DataDir()), reach: pairReach(session.runner.app), waiting: session.filesLeft(now),
					behind: session.behindFor(replicaSendingSaid, now), histories: dataHistories(session.runner.app), sent: session.sentUpTo(), listed: session.files.lastPiece()}
				beat = replicaPlaceBeat{err: err, paused: session.runner.lease.beatIfDue(session.store, session.holder, says, now, err == nil)}
			})
			asked <- beat
		})
	}
	wait := time.NewTimer(replicaBeatWait)
	defer wait.Stop()
	select {
	case beat := <-session.placeBeating:
		session.placeBeating = nil
		return beat
	case <-wait.C:
	case <-ctx.Done():
	}
	return replicaPlaceBeat{err: errReplicaPlaceSilent, paused: session.runner.lease.settle(time.Now())}
}
