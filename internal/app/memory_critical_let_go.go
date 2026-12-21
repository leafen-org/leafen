package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"runtime/debug"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Past the critical mark people's requests wait until the memory is back a
// little under it (memory_pressure.go). What the server holds while nothing
// goes in must not keep it there (2026-12-20: in a 256 MiB container after
// four agents at once, the server held 187 MiB of its own while idle, over
// the 185.6 MiB it lets people in again under, and refused them for good —
// some 110 MiB of it outside the Go runtime, in the data connections it
// kept open, each with the database's schema and the statements it keeps
// compiled, which emptying their page caches leaves). So once the memory
// has stayed past the critical mark for memoryCriticalLetGoAfter, the server
// closes every data connection open and idle — the read pools', the read
// snapshots', the SQL queries' and the write connection while no one writes
// — and gives back what the Go runtime holds free, again each
// memoryCriticalLetGoEvery while it stays there; meanwhile the keeper of the
// kept connections opens none (sqlite_read_connections_kept.go). The next
// requests open what they need, as after a start.

const (
	memoryCriticalLook       = 2 * time.Second
	memoryCriticalLetGoAfter = 5 * time.Second
	memoryCriticalLetGoEvery = 30 * time.Second
)

// watchMemoryCritical looks at the memory every memoryCriticalLook, whether
// requests come or not, until ctx ends as the server stops.
func watchMemoryCritical(ctx context.Context, app core.App, controller *memoryPressureController) {
	look := time.NewTicker(memoryCriticalLook)
	defer look.Stop()
	var since, last time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-look.C:
		}
		critical, now := controller.criticalNow()
		switch {
		case !critical:
			since, last = time.Time{}, time.Time{}
		case since.IsZero():
			since = now
		case now.Sub(since) >= memoryCriticalLetGoAfter && (last.IsZero() || now.Sub(last) >= memoryCriticalLetGoEvery):
			if last.IsZero() {
				fmt.Fprintf(os.Stderr, "leafen: the memory stayed past its critical mark; closing idle database connections and giving back free memory\n")
			}
			last = now
			closeIdleDataConnections(app)
			debug.FreeOSMemory()
		}
	}
}

// criticalNow reads the memory as a request would and says whether it is
// past the critical mark, and when.
func (controller *memoryPressureController) criticalNow() (bool, time.Time) {
	controller.mu.Lock()
	defer controller.mu.Unlock()
	controller.refresh()
	return controller.critical, controller.now()
}

// memoryCritical says whether the server's memory is past the critical mark
// now; false where it reads none.
func memoryCritical() bool {
	controller := serverMemoryPressure.Load()
	if controller == nil {
		return false
	}
	critical, _ := controller.criticalNow()
	return critical
}

// closeIdleDataConnections closes the data connections open and not in use;
// those in use stay theirs.
func closeIdleDataConnections(app core.App) {
	pools := dataReadPools(app)
	if db, ok := app.Store().Get(databaseSQLReadPoolStoreKey).(*dbx.DB); ok && db != nil {
		pools = append(pools, db.DB())
	}
	for _, pool := range pools {
		closeIdlePoolConnections(pool)
	}
	if gate := writeConnectionGateOf(app); gate != nil {
		gate.closeIdle()
	}
}

// closeIdlePoolConnections closes a pool's idle connections and lets it keep
// idle as many as it opens again, as each data pool does.
func closeIdlePoolConnections(pool *sql.DB) {
	size := pool.Stats().MaxOpenConnections
	if size <= 0 {
		return
	}
	pool.SetMaxIdleConns(0)
	pool.SetMaxIdleConns(size)
}

// closeIdle closes the write connection while no one holds it or waits for
// it; the next writer opens it again.
func (gate *writeConnectionGate) closeIdle() {
	gate.mu.Lock()
	var conn *statementCachingConn
	if !gate.held && gate.waiting.Len() == 0 {
		conn, gate.conn = gate.conn, nil
	}
	gate.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}
