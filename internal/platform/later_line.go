package platform

import (
	"context"
	"slices"
	"sync"
	"time"
)

// The one line every run waits in that no one with an account waits for at a
// screen: an app's later jobs (later_runs.go), its schedules, its webhooks,
// the changes it hears of, and what people with no account set going. They
// share the server's places for them, one fewer than the engine has children
// (memory.go), so the last child is always people's; and an app has one place
// of its own for what runs behind and one for its guests, apart from its
// people's (places.go), so neither its reminders nor its guests keep someone
// who saves something waiting.
//
// Runs behind stand in two rows. In the front one is what came due: a later
// job, a schedule, a webhook's call, a change. In the back one is a piece of a
// long work its app goes on with (later_runs.go): it runs while the front row
// has nothing that can run, and once in piecesTurn places all the same, so a
// front row that never empties doesn't hold it for ever. Guests take turns
// with the front row.
//
// A place goes to the app that has gone longest without one, and in the app to
// the kind that has, so an app with a thousand webhooks waiting holds up
// neither another app's reminder nor its own.
//
// A server with the memory for it gives an app's schedules, webhooks and changes
// a second place where no one else is there to take it, and one stays free for
// whoever comes next (second): a schedule that runs for a hundred people takes
// half as long, and holds up no one. One with two places has none to keep free,
// so there an app gets its second only while its set times fall behind (press),
// and the run that ends first makes room for the next app. What an app does
// later has one, always.
//
// Nothing here waits while it holds something: a run takes the server's place
// and its app's in one step, then one of the engine's children, and no run
// that holds a child waits in this line. So no two runs wait for each other.
type waitingLine struct {
	mu sync.Mutex
	// most is how many places there are, and under how many are taken.
	most, under int
	apps        map[string]*lineApp
	waiting     []*lineWaiter
	// given counts the places given, for whose turn it is, and passed those
	// given past a piece that waited.
	given  uint64
	passed int
	// guestsLast says the last place that both rows could take was a guest's.
	guestsLast bool
	// waitedOut says whether a run that came then waited its time out
	// (appengine.Engine.WaitedOut), nil to go by the clock alone.
	waitedOut func(came time.Time, wait time.Duration) bool
}

// lineKind is what set a run going, for its place in the line.
type lineKind int

const (
	// attended is a run someone with an account waits for: it stands in no line.
	attended lineKind = iota
	jobRun
	scheduleRun
	hookRun
	eventRun
	// pieceRun is the next piece of a long work: the back row.
	pieceRun
	// guestRun is a run someone with no account set going, one that only reads too.
	guestRun
	lineKinds
)

// behind says the run takes its app's place for what runs behind.
func (kind lineKind) behind() bool { return kind > attended && kind <= pieceRun }

// piecesTurn is how many places go by a piece that waits before it gets one.
const piecesTurn = 10

// maxAppBehind is how many of an app's runs that no one waits for go at once,
// and maxAppGuests how many its guests set going.
const (
	maxAppBehind = 1
	maxAppGuests = 1
	// maxAppSecond is how many go at once where the server has room (second).
	maxAppSecond = 2
	// secondFrom is how many places a server has at least that gives a second
	// with one left free after it.
	secondFrom = 3
)

// lineApp is an app's part of the line: how many of its places are taken, for
// what runs behind and for its guests, and when it was last given one, by the
// kind of run.
type lineApp struct {
	behind, guests int
	last           [lineKinds]uint64
	// pressed says its set times fall behind (press).
	pressed bool
	// held is how many hold it back: none of what runs behind in it begins
	// (hold).
	held int
	// rested are closed as the last of what runs behind in it ends (rests).
	rested []chan struct{}
}

type lineWaiter struct {
	app  string
	kind lineKind
	// place is closed as the run is given its place.
	place chan struct{}
}

func newWaitingLine(most int) *waitingLine {
	return &waitingLine{most: most, apps: map[string]*lineApp{}}
}

