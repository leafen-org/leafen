package datafiles

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// askedStill is how long a service's file being closed waits for what asks it.
const askedStill = 5 * time.Second

// CloseDatabase closes a service's file and answers once nothing has it open,
// its last changes in it. The database's own Close returns while a question
// it had begun still runs, or still opens a connection for itself: that one
// made the file's log again beside a file whose folder its next owner — a
// start in the same program, a restore — already took for closed (2026-12-18:
// a test's folder couldn't be removed, a messenger.db-shm new in it). And two
// connections closing at once each leave the log to the other: one is held
// until the rest are through, so that it is the last and puts the log in the
// file. Nothing new is asked once it begins.
func CloseDatabase(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), askedStill)
	defer cancel()
	// None to hold — closed before, or its one connection busy for as long as
	// this waits —, it closes as it can.
	last, _ := db.Conn(ctx)
	held := 0
	if last != nil {
		held = 1
	}
	err := db.Close()
	for db.Stats().OpenConnections > held && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	if ctx.Err() != nil {
		err = errors.Join(err, errors.New("still being asked as it closed"))
	}
	if last != nil {
		err = errors.Join(err, last.Close())
	}
	return err
}
