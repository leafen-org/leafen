package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// A request's writes stop with the server, as the collaboration's do
// (ygo_persistence.go runOperationTransaction). Most of its statements bring
// no context of their own, and one still running when the server stopped held
// the write connection through the parts' stop — their last writes found
// the database busy — and went on until the process ended with it, its
// client told nothing but a cut connection (2026-11-17: a profile save held
// across a stop was answered by no one after the stop's 3.6 s, and the
// sign-in sessions' last uses were lost).
//
// A request that may write runs against an app whose transactions the
// server's stop can end (requestWriteApp), and its handler writes through
// that app rather than a part's own (workspace_import_batch.go, as the rest
// do). Once the server begins to stop, those under way get until half its
// time to end (stopRequestWrites), as the collaboration's do, and those
// still running are then stopped, before the server stops its parts: SQLite
// interrupts the statement running, the transaction is rolled back and none
// of it is kept. The request is told busy, as one the server had no turn for
// (serverBusy), when none of its transactions had kept a change before — one
// that changed no row keeps nothing (transactionRowChanges) — the app sends it
// again once the server answers, and is noted as stopped, not as a failure.
//
// A transaction begun after that — a request let in before the stop whose
// call finished arriving after it — runs until the closing writes' time
// (serverStop.closing, shutdown.go), as the collaboration's begun then do, so
// a slow one is stopped before the parts' last writes queued behind it give
// up; and once the parts have stopped, those still running are stopped and
// waited for, and any begun later refused, before PocketBase closes its
// listener (endRequestWrites). Run as any other write, one held by a slow
// write went on past the listener's close, and the process ended with it,
// its client told nothing but a cut connection (2026-11-18: each of 8 calls
// whose last bytes came within 80 ms of the stop).
//
// A transaction is the request's while its handler runs: the app may be
// kept by work the request leaves behind (product_afterwork.go), whose
// writes after the request was answered run as any other. A part first made
// during a request keeps the server's own app (serverAppOf,
// server_own_app.go), for its last writes come once the requests' are ended.

const (
	requestWritesStoreKey = "leafen.requestWrites"
	requestWriteNoteKey   = "leafen.requestWriteNote"
)

// errRequestWriteStopped is a request's statement the server's stop ended.
var errRequestWriteStopped = fmt.Errorf("leafen: the server stopped the request's write: %w", context.Canceled)

// requestWriteStop is what the requests' transactions run under: once it
// ends, the statement running is interrupted and the next refused, each as
// stopped by the server (errRequestWriteStopped) — told apart from one that
// brings its own context and was ended by it, as an administrator's change
// is, whose request keeps its own answer (administrator_mutation_lifecycle.go).
type requestWriteStop struct{ context.Context }

func (stop requestWriteStop) Err() error {
	if stop.Context.Err() != nil {
		return errRequestWriteStopped
	}
	return nil
}

// requestWrites are the transactions of requests under way.
type requestWrites struct {
	mu     sync.Mutex
	active int
	idle   chan struct{}    // closed while none runs
	ended  bool             // the server ended them: one begun now is refused
	stop   requestWriteStop // what one begun now runs under
	cancel context.CancelFunc
}

func requestWritesOf(app core.App) *requestWrites {
	writes, _ := app.Store().GetOrSet(requestWritesStoreKey, func() any {
		stop, cancel := context.WithCancel(context.Background())
		idle := make(chan struct{})
		close(idle)
		return &requestWrites{idle: idle, stop: requestWriteStop{stop}, cancel: cancel}
	}).(*requestWrites)
	return writes
}

// begin counts a request's transaction under way and gives the stop its
// statements run under; false once the server ended the requests' writes.
func (writes *requestWrites) begin() (context.Context, func(), bool) {
	writes.mu.Lock()
	defer writes.mu.Unlock()
	if writes.ended {
		return nil, nil, false
	}
	if writes.active == 0 {
		writes.idle = make(chan struct{})
	}
	writes.active++
	return writes.stop, writes.end, true
}

func (writes *requestWrites) end() {
	writes.mu.Lock()
	defer writes.mu.Unlock()
	writes.active--
	if writes.active == 0 {
		close(writes.idle)
	}
}

// stopRequestWrites lets the requests' transactions under way end until a
// closing server's stop.underWay (zero, not at all), then stops those still
// running; those begun from then on run until stop.closing (zero, until
// endRequestWrites).
func stopRequestWrites(ctx context.Context, app core.App, stop serverStop) {
	writes := requestWritesOf(app)
	writes.mu.Lock()
	idle := writes.idle
	writes.mu.Unlock()
	if !stop.underWay.IsZero() {
		timer := time.NewTimer(time.Until(stop.underWay))
		select {
		case <-idle:
		case <-timer.C:
		case <-ctx.Done():
		}
		timer.Stop()
	}
	closing, cancel := context.WithCancel(context.Background())
	if !stop.closing.IsZero() {
		closing, cancel = context.WithDeadline(context.Background(), stop.closing)
	}
	writes.mu.Lock()
	underWay := writes.cancel
	writes.stop, writes.cancel = requestWriteStop{closing}, cancel
	writes.mu.Unlock()
	underWay()
}

