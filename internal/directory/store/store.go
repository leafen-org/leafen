// Package store is the directory's data: its own SQLite file, directory.db,
// in the server's data folder beside the documents' data.db, registered with
// the server's set of data files (internal/datafiles) so every backup,
// restore, replica and upgrade carries it. Only internal/directory opens it;
// the services reach what it holds through that package and never join their
// own tables to it. It holds no account: a person is named by the account's
// ID alone, as every service names one.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/datafiles"
	_ "modernc.org/sqlite"
)

// FileName is the directory's database file in the server's data folder.
const FileName = "directory.db"

// busyTimeout is how long a write waits for another before it gives up.
const busyTimeout = 10 * time.Second

// Store is the directory's open database.
type Store struct {
	db *sql.DB
}

// Open opens the directory's database at path, making it on first use, and
// brings its tables to this build's version (Newest).
func Open(ctx context.Context, path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("directory: no path for its data")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("directory: data folder: %w", err)
	}
	// A change is on the disk before it counts as made (synchronous FULL): a
	// service that handed its organization over drops its own right after
	// (directory.Take), and a power cut between the two must not lose both.
	// The organization changes seldom, so the wait is nothing.
	db, err := datafiles.OpenDatabase("file:" + path +
		"?_pragma=busy_timeout(" + fmt.Sprint(busyTimeout.Milliseconds()) + ")" +
		"&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("directory: open %s: %w", FileName, err)
	}
	// One writer at a time is SQLite's own rule, and reads are answered from
	// memory (internal/directory), so one connection is all it needs. A change
	// takes the write lock as it begins: the replica that follows the file
	// holds it at times, and one that read first would be refused at once.
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

// Close closes the database.
func (store *Store) Close() error {
	return datafiles.CloseDatabase(store.db)
}

// ReadVersion reads the version a directory database's tables are at, 0 for
// one with none, over any connection to it.
func ReadVersion(ctx context.Context, db *sql.DB) (int, error) {
	var exists int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'directory_migrations'`).Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, nil
	}
	var version sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT MAX(version) FROM directory_migrations`).Scan(&version)
	return int(version.Int64), err
}

// Newest is the newest version this build brings the directory's tables to.
func Newest() int {
	return migrations[len(migrations)-1].version
}