// size sets how many places there are; those taken stay so until they are left.
func (line *waitingLine) size(most int) {
	line.mu.Lock()
	defer line.mu.Unlock()
	line.most = most
	line.give()
}

// take waits for an app's place for a run of a kind, and one of the server's
// with it, while ctx lasts and for wait at most (errAppBusy); it answers how
// to give them back. A run that still waits as the server's stop begins is
// answered as busy too: nothing of it ran, and it waits in its own table for
// the next start.
func (line *waitingLine) take(ctx context.Context, app string, kind lineKind, wait time.Duration) (leave func(), err error) {
	waiter, came := &lineWaiter{app: app, kind: kind, place: make(chan struct{})}, time.Now()
	line.mu.Lock()
	line.of(app)
	line.waiting = append(line.waiting, waiter)
	line.give()
	line.mu.Unlock()
	over, stopping := time.NewTimer(wait), (<-chan struct{})(nil)
	defer over.Stop()
	if opening, ok := ctx.(interface{ Stopping() <-chan struct{} }); ok {
		stopping = opening.Stopping()
	}
	for {
		select {
		case <-waiter.place:
			return sync.OnceFunc(func() { line.leave(app, kind) }), nil
		case <-ctx.Done():
			err = ctx.Err()
		case <-stopping:
			err = errAppBusy
		case <-over.C:
			if line.waitedOut != nil && !line.waitedOut(came, wait) {
				over.Reset(time.Second)
				continue
			}
			err = errAppBusy
		}
		if line.quit(waiter) {
			return nil, err
		}
		// Its place came at the same moment.
		return sync.OnceFunc(func() { line.leave(app, kind) }), nil
	}
}

// quit takes a waiter out of the line, or says it has its place already.
func (line *waitingLine) quit(waiter *lineWaiter) bool {
	line.mu.Lock()
	defer line.mu.Unlock()
	at := slices.Index(line.waiting, waiter)
	if at < 0 {
		return false
	}
	line.waiting = slices.Delete(line.waiting, at, at+1)
	return true
}

// leave gives an app's place back, and the server's with it.
func (line *waitingLine) leave(app string, kind lineKind) {
	line.mu.Lock()
	defer line.mu.Unlock()
	line.under--
	if each := line.of(app); kind == guestRun {
		each.guests--
	} else {
		each.behind--
		if each.behind == 0 {
			for _, waits := range each.rested {
				close(waits)
			}
			each.rested = nil
		}
	}
	line.give()
}

// rests waits, while ctx lasts, for what runs behind in an app now to end.
func (line *waitingLine) rests(ctx context.Context, app string) {
	line.mu.Lock()
	each, ended := line.of(app), make(chan struct{})
	if each.behind == 0 {
		line.mu.Unlock()
		return
	}
	each.rested = append(each.rested, ended)
	line.mu.Unlock()
	select {
	case <-ended:
	case <-ctx.Done():
	}
}

// quiet says that nothing of what stands in this line runs in an app now. What
// waits for its place doesn't run, however long it waits; and it runs from the
// moment it is given one, before it finds that out itself.
func (line *waitingLine) quiet(app string) bool {
	line.mu.Lock()
	defer line.mu.Unlock()
	each := line.of(app)
	return each.behind == 0 && each.guests == 0
}

// hold keeps what runs behind in an app from beginning, those under way going
// on, until it is let go: a version of the app is installed in the gap it
// makes. What waits keeps its turn.
func (line *waitingLine) hold(app string) (release func()) {
	line.mu.Lock()
	defer line.mu.Unlock()
	line.of(app).held++
	return sync.OnceFunc(func() {
		line.mu.Lock()
		defer line.mu.Unlock()
		line.of(app).held--
		line.give()
	})
}

// press says whether an app's set times fall behind: more of them came due
// while runs from before still wait, so that a run would end by giving way to
// the next of its schedule and never go (schedule_runs.go).
func (line *waitingLine) press(app string, behind bool) {
	line.mu.Lock()
	defer line.mu.Unlock()
	if each := line.of(app); each.pressed != behind {
		each.pressed = behind
		line.give()
	}
}