// endRequestWrites stops the requests' transactions still running, refuses
// those begun from now on, and waits until those running have ended or ctx
// does: once a closing server's parts have stopped, before the read log and
// the replica write their last and PocketBase closes its listener, which
// gives the requests still under way a second to be answered.
func endRequestWrites(ctx context.Context, app core.App) {
	writes := requestWritesOf(app)
	writes.mu.Lock()
	writes.ended = true
	cancel, idle := writes.cancel, writes.idle
	writes.mu.Unlock()
	cancel()
	select {
	case <-idle:
	case <-ctx.Done():
	}
}

// requestWriteNote is how a request's transactions went: its own, and the
// collaboration's writes made for it (noteRequestWriteKept), which run on the
// collaboration's own app — counted only as its own, an MCP call whose rows
// the collaboration had made was told busy when the stop ended its next
// write, and its agent made them twice (2026-11-29).
type requestWriteNote struct {
	answered  atomic.Bool // its handler returned
	committed atomic.Bool // one of its transactions ended having changed a row
	unsure    atomic.Bool // one's commit failed, and whether it was kept isn't known (transaction_outcome.go)
	stopped   atomic.Bool // the server stopped one, or the request before it answered
}

type requestWriteNoteContextKey struct{}

// requestWriteAskerContextKey holds the note of the request an inner
// operation runs for (serveInnerOperation): what the operation keeps is that
// request's too, or an agent's call the server's stop then ended would be
// told that nothing of it was kept, and made again.
type requestWriteAskerContextKey struct{}

// carryRequestWriteNote is to, an inner operation's context, naming the
// request it runs for, whose context is from.
func carryRequestWriteNote(from, to context.Context) context.Context {
	if note, ok := from.Value(requestWriteNoteContextKey{}).(*requestWriteNote); ok {
		return context.WithValue(to, requestWriteAskerContextKey{}, note)
	}
	return to
}

// noteRequestWriteKept notes a write kept for the request whose context
// ctx is, or derives from, while it hasn't answered.
func noteRequestWriteKept(ctx context.Context) {
	if ctx == nil {
		return
	}
	if note, ok := ctx.Value(requestWriteNoteContextKey{}).(*requestWriteNote); ok && !note.answered.Load() {
		note.committed.Store(true)
	}
}

// noteRequestWriteUnsure notes, for the request whose context ctx is, that
// whether one of its transactions was kept isn't known, or now is.
func noteRequestWriteUnsure(ctx context.Context, unsure bool) {
	if ctx == nil {
		return
	}
	if note, ok := ctx.Value(requestWriteNoteContextKey{}).(*requestWriteNote); ok && !note.answered.Load() {
		note.unsure.Store(unsure)
	}
}

// requestWriteApp is the app a request that may write runs against.
type requestWriteApp struct {
	core.App
	writes *requestWrites
	note   *requestWriteNote
}

func (app requestWriteApp) RunInTransaction(fn func(txApp core.App) error) error {
	if app.note.answered.Load() {
		return app.App.RunInTransaction(fn)
	}
	stop, end, ok := app.writes.begin()
	if !ok {
		// Begun once the server ended the requests' writes: none of it runs.
		app.note.stopped.Store(true)
		return errRequestWriteStopped
	}
	defer end()
	changed := true
	outcome, err := runTransactionTelling(app.App, func(txApp core.App) error {
		// Its statements run under the stop; its commit, after fn, does not.
		defer interruptWriteStatementsOn(app.App, stop)()
		before, counted := transactionRowChanges(txApp)
		if err := fn(txApp); err != nil {
			return err
		}
		if after, ok := transactionRowChanges(txApp); counted && ok && after == before {
			changed = false
		}
		// One the stop ended part way is rolled back whole, though fn went on.
		return stop.Err()
	})
	err = outcome.failure(app.App, err)
	switch {
	case (err == nil || outcome.kept) && changed:
		app.note.committed.Store(true)
	case requestWriteStoppedBy(err):
		app.note.stopped.Store(true)
	case unsureTransaction(err) != nil:
		app.note.unsure.Store(true)
	}
	return err
}

