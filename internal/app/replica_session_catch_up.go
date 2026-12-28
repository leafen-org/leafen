package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/benbjohnson/litestream"
)

// A replica catching up once its place answers again. Litestream tries a
// failed send again after a wait twice as long as the one before, up to five
// minutes: a place back after a minute or two had the database's changes go
// out only minutes later, and until then the replica stayed behind and
// administrators were told replication had stopped, its band still up long
// after there was nothing to do. A session whose place answers again as this
// server's — the owner read back before the tick — sends what waits at once,
// apart from the tick, which goes on meanwhile.

// replicaCatchUpEvery is how often a session may send what waits itself: when
// a send failed, or when the replica stays behind this long.
const replicaCatchUpEvery = 5 * time.Second

// replicaCatchUp is a session's sending of what waits.
type replicaCatchUp struct {
	going atomic.Bool
	tried time.Time
	wait  sync.WaitGroup
}

// catchUp sends the database's changes that wait, unless one is on its way,
// one was tried lately, or none waits for a failure or a while.
func (session *replicationSession) catchUp(ctx context.Context, now time.Time) {
	catching := &session.catching
	if catching.going.Load() || sinceBoth(catching.tried, now) < replicaCatchUpEvery {
		return
	}
	if session.client.lastError() == nil {
		since := session.databaseBehind()
		if since.IsZero() || sinceBoth(since, now) < replicaCatchUpEvery || !session.behind() {
			return
		}
	}
	catching.tried = now
	catching.going.Store(true)
	catching.wait.Add(1)
	go func() {
		defer catching.wait.Done()
		defer catching.going.Store(false)
		// A defect in sending is its error (panic_guard.go).
		if err := guardedError(session.runner.app, "replica catch-up", func() error {
			failures := []error{}
			for _, database := range session.databases() {
				if replicaDatabaseBehind(database) {
					failures = append(failures, database.Replica.Sync(ctx))
				}
			}
			return errors.Join(failures...)
		}); err != nil && ctx.Err() == nil {
			session.runner.app.Logger().Warn("replica: couldn't send the changes that waited", "error", err)
		}
	}()
}

// replicaLeft is what a replica that starts hasn't got yet: the databases none
// of which is there, each with how large it is and how much of a hundred has
// gone, and the files.
type replicaLeft struct {
	databases []replicaDatabaseLeft
	files     replicaFilesLeft
}

type replicaDatabaseLeft struct {
	name    string
	bytes   int64
	percent int
}

// went is whether a database was in the replica whole once. Where Litestream has
// got to of it doesn't say: it forgets that with each failure.
func (session *replicationSession) went(name string) bool {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	return session.wentOnce[name]
}

// staysSince is since when a change waits of a database none of which is on its
// way, zero for none: the first copy of a large one takes minutes on a slow
// line, and to be put together on a slow disk before that. Between the two, and
// as it got there, nothing of it moves for a moment.
func (session *replicationSession) staysSince() time.Time {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	since := time.Time{}
	for _, waits := range session.waiting {
		if stays := later(waits.noted, waits.moved); !waits.going && (since.IsZero() || stays.Before(since)) {
			since = stays
		}
	}
	return since
}

// replicaDatabaseWay is whether something of a database goes to the replica
// now, or is being put together to go, and when it last moved; nothing is that
// it can't be put together.
type replicaDatabaseWay struct {
	going, nothing bool
	moved          time.Time
}

func replicaDatabaseOnItsWay(database *litestream.DB, now time.Time) replicaDatabaseWay {
	way := replicaDatabaseWay{}
	if client, ok := database.Replica.Client.(*replicaStoreClient); ok {
		if moved := client.changeAt.Load(); moved > 0 {
			way = replicaDatabaseWay{going: client.onItsWay(now), moved: time.Unix(0, moved)}
		}
	}
	if way.going {
		return way
	}
	if database.StageError() != nil {
		// What is tried again on a disk still full isn't on its way, nor was
		// what came to nothing.
		return replicaDatabaseWay{nothing: true}
	}
	making, err := filepath.Glob(filepath.Join(database.LTXLevelDir(0), "*.tmp"))
	if err != nil {
		return way
	}
	for _, path := range making {
		if info, err := os.Stat(path); err == nil && now.Sub(info.ModTime()) < replicaFailingAfter {
			way = replicaDatabaseWay{going: true, moved: later(way.moved, info.ModTime())}
		}
	}
	return way
}

// databasesLeft are the databases of which nothing is there yet.
func (session *replicationSession) databasesLeft() []replicaDatabaseLeft {
	left := []replicaDatabaseLeft{}
	for _, database := range session.databases() {
		if session.went(filepath.Base(database.Path())) {
			continue
		}
		one := replicaDatabaseLeft{name: filepath.Base(database.Path())}
		if info, err := os.Stat(database.Path()); err == nil {
			one.bytes = info.Size()
		}
		if client, ok := database.Replica.Client.(*replicaStoreClient); ok {
			one.percent = client.percentGone()
		}
		left = append(left, one)
	}
	return left
}
