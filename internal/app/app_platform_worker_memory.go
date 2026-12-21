//go:build !leafen_noapps

package app

import "leafen.org/leafen/internal/appengine"

// The plugins' workers at once follow the memory the server plans for
// (memory_plan.go), as the app platform's engines do (appengine.Children):
// each worker is a process holding its own memory, and a server planned for
// less runs fewer calls, long-running workers and room loops at once, never
// fewer than these.
const (
	appWorkerCallsLeast = 2
	appLongRunsLeast    = 1
	appRoomLoopsLeast   = 1
)

// placesAtOnce are the server's places for calls, made at the first call.
func (pool *appWorkerPool) placesAtOnce() chan struct{} {
	pool.sized.Do(func() {
		if pool.atOnce == nil {
			pool.atOnce = make(chan struct{}, appWorkersPlanned(appWorkerLimits.atOnce, appWorkerCallsLeast))
		}
	})
	return pool.atOnce
}

// appLongRunsAtOnce is how many long-running workers run at once.
func appLongRunsAtOnce() int {
	return appWorkersPlanned(appWorkerLimits.longRuns, appLongRunsLeast)
}

// appRoomLoopsAtOnce is how many rooms' loops run at once.
func appRoomLoopsAtOnce() int { return appWorkersPlanned(appRoomLoopsMax, appRoomLoopsLeast) }

// appWorkersPlanned is how many of most workers the server's memory plan
// runs at once; none where the platform runs none.
func appWorkersPlanned(most, least int) int {
	if most <= 0 {
		return 0
	}
	planned, _ := serverMemoryLimit()
	return appengine.Children(planned, most, least)
}
