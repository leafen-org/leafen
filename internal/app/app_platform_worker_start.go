//go:build !leafen_noapps

package app

import "time"

// An app's worker that just started compiles the app's module before its
// first call: a second or two on a computer, several on a small NAS, longer
// while the server itself is starting. No call of the app ends meanwhile, so
// those behind it would wait out the time a busy app is given and be told it
// is busy, when it had only just been woken. That time starts once the app's
// workers are up instead: a program's first requests after the server or the
// app rested wait a little longer, and are answered.

// appWorkerStartWait is the most a call waits in all for an app whose workers
// are starting: the engine's own bound for compiling a module, then a busy
// app's time.
const appWorkerStartWait = 2*time.Minute + appWorkerSlotWait

// appWorkerPatience is how long one call waits for its turn at an app.
type appWorkerPatience struct {
	pool        *appWorkerPool
	installID   string
	busy        time.Duration
	until, most time.Time
}

// patience waits for an app that is busy for as long as busy, counted anew
// from the moment its workers are up.
func (pool *appWorkerPool) patience(installID string, busy time.Duration) *appWorkerPatience {
	now := time.Now()
	return &appWorkerPatience{pool: pool, installID: installID, busy: busy, until: now.Add(busy), most: now.Add(appWorkerStartWait)}
}

// over says the wait is up.
func (patience *appWorkerPatience) over() bool {
	now := time.Now()
	if now.Before(patience.most) && patience.pool.isStarting(patience.installID) {
		patience.until = now.Add(patience.busy)
	}
	return !now.Before(patience.until)
}

// isStarting says whether a worker of the app is starting, or a call of it
// waits for one of the server's places while another app's worker is.
func (pool *appWorkerPool) isStarting(installID string) bool {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	return pool.starting[installID] > 0 || pool.placing[installID] > 0 && len(pool.starting) > 0
}

// countApp adds to one of the pool's counts by app, which holds only apps it
// counts. The caller holds the pool's lock.
func countApp(counts map[string]int, installID string, change int) {
	if counts[installID] += change; counts[installID] <= 0 {
		delete(counts, installID)
	}
}

// up says the worker runs its first call, or didn't come to: it is starting
// no longer.
func (pool *appWorkerPool) up(installID string, conn *appWorkerConn) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if conn.starting {
		conn.starting = false
		countApp(pool.starting, installID, -1)
	}
}
