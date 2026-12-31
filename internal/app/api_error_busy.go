package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A request that failed because the database stayed busy — a write that
// waited out its time for the write connection or for SQLite's lock
// (sqlite_write_gate.go) — wrote none of what it waited to write: it is
// answered as one the server had no turn for (serverBusy), 503 with
// Retry-After, whatever failure the route would have said, and the app sends
// it again once the write holding the database ends (apiTransport.ts), as
// Notion's API answers such a write (notion_compatibility_routes.go). A route
// that says busy in its own words (…_DATABASE_BUSY) keeps them, with the same
// Retry-After, by which the app sends it again too (serverBusy.ts). One that
// kept a transaction of its own before, or may have, is answered as it was and
// told no wait: sending it again would do that part twice — the same rule as a
// write the server's stop ended (request_write_stop.go). 2026-11-18: an app's window opened on a file
// stayed on "앱을 여는 중…" while a slow write held the database and then
// failed, its session refused with 500 LEAFEN_APP_PLATFORM_FAILED. 2026-12-28:
// an account made while a write held the database for ten seconds came back as
// a failure with no reason, as the routes of accounts and logins say busy in
// their own words and no wait was told.
func busyRequestAnswer(event *core.RequestEvent, status int, code, message string, cause error) (int, string, string) {
	if requestKeptWrite(event) {
		return status, code, message
	}
	if saysDatabaseBusy(code) {
		if isSQLiteBusyError(cause) {
			event.Response.Header().Set("Retry-After", requestAdmissionRetryAfter)
		}
		return status, code, message
	}
	return busyAnswer(event.Response.Header(), status, code, message, cause)
}

// saysDatabaseBusy is whether a code is a route's own for a database that
// stayed busy, as every such code ends.
func saysDatabaseBusy(code string) bool {
	return strings.HasSuffix(code, "_DATABASE_BUSY")
}

// busyAnswer is that rule for a failure that kept nothing it wrote, answered
// with header: a server's failure whose cause is a database that stayed busy
// is the shared busy answer, 503 with Retry-After — one its route answers 503
// under a code that says nothing of it as well.
func busyAnswer(header http.Header, status int, code, message string, cause error) (int, string, string) {
	failed := status == http.StatusInternalServerError || status == http.StatusServiceUnavailable
	if !failed || !isSQLiteBusyError(cause) {
		return status, code, message
	}
	header.Set("Retry-After", requestAdmissionRetryAfter)
	return http.StatusServiceUnavailable, errorCodeServerBusy, serverBusyMessage
}

// requestKeptWrite is whether one of a request's transactions was kept, or
// may have been: its commit failed, and what came of it isn't known.
func requestKeptWrite(event *core.RequestEvent) bool {
	note, _ := event.Get(requestWriteNoteKey).(*requestWriteNote)
	return note != nil && (note.committed.Load() || note.unsure.Load())
}
