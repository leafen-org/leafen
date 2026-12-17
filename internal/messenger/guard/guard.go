// Package guard keeps a panic in the messenger's own goroutines from ending
// the server: work it runs outside a request — where no request's recovery
// reaches — logs a panic with its stack and stops there; a loop meant to run
// for the server's life starts again after a rest, a minute doubling to an
// hour while it keeps panicking within an hour of starting, as Leafen's own
// runners do (internal/app's runGuardedLoop).
package guard

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// Rests between a loop's panics and its start again.
var (
	firstRest = time.Minute
	mostRest  = time.Hour
)

// Logged is where panics are told; the server's own log by default.
var Logged = slog.Default

func logPanic(where string, recovered any) {
	Logged().Error("leafen messenger work panicked", "where", where, "panic", fmt.Sprint(recovered), "stack", string(debug.Stack()))
}

// quiet is how long one place's failures stay untold after one was: what
// fails at every call is said once a minute, with how many there were.
const quiet = time.Minute

var told = struct {
	sync.Mutex
	at     map[string]time.Time
	missed map[string]int
}{at: map[string]time.Time{}, missed: map[string]int{}}

// Failed logs that work a person or an app asked for failed on the server's
// side, where they are told no more than that; not that they left before it
// ended. where is one of the messenger's own names, never what they sent.
func Failed(where string, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	now := time.Now()
	told.Lock()
	if now.Sub(told.at[where]) < quiet {
		told.missed[where]++
		told.Unlock()
		return
	}
	missed := told.missed[where]
	told.at[where] = now
	delete(told.missed, where)
	told.Unlock()
	Logged().Error("leafen messenger work failed", "where", where, "error", err.Error(), "untold", missed)
}

// Panicked logs a panic someone else recovered, with its stack.
func Panicked(where string, recovered any) { logPanic(where, recovered) }

// Run runs work, a panic in it logged rather than ending the server; ok
// says it ended without one.
func Run(where string, work func()) (ok bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			logPanic(where, recovered)
			ok = false
		}
	}()
	work()
	return true
}

// Go runs work on a goroutine of its own, guarded.
func Go(where string, work func()) {
	go Run(where, work)
}

// After runs work once a while has passed, guarded; its timer may stop it
// before.
func After(wait time.Duration, where string, work func()) *time.Timer {
	return time.AfterFunc(wait, func() { Run(where, work) })
}

// Loop runs a loop meant to last until it returns; one that panics starts
// again after its rest.
func Loop(where string, loop func()) { LoopUntil(nil, where, loop) }

// LoopUntil is Loop for one that is over once over is closed: it isn't
// started then, nor rested for.
func LoopUntil(over <-chan struct{}, where string, loop func()) {
	rest := firstRest
	for {
		select {
		case <-over:
			return
		default:
		}
		started := time.Now()
		if Run(where, loop) {
			return
		}
		if time.Since(started) > mostRest {
			rest = firstRest
		}
		select {
		case <-over:
		case <-time.After(rest):
		}
		rest = min(2*rest, mostRest)
	}
}

// GoLoop runs Loop on a goroutine of its own.
func GoLoop(where string, loop func()) {
	go Loop(where, loop)
}
