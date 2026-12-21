package app

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the server reads from outside addresses for people — a link's
// metadata, a linked PDF, a link's preview for a service beside the
// documents and the pictures it shows — is bounded by person and for the
// whole server
// (2026-10-18: nothing bounded it, so one address could hold a hundred
// reads at once and the server would carry its traffic to another site).
// A person opening a page full of links has a few in flight as the page
// draws; a link preview holds at most 512 KiB and a PDF is streamed, so 32
// at once stay within a few tens of MiB.
const (
	outboundFetchesPerPerson = 4
	outboundFetchesAtOnce    = 32
	outboundFetchWait        = 2 * time.Second
	outboundFetchRetryAfter  = 5
	// A read no one presses for — a link's preview read after its message
	// goes, the pictures a screen draws all at once — waits up to this long
	// for one of its person's reads to end, rather than failing while they
	// have as many in flight as they may.
	outboundFetchQueueWait = 10 * time.Second
)

type outboundFetchGate struct {
	// each is how many one person has at once, outboundFetchesPerPerson for 0.
	each      int
	slots     chan struct{}
	mu        sync.Mutex
	perPerson map[string]int
	// ended is closed, and left for a new one, as any person's read ends:
	// the reads waiting their person's turn look again.
	ended chan struct{}
}

var outboundFetches = &outboundFetchGate{
	slots: make(chan struct{}, outboundFetchesAtOnce), perPerson: map[string]int{},
}

// What a published page's visitors make the server read (a linked PDF) has
// its own room, so they never keep signed-in people waiting.
const visitorFetchesAtOnce = 8

var visitorFetches = &outboundFetchGate{
	slots: make(chan struct{}, visitorFetchesAtOnce), perPerson: map[string]int{},
}

// The pictures other sites keep have a room of their own
// (outside_image_kept.go): a page draws dozens at once, each read once for
// everyone and written to a file as it comes, so more are read together than
// of links, and neither keeps the other waiting.
const (
	pictureFetchesPerPerson = 12
	pictureFetchesAtOnce    = 48
)

var pictureFetches = &outboundFetchGate{
	each: pictureFetchesPerPerson, slots: make(chan struct{}, pictureFetchesAtOnce), perPerson: map[string]int{},
}

// acquire holds one of the person's reads and one of the server's, waiting
// a little for the server's; ok is false when either stays full.
func (gate *outboundFetchGate) acquire(ctx context.Context, personID string) (func(), bool) {
	return gate.hold(ctx, personID, 0)
}

// hold is acquire that, while the person has as many reads in flight as they
// may, waits up to personWait for one of them to end (0: not at all).
func (gate *outboundFetchGate) hold(ctx context.Context, personID string, personWait time.Duration) (func(), bool) {
	if !gate.holdPerson(ctx, personID, personWait) {
		return nil, false
	}
	releasePerson := func() {
		gate.mu.Lock()
		defer gate.mu.Unlock()
		if gate.perPerson[personID]--; gate.perPerson[personID] <= 0 {
			delete(gate.perPerson, personID)
		}
		if gate.ended != nil {
			close(gate.ended)
			gate.ended = nil
		}
	}
	timer := time.NewTimer(outboundFetchWait)
	defer timer.Stop()
	select {
	case gate.slots <- struct{}{}:
		return func() { <-gate.slots; releasePerson() }, true
	case <-timer.C:
	case <-ctx.Done():
	}
	releasePerson()
	return nil, false
}

// holdPerson counts one more read of the person's, waiting up to wait for
// one of theirs to end while they have as many as they may; false when none
// ended in time.
func (gate *outboundFetchGate) holdPerson(ctx context.Context, personID string, wait time.Duration) bool {
	most := gate.each
	if most == 0 {
		most = outboundFetchesPerPerson
	}
	var deadline <-chan time.Time
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		deadline = timer.C
	}
	for {
		gate.mu.Lock()
		if gate.perPerson[personID] < most {
			gate.perPerson[personID]++
			gate.mu.Unlock()
			return true
		}
		if deadline == nil {
			gate.mu.Unlock()
			return false
		}
		if gate.ended == nil {
			gate.ended = make(chan struct{})
		}
		ended := gate.ended
		gate.mu.Unlock()
		select {
		case <-ended:
		case <-deadline:
			return false
		case <-ctx.Done():
			return false
		}
	}
}

// admitOutboundFetch holds a read for the signed-in person, or answers that
// too many are in flight and when to try again.
func admitOutboundFetch(event *core.RequestEvent, personID string) (func(), error, bool) {
	return outboundFetches.admit(event, personID)
}

// admitVisitorFetch is admitOutboundFetch for a published page's visitor,
// counted as request limits count one (requestLimitHolder).
func admitVisitorFetch(event *core.RequestEvent) (func(), error, bool) {
	return visitorFetches.admit(event, requestLimitHolder(event))
}

func (gate *outboundFetchGate) admit(event *core.RequestEvent, personID string) (func(), error, bool) {
	return gate.admitWaiting(event, personID, 0)
}

// admitWaiting is admit waiting up to personWait for one of the person's
// reads to end (hold). These reads have this room of their own, so one waiting
// for it or for the outside server holds none of the server's turns
// (giveTurnsBack): held, four people's links to a site that doesn't answer
// kept everyone else's reads and writes waiting the seven seconds it was
// given.
func (gate *outboundFetchGate) admitWaiting(
	event *core.RequestEvent, personID string, personWait time.Duration,
) (func(), error, bool) {
	giveTurnsBack(event.Request)
	release, ok := gate.hold(event.Request.Context(), personID, personWait)
	if ok {
		return release, nil, true
	}
	return nil, tooManyOutboundFetches(event), false
}

// tooManyOutboundFetches answers that too many are being read at once, and
// when to try again.
func tooManyOutboundFetches(event *core.RequestEvent) error {
	event.Response.Header().Set("Retry-After", strconv.Itoa(outboundFetchRetryAfter))
	return apiError(event, http.StatusTooManyRequests, errorCodeRateLimited,
		"Too many links are being read at once. Try again in a few seconds.")
}
