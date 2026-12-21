package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	sqliteDriver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// What a failure's log line says of its cause besides its class: the classes
// of the errors it wraps, outermost first; SQLite's own code, base and
// extended, when the database failed; and whether a time ran out or the work
// was called off. Told by its outermost class alone, a write the database
// refused, one that ran out of time and a defect all read "*fmt.wrapError",
// and whoever runs the server had nothing to look for. None of it is an
// error's words, which may hold what people wrote, a name or an address.

const (
	diagnosticCauseChainMost  = 12  // errors named in one line
	diagnosticCauseChainBytes = 400 // and how long the line of them may be
	diagnosticAnswerPathMost  = 5   // places named in one line
)

// diagnosticCauseAttributes are a cause's class and what it wraps, as a log
// line names them; none for no cause.
func diagnosticCauseAttributes(cause error) []any {
	if cause == nil {
		return nil
	}
	attributes := []any{"causeClass", diagnosticCauseClass(cause)}
	classes, code := []string{}, 0
	timedOut, canceled := false, false
	walkErrorTree(cause, func(err error) {
		classes = append(classes, fmt.Sprintf("%T", err))
		switch failure := err.(type) {
		case *sqliteDriver.Error:
			if code == 0 {
				code = failure.Code()
			}
			canceled = canceled || failure.Code()&0xff == sqlite3.SQLITE_INTERRUPT
		case interface{ Timeout() bool }:
			timedOut = timedOut || failure.Timeout()
		}
		timedOut = timedOut || err == context.DeadlineExceeded || err == os.ErrDeadlineExceeded
		canceled = canceled || err == context.Canceled
	})
	if len(classes) > 1 {
		chain := strings.Join(classes, " > ")
		if len(chain) > diagnosticCauseChainBytes {
			chain = chain[:diagnosticCauseChainBytes]
		}
		attributes = append(attributes, "causeChain", chain)
	}
	if code != 0 {
		attributes = append(attributes, "sqliteCode", code&0xff, "sqliteExtendedCode", code)
	}
	if timedOut || waitedOutForWriteConnection(cause) {
		attributes = append(attributes, "timedOut", true)
	}
	if canceled {
		attributes = append(attributes, "canceled", true)
	}
	return attributes
}

// diagnosticLeadingCode is the first of Leafen's own codes a failure's words
// start with, other than outer: a wrapper that puts its code before what it
// wraps ("LEAFEN_YGO_PERSISTENCE_FAILED: …") names the step that failed, and
// the code alone is said, never the words after it.
func diagnosticLeadingCode(cause error, outer string) string {
	found := ""
	walkErrorTree(cause, func(err error) {
		code, _, _ := strings.Cut(err.Error(), ":")
		if found == "" && code != outer && strings.HasPrefix(code, "LEAFEN_") &&
			strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") == "" {
			found = code
		}
	})
	return found
}

// walkErrorTree visits err and what it wraps, outermost first, each branch in
// its order, at most diagnosticCauseChainMost of them: what errors.Is and
// errors.As walk, and the errors a transaction's failure keeps beside its
// rollback's (dbx.Errors), which they don't.
func walkErrorTree(err error, visit func(error)) {
	left := diagnosticCauseChainMost
	var walk func(error)
	walk = func(err error) {
		if err == nil || left == 0 {
			return
		}
		left--
		visit(err)
		switch wrapped := err.(type) {
		case dbx.Errors:
			for _, inner := range wrapped {
				walk(inner)
			}
		case interface{ Unwrap() []error }:
			for _, inner := range wrapped.Unwrap() {
				walk(inner)
			}
		case interface{ Unwrap() error }:
			walk(wrapped.Unwrap())
		}
	}
	walk(err)
}

// How far a request's write was when it failed, as its log line says it:
// before anything of it was saved, as its save was committed, or after some
// of it was saved.
const (
	requestWriteStageBefore = "before-save"
	requestWriteStageSaving = "commit-failed"
	requestWriteStageAfter  = "after-save"
)

// requestWriteStage is how far the write of a request that failed for cause
// was; "" for a request that may not write.
func requestWriteStage(event *core.RequestEvent, cause error) string {
	note, _ := event.Get(requestWriteNoteKey).(*requestWriteNote)
	commit := (*transactionUnsureError)(nil)
	switch {
	case note == nil:
		return ""
	case note.committed.Load():
		return requestWriteStageAfter
	case note.unsure.Load() || errors.As(cause, &commit):
		return requestWriteStageSaving
	}
	return requestWriteStageBefore
}

// diagnosticAnswerPath names the places in the app's code a failure's answer
// came through, nearest first, past the writers every failure is answered by:
// a route's steps answer their failures through one helper, whose line alone
// doesn't say which step failed.
func diagnosticAnswerPath() string {
	callers := make([]uintptr, 24)
	frames := runtime.CallersFrames(callers[:runtime.Callers(2, callers)])
	places := []string{}
	for {
		frame, more := frames.Next()
		file := strings.ReplaceAll(frame.File, "\\", "/")
		_, inside, found := strings.Cut(file, "/internal/app/")
		if found && !diagnosticAnswerWriters[inside] {
			places = append(places, fmt.Sprintf("%s:%d", inside, frame.Line))
		}
		if !more || len(places) == diagnosticAnswerPathMost {
			return strings.Join(places, " < ")
		}
	}
}

// diagnosticAnswerWriters are the files of the failure writers every route
// answers through.
var diagnosticAnswerWriters = map[string]bool{
	"diagnostic.go": true, "diagnostic_cause_chain.go": true, "api_failure_answer.go": true, "notion_compatibility_routes.go": true,
}

// logKeptWriteStep logs a step after a kept write that failed, the request
// answered by what was kept: what it left undone, its cause and how far the
// write was, as a failed request's line says them.
func logKeptWriteStep(app core.App, step string, cause error, sourcePosition string, extra ...any) {
	if app == nil || cause == nil || onlyCalledOff(cause) {
		return
	}
	attributes := append([]any{
		"diagnosticReference", newDiagnosticReference(),
		"stage", safeDiagnosticToken(step),
		"writeStage", requestWriteStageAfter,
		"sourcePosition", sourcePosition,
	}, append(diagnosticCauseAttributes(cause), extra...)...)
	if code := firstNonempty(diagnosticCauseCode(cause, ""), diagnosticLeadingCode(cause, "")); code != "" {
		attributes = append(attributes, "causeCode", safeDiagnosticToken(code))
	}
	const said = "leafen saved a write, then failed a step after it"
	app.Logger().Warn(said, attributes...)
	if !app.IsDev() {
		productionDiagnosticLogger.Warn(said, attributes...)
	}
}
