package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A primary whose standby followed it as it stopped doesn't know, starting
// again, whether the standby took over meanwhile, until the place both see says
// whose the replica is. It took changes from its first moment and paused only
// 10 seconds on with no answer, so what it took by then was lost where the
// standby had taken over. A change that comes before the place has answered
// waits for it now, and is taken then, or told where the data is; with no
// answer in 10 seconds the server pauses as before, and says so.

// replicaStartHold is a start whose replica's owner isn't known yet.
type replicaStartHold struct {
	known chan struct{}
	once  sync.Once
	// by is when one still not known pauses the server.
	by time.Time
}

// holdAtStart has the server's first changes wait where a standby followed it.
func (runner *replicationRunner) holdAtStart() {
	dataDir, holder := runner.app.DataDir(), replicaHolder{}
	raw, err := os.ReadFile(filepath.Join(dataDir, replicaHolderName))
	if err != nil || json.Unmarshal(raw, &holder) != nil || !holder.Paired || readReplicaFence(dataDir) != nil {
		return
	}
	runner.hold.Store(&replicaStartHold{known: make(chan struct{}), by: time.Now().Add(replicaPauseAfter)})
}

// ownerKnown lets go of what waits: the server holds its replica, has none, or
// found it another's.
func (runner *replicationRunner) ownerKnown() {
	if hold := runner.hold.Load(); hold != nil {
		hold.once.Do(func() { close(hold.known) })
		runner.hold.Store(nil)
	}
}

// unknownTooLong is whether the owner is still not known once it should be.
func (runner *replicationRunner) unknownTooLong(now time.Time) bool {
	hold := runner.hold.Load()
	return hold != nil && !now.Before(hold.by)
}

// replicaHoldOf is what this server's changes wait for, nil for nothing.
func replicaHoldOf(app core.App) *replicaStartHold {
	if app == nil {
		return nil
	}
	runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner)
	if !ok {
		return nil
	}
	return runner.hold.Load()
}

// replicaOwnerUnknown is whether a change waits here.
func replicaOwnerUnknown(app core.App) bool {
	return replicaHoldOf(app) != nil
}

// awaitReplicaOwner waits, for a change, until the replica's owner is known, or
// the server pauses for not knowing it, or ctx ends.
func awaitReplicaOwner(ctx context.Context, app core.App) {
	hold := replicaHoldOf(app)
	if hold == nil {
		return
	}
	left := time.NewTimer(time.Until(hold.by))
	defer left.Stop()
	select {
	case <-hold.known:
	case <-left.C:
	case <-ctx.Done():
	}
}
