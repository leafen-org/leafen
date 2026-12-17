package app

import (
	"context"
	"database/sql"
	"runtime/debug"
	"runtime/metrics"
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
// takes the heap again as it needs. So once the server has allocated no
// more than a trickle for a minute — its clocks and checks allocate under
// 2 MB in half a minute, a page's visit tens of MB — each open data
// connection empties its page cache and the runtime returns its free heap,
// once a quiet spell.

const (
	memoryIdleLook    = 30 * time.Second
	memoryIdleTrickle = 8 << 20
	memoryIdleLooks   = 2
)

// releaseMemoryWhenIdle looks every memoryIdleLook at what the server
// allocated, until ctx ends as the server stops.
func releaseMemoryWhenIdle(ctx context.Context, app core.App) {
	allocated := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}}
	metrics.Read(allocated)
	last := allocated[0].Value.Uint64()
	quiet, released := 0, false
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
		if grew > memoryIdleTrickle {
			quiet, released = 0, false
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
