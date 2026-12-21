package app

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The data database's schema is large — some five hundred tables, fifteen
// hundred indexes and a thousand triggers, 850 KB of SQL (2026-11-14) — and a
// new connection reads all of it before its first statement, then compiles
// its statements afresh: about 240 ms a connection on a NAS-class server.
// The data's read pools open connections as they are asked for and close one
// left unused for three minutes (PocketBase's pool, and the read snapshots'
// as it), so the first visit after a start, and any visit after a few quiet
// minutes — the usual on a home server — opened several at once; SQLite as
// modernc builds it allocates behind one lock, so they took turns, and the
// reads waiting for them answered together 600–970 ms late (2026-11-14, NAS
// condition: an organization's people, notifications, a page's comments,
// backlinks and the page itself, each 1–36 ms on an open connection).
//
// So each of those pools keeps open as many connections as requests are
// worked on at once (request_admission.go), at most half the pool: they are
// opened one after another as the server starts, and taken and given back
// before the pool would close them. Connections beyond them still close
// after three idle minutes. What they hold stays within the memory plan,
// which sizes every connection's caches as if all were open (memory_plan.go).
//
// As the server starts, some twenty runners each read what they have to do,
// all at once, and each read pool opened a connection for every read that
// found none free — as many as the pool holds: 13–14 data connections in a
// 1 GiB container just started (2026-12-14), of which those beyond the kept
// ones closed three minutes later, the allocator keeping some of what they
// had held. So while the server starts, each pool opens no more connections
// than it keeps — the data's from before anything the start runs reads
// (Hold), the snapshots' from when it is opened (Start): the start's reads
// take turns on them, as many as requests are worked on at once, and a first
// visit finds them open. The keeper's next pass, a minute after it starts,
// gives each pool its whole size again. The keeper
// waits only a moment for a connection another read took first: a read
// waiting on another's would otherwise wait on the keeper in turn, and
// nothing would give the pool its size back.

const (
	readConnectionsKeepEvery = time.Minute
	// How long the keeper waits for a connection someone else took first.
	readConnectionsTakeWait = 100 * time.Millisecond
)

type readConnectionsKeeper struct {
	app core.App

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	// held are the pools held to what they keep as the server starts.
	held []readPoolHeld
}

func newReadConnectionsKeeper(app core.App) *readConnectionsKeeper {
	return &readConnectionsKeeper{app: app}
}

// Hold holds the read pools open so far to the connections they keep, as
// the server starts and before anything it starts reads.
func (keeper *readConnectionsKeeper) Hold() {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if keeper.cancel != nil {
		return
	}
	for _, pool := range dataReadPools(keeper.app) {
		if !slices.ContainsFunc(keeper.held, func(held readPoolHeld) bool { return held.pool == pool }) {
			keeper.held = append(keeper.held, holdReadPoolToKept(pool)...)
		}
	}
}

// Start holds the pools opened since Hold too, and keeps their
// connections open.
func (keeper *readConnectionsKeeper) Start() {
	keeper.Hold()
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if keeper.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	keeper.cancel = cancel
	keeper.done = make(chan struct{})
	// The pools held at the start are let go once, by the loop's first run —
	// or, should a defect stop that one first, by the run after it.
	held := keeper.held
	go runGuardedLoop(ctx, keeper.app, "read connections keeper", keeper.done, func(ctx context.Context, done chan struct{}) {
		keeper.run(ctx, done, &held)
	})
}

func (keeper *readConnectionsKeeper) Shutdown(ctx context.Context) error {
	keeper.mu.Lock()
	cancel, done := keeper.cancel, keeper.done
	keeper.cancel, keeper.done = nil, nil
	keeper.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("keeping read connections open: %w", ctx.Err())
	}
}

func (keeper *readConnectionsKeeper) run(ctx context.Context, done chan struct{}, held *[]readPoolHeld) {
	defer close(done)
	for {
		// Past the critical mark it opens none: the server lets go of the
		// idle ones then (memory_critical_let_go.go).
		for _, pool := range dataReadPools(keeper.app) {
			if !memoryCritical() {
				keepReadConnectionsOpen(ctx, pool, readPoolSize(pool, *held))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(readConnectionsKeepEvery):
		}
		for _, pool := range *held {
			pool.release()
		}
		*held = nil
	}
}

// dataReadPools are the data database's read pools: PocketBase's and the
// read snapshots' (read_snapshot.go).
func dataReadPools(app core.App) []*sql.DB {
	pools := []*sql.DB{}
	if db, ok := app.ConcurrentDB().(*dbx.DB); ok && db != nil {
		pools = append(pools, db.DB())
	}
	if db, ok := app.Store().Get(readSnapshotPoolStoreKey).(*dbx.DB); ok && db != nil {
		pools = append(pools, db.DB())
	}
	return pools
}

// readPoolHeld is a pool held to the connections it keeps while the server
// starts, and its own size.
type readPoolHeld struct {
	pool *sql.DB
	size int
}

// holdReadPoolToKept holds a pool to the connections it keeps: none when
// it keeps no fewer than it holds.
func holdReadPoolToKept(pool *sql.DB) []readPoolHeld {
	size := pool.Stats().MaxOpenConnections
	if keep := readConnectionsKept(size); keep <= 0 || keep >= size {
		return nil
	}
	pool.SetMaxOpenConns(readConnectionsKept(size))
	return []readPoolHeld{{pool: pool, size: size}}
}

// release gives a held pool its whole size again. Holding it to fewer
// connections held its idle ones to as few, and each data read pool keeps
// idle as many as it opens (app.go, read_snapshot.go).
func (held readPoolHeld) release() {
	held.pool.SetMaxOpenConns(held.size)
	held.pool.SetMaxIdleConns(held.size)
}

// readPoolSize is a pool's own size, held to fewer or not.
func readPoolSize(pool *sql.DB, held []readPoolHeld) int {
	for _, each := range held {
		if each.pool == pool {
			return each.size
		}
	}
	return pool.Stats().MaxOpenConnections
}

// keepReadConnectionsOpen takes the connections a pool of a size keeps all
// at once, opening those it lacks one after another, and gives them back:
// each one's three minutes start again. A pool busy past them is left as it
// is — its connections are open and in use — and so are those the pool has
// no room to give or open more of: the keeper waits no longer than
// readConnectionsTakeWait for one taken first.
func keepReadConnectionsOpen(ctx context.Context, pool *sql.DB, size int) {
	stats := pool.Stats()
	keep := readConnectionsKept(size)
	if keep <= 0 || stats.InUse+keep > size {
		return
	}
	held := make([]*sql.Conn, 0, keep)
	defer func() {
		for _, conn := range held {
			_ = conn.Close()
		}
	}()
	for len(held) < keep {
		if stats := pool.Stats(); stats.Idle == 0 && stats.MaxOpenConnections > 0 && stats.OpenConnections >= stats.MaxOpenConnections {
			return
		}
		taking, cancel := context.WithTimeout(ctx, readConnectionsTakeWait)
		conn, err := pool.Conn(taking)
		cancel()
		if err != nil {
			return
		}
		held = append(held, conn)
	}
}

// readConnectionsKept is how many connections a pool of a size keeps open:
// as many as requests are worked on at once, at most half the pool.
func readConnectionsKept(size int) int {
	return min(cap(requestAdmissionSlots), size/2)
}
