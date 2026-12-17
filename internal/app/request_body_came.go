package app

import (
	"context"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server works on a request once its whole body has come. Until then it
// waits for the sender, who may take as long as the server reads a body for
// (five minutes), signed in or not. So nothing the server lends to the
// requests it works on is held by one still on its way: the write lane's
// work in the background doesn't step aside for it (write_lane.go), and it
// gives its turn back while the server waits for more of it
// (request_admission.go), which a new server's install of its built-in apps
// steps aside for too (requests_first.go); nor does a stopping server wait
// for it among the administrator's changes it lets end
// (administrator_mutation_lifecycle.go). Held from when the request arrived,
// one body sent a byte at a time, by anyone, kept every step of the work in
// the background waiting as long as it lasted, a new server's apps from
// being installed and a server from stopping in time; eight of them held
// every turn a write could have, and everyone's changes were refused as busy
// (2026-12-15).
//
// A body sent as JSON up to apiErrorBodyBytes, as most of the product's are,
// is read before the request takes a turn (refuseAPIUnreadableJSON).

// requestBodyTurnWait is how long a request keeps its turn while the server
// waits for more of its body: longer than one sent in a go takes between its
// pieces on a near network.
const requestBodyTurnWait = 50 * time.Millisecond

// whenBodyCame calls then once the whole of a request's body has come: at
// once for one without a body, or whose body was read before its route; else
// as its route reads the last of it, and never when no one does.
func whenBodyCame(event *core.RequestEvent, then func()) {
	if kept, keeps := event.Get(apiBodyKeptKey).(*apiBodyKept); keeps && !kept.came {
		kept.waiting = append(kept.waiting, then)
		return
	}
	then()
}

// bodyStillComing is whether a request's body hasn't come whole.
func bodyStillComing(event *core.RequestEvent) bool {
	kept, keeps := event.Get(apiBodyKeptKey).(*apiBodyKept)
	return keeps && !kept.came
}

// endBodyWith ends the wait for more of a request's body once ctx ends, when
// the whole hasn't come by then, so that its route isn't held by its sender:
// the route reads it as cut short. done, called as the route is done, leaves
// the connection as it is.
func endBodyWith(ctx context.Context, event *core.RequestEvent) (done func()) {
	control := http.NewResponseController(event.Response)
	stop := context.AfterFunc(ctx, func() { _ = control.SetReadDeadline(time.Now()) })
	whenBodyCame(event, func() { stop() })
	return func() { stop() }
}

// lendTurnWhileBodyComes has a request give back the turns it holds while the
// server waits for more of its body, until the whole has come.
func lendTurnWhileBodyComes(event *core.RequestEvent, turns *requestTurns) {
	if kept, keeps := event.Get(apiBodyKeptKey).(*apiBodyKept); keeps && !kept.came {
		kept.turns, kept.request = turns, event.Request
	}
}

// apiBodyComing is what is known of a body on its way.
type apiBodyComing struct {
	// came is whether the whole of it has come: length bytes, or its end
	// where its sender didn't say how long it is (-1).
	came              bool
	length, bytesCome int64
	// waiting is called once it has (whenBodyCame).
	waiting []func()
	// turns are the request's, given back while the server waits for more of
	// it, and request whose they are (lendTurnWhileBodyComes).
	turns   *requestTurns
	request *http.Request
}

// readNext reads more of the body with read, the request's turn given back
// once it has waited requestBodyTurnWait for it.
func (coming *apiBodyComing) readNext(read func([]byte) (int, error), data []byte) (int, error) {
	if coming.came || coming.turns == nil || !coming.turns.held {
		return read(data)
	}
	given := make(chan struct{})
	wait := time.AfterFunc(requestBodyTurnWait, func() {
		defer close(given)
		coming.turns.give()
	})
	count, err := read(data)
	if !wait.Stop() {
		<-given
	}
	return count, err
}

// arrived notes count more bytes of the body come, and whether that was its
// end. Come whole, the request takes the turn it gave back again — one that
// gets none by requestAdmissionWait goes on without, its sender having
// waited long enough — and what waits for it goes on.
func (coming *apiBodyComing) arrived(count int, ended bool) {
	if coming.came {
		return
	}
	coming.bytesCome += int64(count)
	if !ended && (coming.length < 0 || coming.bytesCome < coming.length) {
		return
	}
	coming.came = true
	if coming.turns != nil && !coming.turns.held {
		coming.turns.take(coming.request)
	}
	for _, then := range coming.waiting {
		then()
	}
	coming.waiting = nil
}
