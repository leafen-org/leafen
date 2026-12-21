package app

import (
	"context"
	"database/sql"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A server sitting idle gives back the memory its last work left it
// holding. Each data connection keeps the pages it read and wrote in its
// own page cache, up to its share of the plan (memory_plan.go), for as long
// as it stays open — and a server keeps several open while idle
// (sqlite_read_connections_kept.go); the Go runtime keeps the heap it freed
// for reuse, up to about its next collection's goal, and gives back what
// lies beyond only little by little. Neither is needed while nothing
// happens: the pages are still the system's file cache, read again through
// the memory map or the log as they are next asked for, and the next work
// takes the heap again as it needs. So once the server has gone a minute
// at no more than its steady pace — what it allocates while nothing but its
// clocks, checks and open screens ask of it — after work, each open data
// connection empties its page cache and the runtime returns its free heap,
// once a quiet spell.
//
// The steady pace is the server's own, read from its last minutes: its
// clocks and checks allocate a few MB a minute, and each screen open on it
// asks every quarter minute or so whether anything changed, a third of a MB
// a time, so a server a handful of people keep a page open on allocated
// past a fixed trickle in most half minutes, and gave nothing back all day
// after a burst of work. A half minute counts as quiet at up to twice the
// steady pace (and always under memoryIdleTrickle), and as work past four
// times it; between the two it is neither, and only work makes the next
// quiet spell release again, so a pace that wavers doesn't release over and
// over. The steady pace counts up to memoryIdleSteadyMost: past it, what
// the server does is work, not screens asking.

const (
	memoryIdleLook    = 30 * time.Second
	memoryIdleTrickle = 8 << 20
	memoryIdleLooks   = 2
	// memoryIdleHistory is how many half minutes the steady pace is read
	// from: their median, so a burst or two doesn't move it.
	memoryIdleHistory = 10
	// memoryIdleSteadyMost is the most a steady pace counts at, a few
	// hundred open screens' asking.
	memoryIdleSteadyMost = 64 << 20
)

// releaseMemoryWhenIdle looks every memoryIdleLook at what the server
// allocated, until ctx ends as the server stops.
func releaseMemoryWhenIdle(ctx context.Context, app core.App) {
	allocated := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}}
	metrics.Read(allocated)
	last := allocated[0].Value.Uint64()
	quiet, released := 0, false
	paces := &memoryIdlePaces{}
	look := time.NewTicker(memoryIdleLook)
	defer look.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-look.C:
		}
		metrics.Read(allocated)
		now := allocated[0].Value.Uint64()
		grew := now - last
		last = now
		switch paces.took(grew) {
		case memoryIdleWork:
			quiet, released = 0, false
			continue
		case memoryIdleBusier:
			quiet = 0
			continue
		}
		if quiet++; quiet < memoryIdleLooks || released {
			continue
		}
		released = true
		releaseIdleConnectionPages(ctx, app)
		debug.FreeOSMemory()
		// What the release itself allocated isn't work.
		metrics.Read(allocated)
		last = allocated[0].Value.Uint64()
	}
}

// memoryIdlePaces are what the server allocated in its last half minutes.
type memoryIdlePaces struct {
	grew [memoryIdleHistory]uint64
	at   int
}

type memoryIdleSpell int

const (
	memoryIdleQuiet memoryIdleSpell = iota
	memoryIdleBusier
	memoryIdleWork
)

// took says what a half minute that allocated grew was, against the steady
// pace of those before it, and keeps it among them.
func (paces *memoryIdlePaces) took(grew uint64) memoryIdleSpell {
	sorted := paces.grew
	slices.Sort(sorted[:])
	steady := min(sorted[len(sorted)/2], memoryIdleSteadyMost)
	paces.grew[paces.at%len(paces.grew)] = grew
	paces.at++
	switch {
	case grew > max(memoryIdleTrickle, 4*steady):
		return memoryIdleWork
	case grew > max(memoryIdleTrickle, 2*steady):
		return memoryIdleBusier
	}
	return memoryIdleQuiet
}

// releaseIdleConnectionPages empties the page cache of each data connection
// open and idle: the read pools' and the write connection's.
func releaseIdleConnectionPages(ctx context.Context, app core.App) {
	for _, pool := range dataReadPools(app) {
		releaseIdlePoolPages(ctx, pool)
	}
	// The write connection, lent to one writer at a time: idle, it is free.
	_, _ = app.NonconcurrentDB().NewQuery("PRAGMA shrink_memory").WithContext(ctx).Execute()
}

// releaseIdlePoolPages takes the idle connections a pool keeps open all at
// once, so each is a different one, and empties each one's page cache. A
// pool gives the ones last used first — those its keeper takes each minute
// (sqlite_read_connections_kept.go) — so the others, left untouched, still
// close after their idle minutes; it opens none.
func releaseIdlePoolPages(ctx context.Context, pool *sql.DB) {
	stats := pool.Stats()
	idle := min(readConnectionsKept(stats.MaxOpenConnections), stats.Idle)
	held := make([]*sql.Conn, 0, idle)
	defer func() {
		for _, conn := range held {
			_ = conn.Close()
		}
	}()
	for len(held) < idle {
		if stats := pool.Stats(); stats.Idle == 0 {
			return
		}
		conn, err := pool.Conn(ctx)
		if err != nil {
			return
		}
		held = append(held, conn)
	}
	for _, conn := range held {
		// Only memory: a connection that keeps its pages works as before.
		_, _ = conn.ExecContext(ctx, "PRAGMA shrink_memory")
	}
}
