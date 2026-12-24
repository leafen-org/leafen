package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A panic — a defect in one tool, app or job — ends what panicked, not the
// server. Where Leafen runs work outside an HTTP request's own recovery (the
// MCP SDK runs each call where none reaches; the app platform runs hooks,
// rooms and workers on goroutines of their own, as the durable jobs, their
// deliveries and every background runner do), it recovers here, logs the
// panic with its stack under a diagnostic reference, and that work fails
// (2026-10-14: a structure tool's nil map ended the process for everyone).
// A job that panics fails as its kind fails, under the panic's reference
// (jobs_defect.go); a runner's loop starts again after a rest
// (runGuardedLoop).
//
// Work that goes on after a panic lets go of what it held by defer — a lock,
// a mark that it is under way —, or what starts again finds it held and
// waits on it for good. A runner that takes items in turn guards each one
// (guardedError): the panic is that item's failure, which it goes past as
// past any other, and which rests before it is tried again; ending the loop
// instead, the first item in line would end it at each start and those
// behind it never have their turn.

// A panic met again in the same place within panicLoggedEvery, as by an item
// tried at each turn, isn't logged again: it is given the reference it was
// logged under, which leads to the same stack.
const panicLoggedEvery = time.Minute

type loggedPanic struct {
	reference string
	at        time.Time
}

var loggedPanics = struct {
	sync.Mutex
	places map[string]loggedPanic
}{places: map[string]loggedPanic{}}

// panicReferenceFor is the reference to log a panic under and whether it is
// yet to be logged. Where it was met is the stack it left: the same code
// reached the same way.
func panicReferenceFor(where string, recovered any, attributes []any) (string, bool) {
	stack := [64]uintptr{}
	callers := stack[:runtime.Callers(3, stack[:])]
	place, now := fmt.Sprint(where, recovered, attributes, callers), time.Now()
	loggedPanics.Lock()
	defer loggedPanics.Unlock()
	maps.DeleteFunc(loggedPanics.places, func(_ string, logged loggedPanic) bool { return now.Sub(logged.at) >= panicLoggedEvery })
	if logged, again := loggedPanics.places[place]; again {
		return logged.reference, false
	}
	reference := newDiagnosticReference()
	loggedPanics.places[place] = loggedPanic{reference: reference, at: now}
	return reference, true
}

// logRecoveredPanic logs a recovered panic and gives its reference.
func logRecoveredPanic(app core.App, where string, recovered any, attributes ...any) string {
	reference, fresh := panicReferenceFor(where, recovered, attributes)
	if !fresh {
		return reference
	}
	attributes = append([]any{
		"diagnosticReference", reference, "where", where,
		"panic", fmt.Sprint(recovered), "stack", string(debug.Stack()),
	}, attributes...)
	if app != nil {
		app.Logger().Error("leafen work panicked", attributes...)
	}
	if app == nil || !app.IsDev() {
		productionDiagnosticLogger.Error("leafen work panicked", attributes...)
	}
	return reference
}

// runGuarded runs work, a panic in it logged rather than ending the server.
func runGuarded(app core.App, where string, work func()) {
	defer func() {
		if recovered := recover(); recovered != nil {
			logRecoveredPanic(app, where, recovered)
		}
	}()
	work()
}

// recoveredPanic is the error work that panicked gives: its panic was
// logged under reference.
type recoveredPanic struct{ where, reference string }

func (defect *recoveredPanic) Error() string {
	return fmt.Sprintf("%s stopped on a defect, logged as %s", defect.where, defect.reference)
}

// panicReference is the reference the panic within err was logged under,
// "" when no panic stopped it. An item held for ending the server again
// and again (runner_item_window_marks.go) is stopped as by a defect, under
// its hold's.
func panicReference(err error) string {
	var defect *recoveredPanic
	if errors.As(err, &defect) {
		return defect.reference
	}
	var held *heldItemError
	if errors.As(err, &held) {
		return held.reference
	}
	return ""
}

// guardedError runs work, a panic in it logged and given as its error.
func guardedError(app core.App, where string, work func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &recoveredPanic{where: where, reference: logRecoveredPanic(app, where, recovered)}
		}
	}()
	return work()
}

// guardedReturn is guardedError for work whose own error may carry a defect
// met before it: it says too whether work returned, or a defect stopped it.
func guardedReturn(app core.App, where string, work func() error) (returned bool, err error) {
	err = guardedError(app, where, func() error {
		err := work()
		returned = true
		return err
	})
	return returned, err
}

// runGuardedTransaction runs work in a transaction, a panic in it given as
// its error once the transaction is taken back.
func runGuardedTransaction(app core.App, where string, work func(core.App) error) error {
	return guardedError(app, where, func() error { return app.RunInTransaction(work) })
}

// failOnPanic, deferred in a long one-time run, ends the run as failed when
// it panics: the panic is logged as runGuarded logs one, and failed is given
// its error to end the run as any failure of it ends.
func failOnPanic(app core.App, where string, failed func(error)) {
	if recovered := recover(); recovered != nil {
		failed(&recoveredPanic{where: where, reference: logRecoveredPanic(app, where, recovered)})
	}
}

// A background runner's loop that panics starts again after a rest, from
// what the runner keeps, as it would at the server's next start; the rest
// doubles while the loop keeps panicking within an hour of starting.
const (
	runnerDefectRest     = time.Minute
	runnerDefectRestMost = time.Hour
)

// restAfterDefect is how long an item whose turn failed rests before its
// next: rest, its runner's own, or a runner's rest when a defect stopped it,
// which isn't gone a moment later — the longest for an item held, which
// stays so while it doesn't change.
func restAfterDefect(err error, rest time.Duration) time.Duration {
	if itemHeld(err) {
		return max(rest, runnerDefectRestMost)
	}
	if panicReference(err) != "" {
		return max(rest, runnerDefectRest)
	}
	return rest
}

// runGuardedLoop runs a background runner's loop until it returns, as it
// does once ctx ends, and closes done then. A panic in the loop is logged as
// runGuarded logs one and the loop starts again after its rest: before, the
// panic ended the server, and what panicked, still waiting, ended it again
// at each start.
func runGuardedLoop(ctx context.Context, app core.App, what string, done chan struct{}, loop func(context.Context, chan struct{})) {
	defer close(done)
	rest := runnerDefectRest
	for {
		started, returned := time.Now(), false
		runGuarded(app, what, func() {
			loop(ctx, make(chan struct{}))
			returned = true
		})
		if returned {
			return
		}
		if time.Since(started) > runnerDefectRestMost {
			rest = runnerDefectRest
		}
		if !waitUnlessStopped(ctx, rest) {
			return
		}
		rest = min(2*rest, runnerDefectRestMost)
	}
}

// mcpPanicGuard ends an MCP call that panics with an error — a tool's call
// as the tool's error — and logs the panic.
func mcpPanicGuard(app core.App) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (result mcp.Result, err error) {
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}
				tool := ""
				if call, ok := request.(*mcp.CallToolRequest); ok && call.Params != nil {
					tool = call.Params.Name
				}
				reference := logRecoveredPanic(app, "mcp "+method, recovered, "tool", tool)
				message := "Leafen couldn't finish this call because of a defect, logged as " + reference + "."
				if method == "tools/call" {
					result, err = &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: message}}}, nil
					return
				}
				result, err = nil, errors.New(message)
			}()
			return next(ctx, method, request)
		}
	}
}
