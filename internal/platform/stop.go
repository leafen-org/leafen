package platform

import (
	"context"
	"maps"
	"sync"
	"time"
)

// runStop tells a run kept running — an app's long run (live.go), a room's
// loop (rooms.go) — to stop: leafen_wait and leafen_room_next answer it, and
// one still running stopGrace after it was told is ended (endUnheard). A
// room's loop is told as its room empties and taken back when someone comes
// back before the run ended: the run goes on, with what it keeps in memory.
type runStop struct {
	mu      sync.Mutex
	told    chan struct{}
	stopped bool
	// again says it is to stop and begin anew (renew).
	again bool
	// can is what the run was told it may do as it began (canOf).
	can map[string]bool
}

func newRunStop() *runStop { return &runStop{told: make(chan struct{})} }

// tell tells the run to stop.
func (stop *runStop) tell() {
	stop.mu.Lock()
	defer stop.mu.Unlock()
	if !stop.stopped && !stop.again {
		close(stop.told)
	}
	stop.stopped = true
}

// renew tells the run to stop and the next to begin in its place, as another
// version than the one it began as is installed: no one takes this back.
func (stop *runStop) renew() {
	stop.mu.Lock()
	defer stop.mu.Unlock()
	if !stop.stopped && !stop.again {
		close(stop.told)
	}
	stop.again = true
}

// renewed ends what renew told, as the run it told is over: the next begins,
// unless it was told to stop besides.
func (stop *runStop) renewed() {
	stop.mu.Lock()
	defer stop.mu.Unlock()
	if stop.again && !stop.stopped {
		stop.told = make(chan struct{})
	}
	stop.again = false
}

// renews says the run renew told is still to end.
func (stop *runStop) renews() bool {
	stop.mu.Lock()
	defer stop.mu.Unlock()
	return stop.again
}

// tells keeps what the run is told it may do as it begins.
func (stop *runStop) tells(can map[string]bool) {
	stop.mu.Lock()
	defer stop.mu.Unlock()
	stop.can = can
}

// toldOtherwise says the run was told it may do other than it may now.
func (stop *runStop) toldOtherwise(can map[string]bool) bool {
	stop.mu.Lock()
	defer stop.mu.Unlock()
	return stop.can != nil && !maps.Equal(ofWorkers(stop.can), ofWorkers(can))
}

// takeBack takes back a stop told.
func (stop *runStop) takeBack() {
	stop.mu.Lock()
	defer stop.mu.Unlock()
	if stop.stopped && !stop.again {
		stop.told = make(chan struct{})
	}
	stop.stopped = false
}

// now answers whether the run is to stop, and what is closed as it is told
// to: a wait that began while it wasn't asks again once that closes.
func (stop *runStop) now() (<-chan struct{}, bool) {
	stop.mu.Lock()
	defer stop.mu.Unlock()
	return stop.told, stop.stopped || stop.again
}

// stopGrace is how long a run told to stop has to return: one that hasn't
// then — that never asks leafen_wait or leafen_room_next, which tell it — is
// ended, and its engine child with it, rather than holding the child for the
// rest of its hour once its room emptied, its app stopped or was removed.
const stopGrace = 10 * time.Second

// endUnheard ends a run, with end, once it was told to stop and still runs
// stopGrace later, unless the stop was taken back meanwhile; it returns as
// the run's ctx ends.
func (stop *runStop) endUnheard(ctx context.Context, end context.CancelFunc) {
	for {
		told, stopped := stop.now()
		if !stopped {
			select {
			case <-told:
				continue
			case <-ctx.Done():
				return
			}
		}
		grace := time.NewTimer(stopGrace)
		select {
		case <-grace.C:
			if _, stopped := stop.now(); stopped {
				end()
				return
			}
		case <-ctx.Done():
			grace.Stop()
			return
		}
	}
}
