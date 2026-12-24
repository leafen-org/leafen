package appengine

import (
	"sync/atomic"
	"time"
)

// Someone waits for most calls: an action works for some milliseconds and its
// screen shows what came of it, and a room's loop is a game's clock, waking
// some times a second. Where a child below the server's priority waits until
// nothing else wants a core (callPace), an action took half a minute on a
// busy computer, or its time ended it, and everyone's game stood still for
// seconds. So there a child runs at the server's own priority while its call
// takes little. A call that holds a core goes below for the rest of its run,
// and its child ends with it (message.Last), so the next starts as every one
// does.
const (
	// paceWindow is what a run's use of a core is counted over, looked at
	// paceLooks times, and paceShare the share of one core that is too much: a
	// call may compute for two seconds and a half at once. A game of sixteen
	// takes some hundredths of a core; compiling the module comes before the
	// run and isn't counted.
	paceWindow = 10 * time.Second
	paceLooks  = 10
	paceShare  = 0.25
)

// pace watches what a child's calls take of a core. A nil one, in a child
// that runs below from its start, watches nothing.
type pace struct {
	// used is how long the child ran on a core so far, and lower puts it
	// below the server.
	used  func() time.Duration
	lower func()
	below atomic.Bool
}

// isBelow says the child went below the server as it ran.
func (pace *pace) isBelow() bool { return pace != nil && pace.below.Load() }

// watch looks at a call as it runs, until what it answers is called.
func (pace *pace) watch() (end func()) {
	if pace == nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		look := time.NewTicker(paceWindow / paceLooks)
		defer look.Stop()
		pace.follow(look.C, done)
	}()
	return func() { close(done) }
}

// follow counts the core used over the last window at each look, and lowers
// the child once it is too much.
func (pace *pace) follow(looks <-chan time.Time, done <-chan struct{}) {
	// What was used by each of the last looks, the oldest first.
	seen := []time.Duration{pace.used()}
	for {
		select {
		case <-done:
			return
		case <-looks:
		}
		now := pace.used()
		if now-seen[0] > time.Duration(paceShare*float64(paceWindow)) {
			pace.below.Store(true)
			pace.lower()
			return
		}
		if seen = append(seen, now); len(seen) > paceLooks {
			seen = seen[1:]
		}
	}
}
