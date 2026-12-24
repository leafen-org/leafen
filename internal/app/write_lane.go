package app

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// The one write connection is shared by people's edits, the big writes of
// imports, and the work done behind them: the search index, reminders,
// notifications, compaction. Whoever asked for it next got it, at random,
// and work in the background took it as often as a person (2026-10-15
// load measurement: with 300 people at work, a CSV import's turns and the
// index between them held people's edits up to several seconds).
//
// People's edits come first: while one is under way, work in the
// background waits before its next write, at most writeLaneYieldMax, so it
// keeps a share of the connection however busy people are. An edit is under
// way from when its whole body has come (request_body_came.go), by one the
// route's boundary let in (admitRouteClass): someone signed in, or a visitor
// at a route that takes one — signing in, a form's answers, the first setup —
// so nothing a sender is still sending, and no one the server turns away,
// holds that work back. Nor does one that waits for an outside server, or for
// anything else it gave its turns back for (giveTurnsBack, whileWaiting): each
// held the imports and the index back a writeLaneYieldMax at every write for
// as long as a server that doesn't answer was waited for. A page's own
// changes keep their order; only work on other pages waits. The first
// setup's claim, with no one else on the server, has it wait until it is
// answered (write_lane_first_setup.go).
//
// A person's request that writes in bulk — an agent's change of hundreds of
// blocks — is a big write too: it no longer counts as an edit to wait for,
// and it waits for people's edits before it writes, the same way. Big
// writes go one at a time, so people's edits wait behind at most one (two
// agents' batches back to back held people's edits 1.9 s, 2026-10-15).

const (
	writeLaneYieldMax  = 250 * time.Millisecond
	writeLaneYieldPoll = 2 * time.Millisecond
	// writeLaneBulkOperations is how many operations make a change a big write.
	writeLaneBulkOperations = 100
)

type writeLaneEntryKey struct{}

// writeLaneEntry is a person's writing request as the lane counts it: once,
// from count until leave, and not at all when it left before, nor while it
// steps aside.
type writeLaneEntry struct {
	state atomic.Int32
}

const (
	writeLaneComing int32 = iota
	writeLaneCounted
	writeLaneAside
	writeLaneLeft
)

func (entry *writeLaneEntry) count() {
	if entry.state.CompareAndSwap(writeLaneComing, writeLaneCounted) {
		peopleWriting.Add(1)
	}
}

func (entry *writeLaneEntry) leave() {
	if entry.state.Swap(writeLaneLeft) == writeLaneCounted {
		peopleWriting.Add(-1)
	}
}

// leaveWriteLane stops counting a request as an edit under way, for good:
// what is left of it isn't one, or is someone else's to answer.
func leaveWriteLane(ctx context.Context) {
	if entry, _ := ctx.Value(writeLaneEntryKey{}).(*writeLaneEntry); entry != nil {
		entry.leave()
	}
}

// stepAsideInWriteLane stops counting a request as an edit under way until
// back is called: it waits for something and writes nothing meanwhile.
func stepAsideInWriteLane(ctx context.Context) (back func()) {
	entry, _ := ctx.Value(writeLaneEntryKey{}).(*writeLaneEntry)
	if entry == nil || !entry.state.CompareAndSwap(writeLaneCounted, writeLaneAside) {
		return func() {}
	}
	peopleWriting.Add(-1)
	return func() {
		if entry.state.CompareAndSwap(writeLaneAside, writeLaneCounted) {
			peopleWriting.Add(1)
		}
	}
}

// peopleWriting counts people's requests that may write, under way now.
var peopleWriting atomic.Int64

// writeLanePersonWrite is whether a request is a person's that may write:
// one of the product's API that the one rule of reads doesn't read
// (requestReads) — a query or a search sent as a POST, or the setup screen
// looking whether the server was set up elsewhere, holds nothing back.
// Agents' calls (MCP) are big writes of their own and don't hold the work
// behind them back.
func writeLanePersonWrite(request *http.Request) bool {
	return strings.HasPrefix(request.URL.Path, apiRoot+"/") && !requestReads(request)
}

// registerWriteLane counts people's writing requests while they are under
// way; bound after the routes' boundary (registerRouteClassBoundary), which a
// caller it turns away never passes.
func registerWriteLane(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenWriteLane",
		Func: func(request *core.RequestEvent) error {
			if !writeLanePersonWrite(request.Request) {
				return request.Next()
			}
			entry := &writeLaneEntry{}
			defer entry.leave()
			whenBodyCame(request, entry.count)
			request.Request = request.Request.WithContext(context.WithValue(request.Request.Context(), writeLaneEntryKey{}, entry))
			return request.Next()
		},
	})
}

// writeAsPersonEdit counts a person's change that comes other than through
// the product's API — access given from a link put in another service, one
// person at a time as its share window gives it — as one of people's edits,
// until done.
func writeAsPersonEdit() (done func()) {
	peopleWriting.Add(1)
	var once sync.Once
	return func() { once.Do(func() { peopleWriting.Add(-1) }) }
}

// bulkWriting lets one big write go at a time.
var bulkWriting = make(chan struct{}, 1)

// writeInBulk makes a request's change a big write: it stops counting as
// an edit, takes its turn among big writes, and waits for people's edits
// before it writes. done gives the turn back once it has written.
func writeInBulk(ctx context.Context) (done func()) {
	if held, _ := ctx.Value(bulkWriteHeldKey{}).(bool); held {
		return func() {}
	}
	leaveWriteLane(ctx)
	select {
	case bulkWriting <- struct{}{}:
	case <-ctx.Done():
		return func() {}
	}
	yieldToPeople(ctx)
	return func() { <-bulkWriting }
}

// bulkWriteHeldKey marks the context of changes made inside a big write.
type bulkWriteHeldKey struct{}

// holdBulkWrite is writeInBulk for a big write made of several changes: each,
// made under the context it returns, is part of that turn and waits for none
// of its own.
func holdBulkWrite(ctx context.Context) (held context.Context, done func()) {
	done = writeInBulk(ctx)
	return context.WithValue(ctx, bulkWriteHeldKey{}, true), done
}

// yieldToPeople waits, before a write of work in the background, while
// people's edits are under way: until none is, or writeLaneYieldMax — and
// while the first setup's claim is under way, until it is answered
// (write_lane_first_setup.go).
func yieldToPeople(ctx context.Context) {
	firstSetup.wait(ctx)
	if peopleWriting.Load() == 0 {
		return
	}
	deadline := time.Now().Add(writeLaneYieldMax)
	ticker := time.NewTicker(writeLaneYieldPoll)
	defer ticker.Stop()
	for peopleWriting.Load() > 0 && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
