package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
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
			return session.database.Replica.Sync(ctx)
		}); err != nil && ctx.Err() == nil {
			session.runner.app.Logger().Warn("replica: couldn't send the changes that waited", "error", err)
		}
	}()
}

// noteDatabaseBehind keeps, turn by turn, since when the database's change
// waiting longest waits: a database that changes all the time is behind
// whenever it is looked at, and each of its changes there within a second,
// which is no replica staying behind. It answers since when, zero with none.
func (session *replicationSession) noteDatabaseBehind(now time.Time) time.Time {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	if !session.behind() {
		session.databaseBehindSince, session.databaseWaits = time.Time{}, 0
		return time.Time{}
	}
	if !session.databaseBehindSince.IsZero() && session.database.Replica.Pos().TXID < session.databaseWaits {
		return session.databaseBehindSince
	}
	local, err := session.database.Pos()
	if err != nil && !session.databaseBehindSince.IsZero() {
		return session.databaseBehindSince
	}
	session.databaseBehindSince, session.databaseWaits = now, local.TXID
	return now
}

// databaseBehind is since when the database's change waiting longest waits,
// as last noted, zero with none.
func (session *replicationSession) databaseBehind() time.Time {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	return session.databaseBehindSince
}

// behind is whether the database has changes the replica lacks. One not yet
// readied to be sent, as a session's first moments find a new replica's, has
// all of itself to send: taken for there, the replica was said to be running,
// 0 seconds behind, before any of the database had gone.
func (session *replicationSession) behind() bool {
	local, err := session.database.Pos()
	if err != nil || local.TXID == 0 {
		return true
	}
	return session.database.Replica.Pos().TXID < local.TXID
}