// of is an app's part of the line, kept for whose turn it is next; the caller
// holds mu.
func (line *waitingLine) of(app string) *lineApp {
	each := line.apps[app]
	if each == nil {
		each = &lineApp{}
		line.apps[app] = each
	}
	return each
}

// give gives the places that are free to those whose turn it is; the caller
// holds mu.
func (line *waitingLine) give() {
	for line.under < line.most {
		at := line.next()
		if at < 0 {
			return
		}
		waiter := line.waiting[at]
		line.waiting = slices.Delete(line.waiting, at, at+1)
		each := line.of(waiter.app)
		line.given++
		line.under++
		each.last[waiter.kind] = line.given
		if waiter.kind == guestRun {
			each.guests++
		} else {
			each.behind++
		}
		close(waiter.place)
	}
}

// next is whose turn it is, by its place among those that wait, or -1 where no
// one who waits may run now; the caller holds mu.
func (line *waitingLine) next() int {
	front, piece, guest := -1, -1, -1
	for at, waiter := range line.waiting {
		switch each := line.apps[waiter.app]; {
		case waiter.kind == guestRun:
			if each.guests < maxAppGuests && line.sooner(at, guest) {
				guest = at
			}
		case each.behind >= maxAppBehind || each.held > 0:
		case waiter.kind == pieceRun:
			if line.sooner(at, piece) {
				piece = at
			}
		case line.sooner(at, front):
			front = at
		}
	}
	chosen := front
	switch {
	case piece >= 0 && (front < 0 && guest < 0 || line.passed+1 >= piecesTurn):
		line.passed = 0
		return piece
	case front >= 0 && guest >= 0:
		line.guestsLast = !line.guestsLast
		if line.guestsLast {
			chosen = guest
		}
	case front < 0:
		chosen = guest
	}
	if chosen < 0 {
		return line.second()
	}
	if piece >= 0 {
		line.passed++
	}
	return chosen
}

// second is whose turn it is for a second place of its app's, or -1: only what
// the app hears of or has set times for, where nothing else at all waits, its
// own later work among it, which would never find its app with nothing under
// way. A place stays free after it, for the next app that comes; or the server
// has two, and the app's set times fall behind. The caller holds mu.
func (line *waitingLine) second() int {
	if len(line.waiting) == 0 {
		return -1
	}
	roomy := line.most >= secondFrom && line.under+2 <= line.most
	if !roomy && (line.most != secondFrom-1 || !line.apps[line.waiting[0].app].pressed) {
		return -1
	}
	chosen := -1
	for at, waiter := range line.waiting {
		each := line.apps[waiter.app]
		if waiter.app != line.waiting[0].app || waiter.kind != scheduleRun && waiter.kind != hookRun && waiter.kind != eventRun {
			return -1
		}
		if each.behind < maxAppSecond && each.held == 0 && line.sooner(at, chosen) {
			chosen = at
		}
	}
	return chosen
}

// sooner says the waiter at one is to have its place before the one at other,
// both of one row: its app has gone longer without one there, or in one app
// its kind has, or else it came first. The caller holds mu.
func (line *waitingLine) sooner(one, other int) bool {
	if other < 0 {
		return true
	}
	mine, theirs := line.waiting[one], line.waiting[other]
	if mine.app != theirs.app {
		return line.apps[mine.app].lastIn(mine.kind) < line.apps[theirs.app].lastIn(theirs.kind)
	}
	last := line.apps[mine.app].last
	return last[mine.kind] < last[theirs.kind]
}

// lastIn is when an app was last given its place for a kind of run: the one
// for its guests, or the one all that runs behind shares.
func (each *lineApp) lastIn(kind lineKind) uint64 {
	if kind == guestRun {
		return each.last[guestRun]
	}
	return slices.Max(each.last[jobRun:guestRun])
}