// unseenWriteApp is a request's app for writes no one sees and that are
// taken away again unless the request's own write shows them: under the
// same stop, and not counted as kept, so that a request refused before it
// showed anything is answered as one that kept nothing.
func unseenWriteApp(app core.App) core.App {
	if kept, ok := app.(*mcpCallApp); ok {
		app = kept.App
		if call := kept.call.Load(); call != nil {
			app = call.app
		}
	}
	if asked, ok := app.(requestWriteApp); ok {
		asked.note = &requestWriteNote{}
		return asked
	}
	return app
}

// transactionRowChanges is how many rows the connection of a transaction has
// changed since it opened, triggers' changes among them; false when it could
// not be read. A transaction that changed none kept nothing, though it ended:
// a read in one, as a read snapshot reads once the server's stop has closed
// their pool (runReadSnapshot). Counted as kept, an MCP call the stop ended
// before it made its page, its client check read so, was told its answer was
// lost after part of it was saved rather than busy (2026-11-18).
func transactionRowChanges(txApp core.App) (int64, bool) {
	var changes int64
	// dropped read: unread, the transaction is taken as one of no change counted
	if err := txApp.NonconcurrentDB().NewQuery(`SELECT total_changes()`).Row(&changes); err != nil {
		return 0, false
	}
	return changes, true
}

// requestWriteStoppedBy is whether err is a request's transaction the
// server's stop ended — with its rollback's failure beside it when SQLite
// had already rolled the interrupted transaction back.
func requestWriteStoppedBy(err error) bool {
	if errors.Is(err, errRequestWriteStopped) {
		return true
	}
	var combined dbx.Errors
	if errors.As(err, &combined) {
		for _, child := range combined {
			if requestWriteStoppedBy(child) {
				return true
			}
		}
	}
	return false
}

// requestMayWrite is whether a request is one that may write.
func requestMayWrite(request *http.Request) bool {
	switch request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// registerRequestWriteStop has the requests that may write run against an
// app whose transactions the server's stop ends, and a request whose write
// it ended told busy when its handler answered nothing.
func registerRequestWriteStop(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		// Before the sign-in with a key, whose app keeps this one (user_key_auth.go).
		Id: "leafenRequestWriteStop", Priority: apis.DefaultPanicRecoverMiddlewarePriority + 2,
		Func: func(request *core.RequestEvent) error {
			if !requestMayWrite(request.Request) {
				return request.Next()
			}
			note := &requestWriteNote{}
			defer note.answered.Store(true)
			request.Set(requestWriteNoteKey, note)
			request.Request = request.Request.WithContext(context.WithValue(request.Request.Context(), requestWriteNoteContextKey{}, note))
			request.App = requestWriteApp{App: request.App, writes: requestWritesOf(request.App), note: note}
			asker, inner := request.Request.Context().Value(requestWriteAskerContextKey{}).(*requestWriteNote)
			err := request.Next()
			if inner && note.committed.Load() && !asker.answered.Load() {
				asker.committed.Store(true)
			}
			if !request.Written() && requestWriteStopped(request) {
				return serverBusy(request)
			}
			return err
		},
	})
}

// requestWriteStopped is whether the server's stop ended a request's
// transaction with none of its transactions kept before: none of it kept.
func requestWriteStopped(event *core.RequestEvent) bool {
	if event == nil {
		return false
	}
	note, _ := event.Get(requestWriteNoteKey).(*requestWriteNote)
	return note != nil && note.stopped.Load() && !note.committed.Load()
}

// endedByServerStop is whether a request answered status is one to tell
// busy for the server's stop: the stop ended its write with none of it kept,
// or may be why it was answered so (stopMayBeWhy).
func endedByServerStop(event *core.RequestEvent, status int) bool {
	return status >= http.StatusBadRequest && (requestWriteStopped(event) || stopMayBeWhy(event, status))
}

// stoppedRequestAnswer is what a failed request of Leafen's own API is
// answered when the server's stop ended it (endedByServerStop): told to come
// again after the wait, in the busy answer's words — but for a failure other
// than its write's, which says the server is away under its route's own code
// (requestFailureStatus). Any other is as it was.
func stoppedRequestAnswer(event *core.RequestEvent, status int, code, message string) (int, string, string) {
	if !endedByServerStop(event, status) {
		return status, code, message
	}
	busyStatus, busyCode, busyMessage := serverStopBusyAnswer(event)
	if status >= http.StatusInternalServerError && !requestWriteStopped(event) {
		return busyStatus, code, message
	}
	return busyStatus, busyCode, busyMessage
}

// serverStopBusyAnswer is the answer to a request the server's stop ended
// with nothing of it kept, its wait and its connection's end set on it: the
// one to a request that comes once the server is stopping.
func serverStopBusyAnswer(event *core.RequestEvent) (int, string, string) {
	header := event.Response.Header()
	header.Set("Retry-After", requestAdmissionRetryAfter)
	header.Set("Connection", "close")
	return http.StatusServiceUnavailable, errorCodeServerBusy, serverBusyMessage
}
