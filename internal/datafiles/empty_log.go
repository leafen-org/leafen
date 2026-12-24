package datafiles

import (
	"context"
	"database/sql"
	"sync/atomic"
)

// EmptyLog empties the write-ahead log of the open file at path: what a
// change took out of the file for good stands in the log as it was until
// then, or until as many changes more have been written over it, which on a
// quiet server is days. Nobody waits for it: it copies the log into the file
// beside the writes, holds them only for the little that came meanwhile, and
// where someone still reads the log it leaves it and says false, to be asked
// again a little later.
//
// The log of a file the continuous replica sends from is the replica's
// (replica_log.go): cut under it, or before it opens the file as the server
// starts, it sends the whole file once more. While the replica runs the log is
// left, and so says true: the replica starts it over about once a minute, and
// what was let go of is written over there as the file changes. It is in what
// the replica sent as well, for as long as the replica keeps that.
func EmptyLog(ctx context.Context, path string) (bool, error) {
	if replicaSendsFrom(path) {
		switch replicaNow.Load() {
		case replicaRuns:
			return true, nil
		case replicaUnknown:
			return false, nil
		}
	}
	db, err := OpenDatabase("file:" + path + "?mode=rw&_pragma=busy_timeout(0)")
	if err != nil {
		return false, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	held, err := checkpointed(ctx, db, `PRAGMA wal_checkpoint(PASSIVE)`)
	if err == nil && !held {
		held, err = checkpointed(ctx, db, `PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	return err == nil && !held, err
}

// checkpointed runs a checkpoint, and says whether another connection held it back.
func checkpointed(ctx context.Context, db *sql.DB, statement string) (held bool, err error) {
	return held, db.QueryRowContext(ctx, statement).Scan(&held, new(int), new(int))
}

// What is known of the server's replica: nothing yet, as it starts or while
// the replica's place doesn't answer; that it sends from the files; or that
// none is sent from here.
const (
	replicaUnknown = iota
	replicaRuns
	replicaNone
)

var replicaNow atomic.Int32

// ReplicaRuns tells the files whether the server's replica sends from them
// now: as it opens them, and once it is known that none does.
func ReplicaRuns(runs bool) {
	if runs {
		replicaNow.Store(replicaRuns)
	} else {
		replicaNow.Store(replicaNone)
	}
}
