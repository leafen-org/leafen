package outbound

import (
	"math"
	"math/rand/v2"
	"time"
)

// How long someone turned away is told to stay away, for as long as the crowd
// is in fact long: page plugins' and apps' endpoints and what an app's guests
// have it do all ask it here.
//
// Told the same few seconds, everyone turned away in one moment came back in
// one moment, was turned away together again, and the app stood idle in
// between: 200 screens of a shop that asked for their pictures at once never
// got out of it by themselves (2026-12-29). So each is given a moment of their
// own, one after another at half the pace the app has lately answered at, the
// other half being for those who come of themselves; and never past a minute,
// where a crowd too long for that is spread over its second half.

const (
	// laterMost is the longest anyone is told to stay away.
	laterMost = time.Minute
	// laterSteady is how many of the last requests the pace is taken over.
	laterSteady = 32
	// laterUnknown is how long a request is taken to last where none ended yet.
	laterUnknown = time.Second
)

// gatePace is how fast an app answers, and when the last who was turned away
// is to come back.
type gatePace struct {
	// took is how long one of its requests lasts, and atOnce how many go at once.
	took   time.Duration
	atOnce int
	next   time.Time
}

// every is how often one of the requests ends while the app is busy.
func (pace *gatePace) every() time.Duration { return pace.took / time.Duration(max(1, pace.atOnce)) }

func (gate *Gate) paceLocked(app string) *gatePace {
	pace := gate.paces[app]
	if pace == nil {
		pace = &gatePace{took: laterUnknown, atOnce: 1}
		gate.paces[app] = pace
	}
	return pace
}

// Took tells how long one of the runs lasted that something else than the gate
// lets in, atOnce of them at a time (Later).
func (gate *Gate) Took(app string, took time.Duration, atOnce int) {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	gate.tookLocked(app, took, atOnce)
}

func (gate *Gate) tookLocked(app string, took time.Duration, atOnce int) {
	pace, known := gate.paces[app], true
	if pace == nil {
		pace, known = gate.paceLocked(app), false
	}
	if pace.atOnce = atOnce; !known {
		pace.took = took
		return
	}
	pace.took += (took - pace.took) / laterSteady
}

// Later is in how many whole seconds one turned away from an app may come
// again; ahead is how many others wait for it there besides those at the gate.
func (gate *Gate) Later(app string, ahead int, now time.Time) int {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	pace := gate.paceLocked(app)
	every := pace.every()
	// Not before those who wait have gone, nor before the one told last.
	first := now.Add(time.Duration(len(gate.waiting[app])+gate.running[app]+ahead) * every)
	// One a clock since put back told is far off, and none of those here.
	if pace.next.Before(first) || pace.next.After(now.Add(2*laterMost)) {
		pace.next = first
	}
	wait := pace.next.Sub(now)
	if wait > laterMost {
		pace.next, wait = now.Add(laterMost+time.Millisecond), laterMost-rand.N(laterMost/2)
	} else {
		pace.next = pace.next.Add(2 * every)
	}
	return max(1, int(math.Ceil(wait.Seconds())))
}

// tooLong says a request would not have its turn while whoever sent it waits
// (GateLimits.Wait): the ones before it take longer than that, at the pace the
// app has lately answered at.
func (gate *Gate) tooLongLocked(app, caller string, limits GateLimits) bool {
	pace := gate.paces[app]
	if limits.Wait <= 0 || pace == nil || len(gate.waiting[app]) == 0 {
		return false
	}
	theirs := 0
	for _, waiter := range gate.waiting[app] {
		if waiter.caller == caller {
			theirs++
		}
	}
	return pace.took*time.Duration(len(gate.waiting[app])+1)/time.Duration(max(1, limits.Concurrent)) > limits.Wait ||
		pace.took*time.Duration(theirs+1)/time.Duration(max(1, limits.Concurrent/2)) > limits.Wait
}
