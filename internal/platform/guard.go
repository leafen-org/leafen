package platform

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"leafen.org/leafen/internal/appengine"
)

// A panic — a defect in the platform's own code — ends what panicked, not
// the server. Where the platform works outside a request, which the
// server's router recovers — its schedules' loop, a batch of scheduled runs,
// each run, what interrupts an app's SQL past its time, an app's call to a
// service — and in what answers an app's worker (a host call: a panic there
// would leave the engine's child waiting), it recovers here as the server's own runners do
// (internal/app's panic guard): the panic is logged with its stack under a
// diagnostic reference, a scheduled run that panicked fails alone saying
// that reference, and the schedules' loop starts again after a rest, which
// doubles while it keeps panicking within an hour of starting.

// panicLog is where a panic is logged: the server's log, as its other
// diagnostics are.
var panicLog = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

// logPanic logs a recovered panic and gives its diagnostic reference.
func logPanic(where string, recovered any) string {
	reference := diagnosticReference()
	panicLog.Error("leafen work panicked", "diagnosticReference", reference, "service", Name, "where", where,
		"panic", fmt.Sprint(recovered), "stack", string(debug.Stack()))
	return reference
}

// diagnosticReference is a reference of the server's shape, LF-XXXXXXXXXXXX-XXXXXX.
func diagnosticReference() string {
	value := make([]byte, 9)
	_, _ = rand.Read(value)
	encoded := strings.ToUpper(hex.EncodeToString(value))
	return "LF-" + encoded[:12] + "-" + encoded[12:]
}

// guardedExit, deferred in a goroutine, logs a panic in it rather than
// ending the server.
func guardedExit(where string) {
	if recovered := recover(); recovered != nil {
		logPanic(where, recovered)
	}
}

// panicked is the error of work that panicked: its panic was logged under reference.
type panicked struct{ where, reference string }

func (defect *panicked) Error() string {
	return fmt.Sprintf("%s stopped on a defect, logged as %s", defect.where, defect.reference)
}

// guarded runs work, a panic in it logged rather than ending the server; it
// says whether work returned.
func guarded(where string, work func()) (returned bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			logPanic(where, recovered)
		}
	}()
	work()
	return true
}

// A loop that panics starts again after loopRest, doubled while it keeps
// panicking, up to loopRestMost.
const (
	loopRest     = time.Minute
	loopRestMost = time.Hour
)

// guardedLoop runs a loop of the platform's until it returns, starting it
// again after its rest when it panics — but not once the server's stop
// began.
func (service *Service) guardedLoop(what string, loop func()) {
	rest, opening := loopRest, service.openings.Now()
	for {
		started := time.Now()
		if guarded(what, loop) || opening.Over() {
			return
		}
		if time.Since(started) > loopRestMost {
			rest = loopRest
		}
		select {
		case <-opening.Stopping():
			return
		case <-time.After(rest):
		}
		rest = min(2*rest, loopRestMost)
	}
}

// guardedUnknown answers a host function this Leafen hasn't heard of.
func guardedUnknown(ctx context.Context, name string) []byte {
	_, err := notHere(name)(ctx, nil)
	said, _ := toldNo(err)
	return said
}

// guardedHosts answers a host call that panics with an error to the app's
// worker, its panic logged: the call it was part of ends as the worker
// takes the error, and the engine's child goes back to rest rather than
// waiting for an answer that never comes.
func guardedHosts(hosts map[string]appengine.HostFunc) map[string]appengine.HostFunc {
	for name, host := range hosts {
		hosts[name] = func(ctx context.Context, payload []byte) (answer []byte, err error) {
			defer func() {
				if recovered := recover(); recovered != nil {
					answer, err = nil, &panicked{where: name, reference: logPanic("the host call "+name, recovered)}
				}
			}()
			answer, err = host(ctx, payload)
			// A no with a reason is told with it, whichever function said it (refusals.go).
			if said, has := toldNo(err); has {
				return said, nil
			}
			return answer, err
		}
	}
	return hosts
}
