package app

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	sqliteDriver "modernc.org/sqlite"
)

// A read or a check that decides a refusal — not found, invalid, changed
// meanwhile, not one this person reaches — decides it by what it found: no
// row, a row that differs, a constraint the database kept. When what stopped
// it was the database itself — busy, locked, unable to open, full, any other
// SQLite failure, or a write that waited out its turn for the write
// connection — or the read ended before it was answered, its request over or
// its pool or connection closed beneath it as the server's parts stop
// (readEndedUnanswered) — it found nothing, and telling the refusal says what isn't so
// (2026-11-18: a read the database failed was told as a 409 "Couldn't read
// the source block.", a 404 or "changed meanwhile"; a busy database never
// reached the busy answer). Such a failure goes on as itself, its cause
// kept, and is answered as the server's failure — told busy when the
// database stayed busy (api_error_busy.go) — while a real refusal keeps its
// words.

// storageFailure is whether err is the database failing rather than telling
// what it found.
func storageFailure(err error) bool {
	if err == nil || errors.Is(err, sql.ErrNoRows) || isSQLiteConstraintError(err) {
		return false
	}
	if waitedOutForWriteConnection(err) || readEndedUnanswered(err) {
		return true
	}
	var sqliteError *sqliteDriver.Error
	if errors.As(err, &sqliteError) {
		return true
	}
	var combined dbx.Errors
	return errors.As(err, &combined) && slices.ContainsFunc(combined, storageFailure)
}

// errDatabaseClosed is what database/sql answers a statement on a pool that
// was closed, which it keeps to itself: asked once of one that never opens.
var errDatabaseClosed = func() error {
	pool := sql.OpenDB(closedPoolConnector{})
	_ = pool.Close()
	return pool.PingContext(context.Background())
}()

// closedPoolConnector opens no connection.
type closedPoolConnector struct{}

func (closedPoolConnector) Connect(context.Context) (driver.Conn, error) {
	return nil, driver.ErrBadConn
}

func (closedPoolConnector) Driver() driver.Driver { return nil }

// readEndedUnanswered is whether err is a statement that ended before the
// database answered it: its request's context canceled — the client left, or
// the server's stop ended it (errRequestWriteStopped) — or the pool, the
// connection or the transaction it ran on closed, as a stopping server
// closes them while the requests under way still run: an agent's call was
// told its own page was outside its connection's workspaces so (2026-12-15).
// A time limit that ran out is its asker's own, who says what that means.
func readEndedUnanswered(err error) bool {
	for _, ended := range []error{context.Canceled, errDatabaseClosed, sql.ErrConnDone, sql.ErrTxDone, driver.ErrBadConn} {
		if errors.Is(err, ended) {
			return true
		}
	}
	return false
}

// refusedUnlessStorage is refusal for a read or check err stopped, unless
// the database failed it: then err itself, a failure.
func refusedUnlessStorage(refusal, err error) error {
	if storageFailure(err) {
		return err
	}
	return refusal
}

// mcpRefusedUnlessStorage is refusedUnlessStorage for an MCP tool: the
// database's failure is the tool's (errMCPToolFailed) with its cause, which
// mcpToolReasons words busy when the database stayed busy. A failure a step
// beneath already told as the tool's, whatever made it, stays one.
func mcpRefusedUnlessStorage(refusal, err error) error {
	if errors.Is(err, errMCPToolFailed) {
		return err
	}
	if storageFailure(err) {
		return failedBecause(errMCPToolFailed, err)
	}
	return refusal
}

// refusalUnlessStorage answers refuse — which writes a route's refusal — for
// a read or check err stopped, unless the database failed it: then err
// itself, which the route answers as the server's failure (busy when the
// database stayed busy), never as the refusal.
func refusalUnlessStorage(err error, refuse func() error) error {
	if storageFailure(err) {
		return err
	}
	return refuse()
}
