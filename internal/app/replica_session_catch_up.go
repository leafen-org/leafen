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
		behindSince := replicationStatusOfRunner(session.runner).BehindSince
		if !session.behind() || behindSince.IsZero() || sinceBoth(behindSince, now) < replicaCatchUpEvery {
			return
		}
	}
	catching.tried = now
	catching.going.Store(true)
	catching.wait.Add(1)
	go func() {
		defer catching.wait.Done()
		defer catching.going.Store(false)
		if err := session.database.Replica.Sync(ctx); err != nil && ctx.Err() == nil {
			session.runner.app.Logger().Warn("replica: couldn't send the changes that waited", "error", err)
		}
	}()
}
