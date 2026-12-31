package datafiles

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"time"

	"modernc.org/sqlite"
)

// A log a large change left, a gigabyte and more, goes into its file with the
// next change: SQLite puts a long log there as it commits. So the first person to
// make a folder after such a start waited for all of it, and with them everyone
// who changed anything of that service. The log is put in the file beside the
// changes instead, by connections of its own, begun as the service has its file
// open: a change that finds another at it leaves it to that.
//
// Once all of the log is in the file the next change starts it over, and no
// reader begun then keeps it. A replica that is yet to open the file goes on from
// its place in the log (replica_log.go) and would have to send the whole file. So of
// a file it sends from, the end of the log stays out of the file until the replica
// has it open, or it is known that none does: a reader begun before that end holds
// it out, and the end is one more count of the replica's own in its table.

const (
	// largeLog is a log it is done for.
	largeLog = 64 << 20
	// largeLogReplica is how long the replica is waited for at the most, and
	// largeLogLook how often it is looked whether it has the file.
	largeLogReplica = 2 * time.Minute
	largeLogLook    = 250 * time.Millisecond
	// largeLogTries is for how long each step of it is tried while others hold the
	// file: a gigabyte's log is read in a minute on a slow disk.
	largeLogTries = 2 * time.Minute
)

// largeLogs are the logs being put in their files, by the file's path.
var largeLogs = struct {
	mu    sync.Mutex
	going map[string]*largeLogGoing
}{going: map[string]*largeLogGoing{}}

type largeLogGoing struct {
	stop context.CancelFunc
	done chan struct{}
}

// putLargeLog begins to put the log of the file at path in the file, where it is
// a large one, and returns at once.
func putLargeLog(path string) {
	log, err := os.Stat(path + "-wal")
	if err != nil || log.Size() < largeLog {
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	going := &largeLogGoing{stop: stop, done: make(chan struct{})}
	largeLogs.mu.Lock()
	defer largeLogs.mu.Unlock()
	if largeLogs.going[path] != nil {
		stop()
		return
	}
	largeLogs.going[path] = going
	go func() {
		defer func() {
			largeLogs.mu.Lock()
			delete(largeLogs.going, path)
			largeLogs.mu.Unlock()
			stop()
			close(going.done)
		}()
		// One that couldn't is as before: the next change does it.
		_ = largeLogInFile(ctx, path)
	}()
}

// leaveLargeLog has that end, as the file is about to close: a part of the log
// put there is put there.
func leaveLargeLog(ctx context.Context, path string) {
	largeLogs.mu.Lock()
	going := largeLogs.going[path]
	largeLogs.mu.Unlock()
	if going == nil {
		return
	}
	going.stop()
	select {
	case <-going.done:
	case <-ctx.Done():
	}
}

func largeLogInFile(ctx context.Context, path string) error {
	if err := largeLogTried(ctx, func() (bool, error) { return true, largeLogPut(ctx, path) }); err != nil {
		return err
	}
	// What the replica doesn't keep goes from the disk too, once nobody reads it.
	return largeLogTried(ctx, func() (bool, error) { return EmptyLog(ctx, path) })
}

// largeLogTried does it until it is done, looking again a moment later where it
// isn't, or another connection holds the file: one that opens a file with such a
// log reads all of it first, and one that closes last puts all of it in the file,
// and nobody else gets in until then. Any other failure is one.
func largeLogTried(ctx context.Context, do func() (done bool, err error)) error {
	for began := time.Now(); ; {
		done, err := do()
		if held := heldElsewhere(err); done && !held || err != nil && !held || time.Since(began) >= largeLogTries {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(largeLogLook):
		}
	}
}

// heldElsewhere is whether a statement failed for a lock another connection has.
func heldElsewhere(err error) bool {
	var refused *sqlite.Error
	return errors.As(err, &refused) && refused.Code()&0xff == 5 // SQLITE_BUSY
}

// largeLogPut puts the log in the file, and has it stay whole until the replica
// is known to have the file, or not to.
func largeLogPut(ctx context.Context, path string) (err error) {
	db, err := OpenDatabase("file:" + path + "?mode=rw&_pragma=busy_timeout(0)")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	waits := replicaSendsFrom(path)
	if waits {
		reader, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return err
		}
		defer reader.Rollback()
		if err := reader.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master`).Scan(new(int)); err != nil {
			return err
		}
		// The end of the log that stays out of the file.
		if _, err := db.ExecContext(ctx, `INSERT INTO _litestream_seq (id, seq) VALUES (1, 1) ON CONFLICT (id) DO UPDATE SET seq = seq + 1`); err != nil {
			return err
		}
	}
	if _, err := checkpointed(ctx, db, `PRAGMA wal_checkpoint(PASSIVE)`); err != nil {
		return err
	}
	for began := time.Now(); waits && replicaNow.Load() == replicaUnknown && time.Since(began) < largeLogReplica; {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(largeLogLook):
		}
	}
	return nil
}
