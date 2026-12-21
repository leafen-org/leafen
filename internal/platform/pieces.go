package platform

import (
	"context"
	"database/sql"
	"time"
)

// A long delete holds platform.db for as long as it runs, and a write of
// another's waits for the file only five seconds (busy_timeout) before it is
// refused: a call's record, a notice, a setting, a guest's session. So what
// may hold many rows — an app's notices or webhook calls let go of, those of
// a person who left, the old ones cleared — goes a piece at a time, each
// piece resting as long as it took, so the file is free half the time for
// the others. Held whole, an app's 300,000 notices let go of held the file
// 5.5 s at a NAS's speed, and a million 4.6 s on a fast computer.

// deletePiece is how many rows one piece deletes.
const deletePiece = 1000

// deleteInPieces deletes the rows of table where holds, a piece at a time;
// table is a table of platform.db with row ids, where and args the
// statement's own.
func deleteInPieces(ctx context.Context, db *sql.DB, table, where string, args ...any) error {
	statement := `DELETE FROM ` + table + ` WHERE rowid IN (SELECT rowid FROM ` + table + ` WHERE ` + where + ` LIMIT ?)`
	for {
		began := time.Now()
		result, err := db.ExecContext(ctx, statement, append(append([]any{}, args...), deletePiece)...)
		if err != nil {
			return err
		}
		deleted, err := result.RowsAffected()
		if err != nil || deleted < deletePiece {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Since(began)):
		}
	}
}

// deleteOnePiece deletes at most a piece of the rows of table where holds,
// for a clearing that goes on at its next turn.
func deleteOnePiece(ctx context.Context, db *sql.DB, table, where string, args ...any) error {
	_, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE rowid IN (SELECT rowid FROM `+table+` WHERE `+where+` LIMIT ?)`,
		append(append([]any{}, args...), deletePiece)...)
	return err
}
