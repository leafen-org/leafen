package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	sqliteDriver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// How the Notion-compatible API answers a database it couldn't write to or
// read, by what asking again would do:
//
//   - busy or locked (SQLITE_BUSY, SQLITE_LOCKED, the write connection's own
//     wait): 409 conflict_error, as a write that met another is
//     (notionCompatibilityErrorWithData);
//   - a read or a write the disk failed, or a file that couldn't be opened
//     (SQLITE_IOERR, SQLITE_CANTOPEN): over in a moment, as a shared folder's
//     or a disk's hiccup is, so 503 service_unavailable with Retry-After — its
//     transaction was rolled back, and a request that kept something before,
//     or whose commit failed without telling, isn't told to send it again;
//   - a full disk (SQLITE_FULL): as every write refused for the disk is, 503
//     with the longer wait and what to do about it (notionServerDiskLow);
//   - a database that can't be written at all (SQLITE_READONLY), and data the
//     disk gave back wrong (SQLITE_IOERR_DATA, SQLITE_IOERR_CORRUPTFS): 500,
//     for asking again changes nothing; the log line says which it was
//     (diagnostic_cause_chain.go).

const notionStorageUnavailable = "The server couldn't reach its storage for a moment, so nothing was saved; try again."

// notionStorageAnswer is what a request the database's storage failed is
// answered, and whether cause is such a failure.
func notionStorageAnswer(event *core.RequestEvent, cause error) (status int, code, message string, data map[string]any, failed bool) {
	takenBack, _ := event.Get(notionTakenBackKey).(bool)
	if requestKeptWrite(event) && !takenBack || unsureTransaction(cause) != nil {
		return 0, "", "", nil, false
	}
	switch {
	case isSQLiteBaseCode(cause, sqlite3.SQLITE_FULL):
		refusal := errors.Join(errServerDiskLow, cause)
		serverDiskRetryAfter(event, refusal)
		return http.StatusServiceUnavailable, "service_unavailable", serverDiskRefusalMessage(event, refusal), nil, true
	case sqliteStorageMomentary(cause):
		event.Response.Header().Set("Retry-After", requestAdmissionRetryAfter)
		return http.StatusServiceUnavailable, "service_unavailable", notionStorageUnavailable,
			map[string]any{"retry_after": requestAdmissionRetryAfter}, true
	}
	return 0, "", "", nil, false
}

// sqliteStorageMomentary is whether err is the database's file failing in a
// way that passes by itself.
func sqliteStorageMomentary(err error) bool {
	if !isSQLiteBaseCode(err, sqlite3.SQLITE_IOERR, sqlite3.SQLITE_CANTOPEN) {
		return false
	}
	lasting := false
	walkErrorTree(err, func(inner error) {
		if failure, ok := inner.(*sqliteDriver.Error); ok {
			switch failure.Code() {
			case sqlite3.SQLITE_IOERR_DATA, sqlite3.SQLITE_IOERR_CORRUPTFS, sqlite3.SQLITE_CANTOPEN_ISDIR, sqlite3.SQLITE_CANTOPEN_SYMLINK:
				lasting = true
			}
		}
	})
	return !lasting
}
