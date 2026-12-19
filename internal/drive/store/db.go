package store

import (
	"context"
	"database/sql"
	"fmt"
	"runtime"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// DB is the drive's database as its packages use it. What changes it goes
// through the one connection that writes — one writer at a time is SQLite's
// own rule, and one connection keeps the drive's writes from queueing behind
// each other's locks — and what only reads goes through connections of its
// own, so a long list or an export never keeps the others waiting. A read
// outside a transaction sees everything written before it; what a
// transaction has not finished only the transaction sees.
type DB struct {
	writes, reads *sql.DB
}

// readers is how many reads run at once: a processor each, within reason.
func readers() int {
	return min(max(runtime.GOMAXPROCS(0), 4), 16)
}

// openReads opens the connections that read: they can't change the file, yet
// may keep tables of their own for a moment, as a search does.
func openReads(path string) (*sql.DB, error) {
	reads, err := datafiles.OpenDatabase("file:" + path +
		"?mode=ro&_pragma=busy_timeout(" + fmt.Sprint(busyTimeout.Milliseconds()) + ")")
	if err != nil {
		return nil, err
	}
	reads.SetMaxOpenConns(readers())
	reads.SetMaxIdleConns(readers())
	reads.SetConnMaxIdleTime(5 * time.Minute)
	return reads, nil
}

// QueryContext reads rows.
func (db *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return db.reads.QueryContext(ctx, query, args...)
}

// QueryRowContext reads one row.
func (db *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return db.reads.QueryRowContext(ctx, query, args...)
}

// ExecContext makes a change of one statement.
func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return db.writes.ExecContext(ctx, query, args...)
}

// ChangeRowContext makes a change of one statement that answers a row (RETURNING).
func (db *DB) ChangeRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return db.writes.QueryRowContext(ctx, query, args...)
}

// BeginTx starts a change of several statements; what it reads, it reads as it goes.
func (db *DB) BeginTx(ctx context.Context, options *sql.TxOptions) (*sql.Tx, error) {
	return db.writes.BeginTx(ctx, options)
}

// Writes is the connection that writes, for what the server's shared parts
// keep in the drive's file, which write for themselves; Reads, for what they
// only read there.
func (db *DB) Writes() *sql.DB { return db.writes }

// Reads is the connections that read.
func (db *DB) Reads() *sql.DB { return db.reads }
