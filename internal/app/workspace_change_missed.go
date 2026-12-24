package app

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/gorilla/websocket"
)

// A screen reads what it shows as it starts, and opens its change socket
// (workspace_change_socket.go) a moment later, once it knows its workspace:
// a change made in between would reach no socket. Every change the open
// sockets are told of is marked through markWaiters, and the marks are kept
// for a few minutes; a socket whose screen offers the "leafen.missed"
// subprotocol, saying in its address how long it has gone unheard (unheard,
// in ms: since it started), is given as it opens the marks of that time that
// would have reached it — as though it had listened from its start — and
// says them at once as it says any change. A screen for which nothing
// changed meanwhile reads nothing again (2026-12-22: each start read the
// server's settings, the account's state and preferences, its sidebar layout
// and more again as its first socket opened, to catch such a change). When
// part of that time is before the marks kept — before this server started,
// or longer ago than they are kept — the socket says {"missed":true}, and the
// screen reads again all it follows. A screen that doesn't offer it, a
// release older, reads all again as it opens, as before. A screen that opens
// again says how far it had heard instead (workspace_change_heard.go), and so
// it is with the pages its sidebar draws, kept apart, by the page. A sign-in
// that ended is read at each wait, and isn't kept. The changes told to people's open screens on the
// socket every screen holds (person_open_tell.go) are kept with them, for
// that socket's first opening the same way (person_open_missed.go).

const (
	// socketMissedSubprotocol is what a screen's socket offers, and the
	// server agrees to, for the screen to hear as it opens what it missed.
	socketMissedSubprotocol = socketSubprotocol + ".missed"
	// Marks are kept this long, and this many at most, the oldest let go: a
	// start's first socket opens within a minute, and a tab left for another
	// comes back within some.
	missedMarksKept = 15 * time.Minute
	missedMarksMost = 20_000
	// Taken off the start a screen says, for the socket's request that
	// reached the server later than the screen's reads would have: its new
	// connection's handshake, a slow network's round trips and resends, a
	// browser opening one socket to a server at a time. A change made in
	// those seconds before the screen started is said too, and read again.
	missedMarksSlack = 5 * time.Second
)

// missedMark is a change socket's mark (mark), or a change told to people's
// open screens (screen).
type missedMark struct {
	at     time.Time
	mark   func(*workspacePageListWaiter)
	screen *screenMark
}

// missedMarks are the marks of the last minutes, oldest first, of the latest
// start of a server in this process (notes are told to every server's watch
// alike): run names it and from is when it was; gone is the time of the last
// one let go. graphs is when each page's graph last changed, looked over
// for those too old once there are graphsNext (workspace_change_heard.go).
var missedMarks struct {
	mu         sync.Mutex
	run        string
	from, gone time.Time
	marks      []missedMark
	graphs     map[string]time.Time
	graphsNext int
}

// keepMarksFromNow starts the marks afresh as a server starts serving: what
// changed before isn't known.
func keepMarksFromNow() {
	missedMarks.mu.Lock()
	defer missedMarks.mu.Unlock()
	clear(missedMarks.marks)
	missedMarks.run, missedMarks.from = core.GenerateDefaultRandomId(), time.Now()
	missedMarks.gone, missedMarks.marks, missedMarks.graphs = time.Time{}, missedMarks.marks[:0], nil
}

// keepMissedMark keeps a mark for the sockets that open in the next
// minutes, letting go of those kept longer once they are half of them.
func keepMissedMark(kept missedMark) {
	missedMarks.mu.Lock()
	defer missedMarks.mu.Unlock()
	marks := missedMarks.marks
	gone := 0
	for gone < len(marks) && kept.at.Sub(marks[gone].at) > missedMarksKept {
		gone++
	}
	if len(marks)-gone >= missedMarksMost {
		gone = len(marks) - missedMarksMost/2
	}
	if gone > 0 && gone*2 >= len(marks) {
		missedMarks.gone = marks[gone-1].at
		left := copy(marks, marks[gone:])
		clear(marks[left:])
		marks = marks[:left]
	}
	missedMarks.marks = append(marks, kept)
}

// marksSince are the marks kept from since on, and false where some of that
// time is before the marks kept: before this server started, or longer ago
// than they are kept. A zero since is no time the marks reach.
func marksSince(since time.Time) ([]missedMark, bool) {
	missedMarks.mu.Lock()
	defer missedMarks.mu.Unlock()
	if since.IsZero() || missedMarks.from.IsZero() || since.Before(missedMarks.from) || time.Since(since) >= missedMarksKept ||
		!missedMarks.gone.IsZero() && !since.After(missedMarks.gone) {
		return nil, false
	}
	var marks []missedMark
	for _, kept := range missedMarks.marks {
		if !kept.at.Before(since) {
			marks = append(marks, kept)
		}
	}
	return marks, true
}

// missedSince is when a screen that says, as asked, it has gone unheard
// for unheard ms wants to hear the changes from, less the slack; zero where
// it said none, or longer than the marks are kept.
func missedSince(asked time.Time, unheard int64, said bool) time.Time {
	if !said || unheard < 0 || unheard > missedMarksKept.Milliseconds() {
		return time.Time{}
	}
	return asked.Add(-time.Duration(unheard)*time.Millisecond - missedMarksSlack)
}

// markWaiters marks the waiters mark picks on every server watch — a change
// their sockets tell their screens of at the next look — and keeps the mark
// for the sockets that open in the next minutes (giveMissedMarks).
func markWaiters(mark func(*workspacePageListWaiter)) {
	keepMissedMark(missedMark{at: time.Now(), mark: mark})
	workspacePageListWatches.Range(func(_, watch any) bool {
		w := watch.(*workspacePageListWatch)
		w.mu.Lock()
		for waiter := range w.waiters {
			mark(waiter)
		}
		w.mu.Unlock()
		return true
	})
}

// giveMissedMarks gives a held waiter the marks made since its screen started
// reading; false when some of that time is before the marks kept. It is
// called once the waiter is held: a mark made meanwhile is either kept
// already or reaches it as it's made.
func (watch *workspacePageListWatch) giveMissedMarks(waiter *workspacePageListWaiter, since time.Time) bool {
	marks, complete := marksSince(since)
	if !complete {
		return false
	}
	watch.mu.Lock()
	for _, kept := range marks {
		if kept.mark != nil {
			kept.mark(waiter)
		}
	}
	waiter.graphsSince = since
	watch.mu.Unlock()
	return true
}

// tellMissedOnOpening gives a socket's waiter, just held, what its screen
// missed before it opened — since how far it says it heard, or since it
// started — where the screen offered to hear it; or says it missed all, where
// the marks kept don't reach back so far. The pages its sidebar draws follow
// once it names them. False once the socket can't be written to, which then
// ends.
func tellMissedOnOpening(app core.App, conn *websocket.Conn, watch *workspacePageListWatch, waiter *workspacePageListWaiter, request *http.Request, asked time.Time) bool {
	if conn.Subprotocol() != socketMissedSubprotocol {
		return true
	}
	var since time.Time
	if heard := request.URL.Query().Get("heard"); heard != "" {
		since = heardSince(heard)
	} else {
		unheard, err := strconv.ParseInt(request.URL.Query().Get("unheard"), 10, 64)
		since = missedSince(asked, unheard, err == nil)
	}
	if !commandLineWroteSince(app, since) && watch.giveMissedMarks(waiter, since) {
		return true
	}
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return conn.WriteJSON(map[string]any{"changed": false, "notified": false, "missed": true, "heard": heardAt(asked)}) == nil
}
