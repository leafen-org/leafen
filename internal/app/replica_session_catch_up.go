package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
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
		if !session.behind() || since.IsZero() || sinceBoth(since, now) < replicaCatchUpEvery {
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

// noteDatabaseBehind keeps, turn by turn, since when the change waiting
// longest waits, of the documents' database and of each service's: a database
// that changes all the time is behind whenever it is looked at, and each of its
// changes there within a second, which is no replica staying behind. It answers
// since when, zero with none.
func (session *replicationSession) noteDatabaseBehind(now time.Time) time.Time {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	longest, waiting := time.Time{}, map[*litestream.DB]replicaWaiting{}
	for _, database := range session.databases() {
		if database.Replica.Pos().TXID > 0 {
			session.wentOnce[filepath.Base(database.Path())] = true
		}
		if !replicaDatabaseBehind(database) {
			continue
		}
		waits, before := session.waiting[database]
		if !before || database.Replica.Pos().TXID >= waits.to {
			if local, err := database.Pos(); err == nil || !before {
				waits = replicaWaiting{since: now, to: local.TXID}
			}
		}
		waiting[database] = waits
		if longest.IsZero() || waits.since.Before(longest) {
			longest = waits.since
		}
	}
	session.waiting, session.databaseBehindSince = waiting, longest
	return longest
}

// replicaWaiting is since when a database's change waits, and the transaction
// up to which it was then.
type replicaWaiting struct {
	since time.Time
	to    ltx.TXID
}

// databaseBehind is since when the database's change waiting longest waits,
// as last noted, zero with none.
func (session *replicationSession) databaseBehind() time.Time {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	return session.databaseBehindSince
}

// behindFor are the databases with a change that has waited for so long, each
// with the transaction that waits, as last noted.
func (session *replicationSession) behindFor(long time.Duration, now time.Time) map[string]uint64 {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	var behind map[string]uint64
	for database, waits := range session.waiting {
		if waits.to == 0 || sinceBoth(waits.since, now) < long {
			continue
		}
		if behind == nil {
			behind = map[string]uint64{}
		}
		behind[filepath.Base(database.Path())] = uint64(waits.to)
	}
	return behind
}

// behind is whether a database has changes the replica lacks, the documents' or
// a service's.
func (session *replicationSession) behind() bool {
	return slices.ContainsFunc(session.databases(), replicaDatabaseBehind)
}

// databases are those the session sends.
func (session *replicationSession) databases() []*litestream.DB {
	return append([]*litestream.DB{session.database}, session.services.sent()...)
}

// replicaDatabaseBehind is whether a database has changes its replica lacks. One
// not yet readied to be sent, as a session's first moments find a new
// replica's, has all of itself to send: taken for there, the replica was said to
// be running, 0 seconds behind, before any of the database had gone — a large
// one of a service's for minutes, of which a restore meanwhile brought nothing.
func replicaDatabaseBehind(database *litestream.DB) bool {
	local, err := database.Pos()
	if err != nil || local.TXID == 0 {
		return true
	}
	return database.Replica.Pos().TXID < local.TXID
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
// line, and to be put together on a slow disk before that.
func (session *replicationSession) staysSince(now time.Time) time.Time {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	since := time.Time{}
	for database, waits := range session.waiting {
		if (since.IsZero() || waits.since.Before(since)) && !replicaDatabaseOnItsWay(database, now) {
			since = waits.since
		}
	}
	return since
}

// replicaDatabaseOnItsWay is whether something of a database goes to the
// replica now, or is being put together to go.
func replicaDatabaseOnItsWay(database *litestream.DB, now time.Time) bool {
	if client, ok := database.Replica.Client.(*replicaStoreClient); ok && client.onItsWay(now) {
		return true
	}
	making, err := filepath.Glob(filepath.Join(database.LTXLevelDir(0), "*.tmp"))
	if err != nil {
		return false
	}
	return slices.ContainsFunc(making, func(path string) bool {
		info, err := os.Stat(path)
		return err == nil && now.Sub(info.ModTime()) < replicaFailingAfter
	})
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
