package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"runtime"
	"time"

	"modernc.org/sqlite"
	sqlitecodes "modernc.org/sqlite/lib"
)

// The file takes one write at a time, and the writes take turns at it here,
// first come, first served. SQLite itself has whoever finds the file held
// look again after a few, then more, milliseconds, and gives up after five
// seconds: a run of many writes — an import, old messages let go of — that
// took the file again as it let go left nobody's look finding it free, and
// people's messages were refused.
//
// Whatever writes the file once it is open does so in a turn (InTurn). What
// holds it past these turns, another program or a copy being made, is waited
// for as SQLite does, its five seconds, once the turn came.

// turnWait is how long a write waits for its turn where its context doesn't
// end before, as long as a write of the server's own data waits.
const turnWait = 10 * time.Second

// ErrBusy is a write the file wasn't free for in time: nothing of it was
// written, and it may be asked again.
var ErrBusy = errors.New("messenger store: the file was not free in time")

// errWithin is a write begun within another, which would wait for itself.
var errWithin = errors.New("messenger store: a write begun within another")

// InTurn runs what writes the file once those who asked before have written,
// nobody else writing until it returns. It waits no longer than its context
// and turnWait, is then refused (ErrBusy), and runs nothing.
func (store *Store) InTurn(ctx context.Context, work func() error) error {
	select {
	case store.turn <- struct{}{}:
	default:
		if begunWithin() {
			return errWithin
		}
		end := time.NewTimer(turnWait)
		defer end.Stop()
		select {
		case store.turn <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		case <-end.C:
			return ErrBusy
		}
	}
	defer func() { <-store.turn }()
	return work()
}

// begunWithin says whether InTurn was called by what InTurn runs: the one
// that has the turn is then further up the same calls.
func begunWithin() bool {
	var calls [64]uintptr
	self := ""
	for skip := 2; ; skip += len(calls) {
		count := runtime.Callers(skip, calls[:])
		for frames, more := runtime.CallersFrames(calls[:count]), count > 0; more; {
			var frame runtime.Frame
			frame, more = frames.Next()
			if self == "" {
				self = frame.Function
			} else if frame.Function == self {
				return true
			}
		}
		if count < len(calls) {
			return false
		}
	}
}

// exec is one statement that writes the file, in its turn.
func (store *Store) exec(ctx context.Context, query string, args ...any) (result sql.Result, err error) {
	err = store.InTurn(ctx, func() error {
		result, err = store.db.ExecContext(ctx, query, args...)
		return notFree(err)
	})
	return result, err
}

// notFree has a write SQLite gave up waiting to begin said as ErrBusy too.
func notFree(err error) error {
	var refused *sqlite.Error
	if errors.As(err, &refused) && refused.Code()&0xff == sqlitecodes.SQLITE_BUSY {
		return fmt.Errorf("%w: %w", ErrBusy, err)
	}
	return err
}
