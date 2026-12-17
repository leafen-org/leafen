package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	sqlite3 "modernc.org/sqlite/lib"
)

// A command on a server's data — backup, account, connect … (serverData) —
// writes beside the server, in a process of its own, and SQLite gives the
// write lock to whoever asks while it is free: the server's writes hand
// their one connection on at once (sqlite_write_gate.go), so on a busy
// server it is free for moments, and SQLite's own wait, asking again a tenth
// of a second later, met few of them and ended after ten seconds as
// "database is locked" (measured beside a server on a small machine, 24
// people making pages: a wait of 3.9 s at the longest, 0.5 s asking every
// two milliseconds). So a command asks often, and for longer than a request
// of the server may: no one else waits behind it, and the person who ran it
// had only to run it again.

const (
	// besideServerWait is how long a command waits for its turn to write.
	besideServerWait = time.Minute
	// besideServerAgain is how soon it asks again.
	besideServerAgain = 2 * time.Millisecond
)

// besideServer is set while the command line runs a command on a server's
// data (Execute), never by a server.
var besideServer bool

// writeConnectionWaitNow is how long a write of this process waits in all,
// when its context gives no deadline.
func writeConnectionWaitNow() time.Duration {
	if besideServer {
		return besideServerWait
	}
	return writeConnectionWait
}

// besideServerAsksOften has a command's write connection answer busy at
// once, its holder asking again (onceFree); a server's keeps SQLite's wait.
func besideServerAsksOften(conn *statementCachingConn) error {
	if !besideServer {
		return nil
	}
	return conn.setBusyTimeout(0)
}

// onceFree runs what may ask for the database's write lock — a transaction's
// begin, a statement outside one — and in a command runs it again while
// another process holds the lock, until the holder's wait or ctx ends: one
// answered busy has done nothing.
func onceFree[Answer any](holder *writeConnectionHolder, ctx context.Context, ask func() (Answer, error)) (Answer, error) {
	for {
		answer, err := ask()
		if err == nil || !besideServer || !isSQLiteBaseCode(err, sqlite3.SQLITE_BUSY) || !time.Now().Before(holder.end) {
			return answer, err
		}
		again := time.NewTimer(besideServerAgain)
		select {
		case <-ctx.Done():
			again.Stop()
			return answer, err
		case <-again.C:
		}
	}
}

// besideServerBusy says a command's wait for its turn to write ended, in
// words for whoever ran it; any other error is as it was.
func besideServerBusy(err error) error {
	if err == nil || !besideServer || !isSQLiteBusyError(err) || errors.Is(err, context.Canceled) {
		return err
	}
	return fmt.Errorf("the running server wrote to its data without a break, and this command got no turn in %.0f seconds; "+
		"run it again in a moment (%w)", besideServerWait.Seconds(), err)
}
