// Package store is Leafen Drive's data: its own SQLite file, drive.db, in the
// server's data folder beside the documents' data.db, registered with the
// server's set of data files (internal/datafiles) so every backup, restore,
// replica and upgrade carries it. The drive and its office editors share it;
// nothing else opens it, and it holds no account: a person is named by the
// account's ID alone, as every service names one.
//
// Its tables take the shape of Google Drive's resources (files, permissions,
// shared drives, revisions, changes), so the drive's API answers in that
// shape without translating, and a file keeps an ID apart from where it sits,
// the place it came from, its versions, and a change log a sync client can
// follow from a page token.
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
	"leafen.org/leafen/internal/directory"
	_ "modernc.org/sqlite"
)

// FileName is the drive's database file in the server's data folder.
const FileName = "drive.db"

// busyTimeout is how long a write waits for another before it gives up.
const busyTimeout = 10 * time.Second

// Store is the drive's open database.
type Store struct {
	db *sql.DB // the connection that writes
	to *DB
	// keys are what its secrets are sealed and opened with, and unsealed says
	// that it still holds some from before they were sealed (sealed.go).
	keys     Keys
	unsealed bool
}

// Open opens the drive's database at path, making it on first use, and
// brings its tables to this build's version (Newest). The family's directory
// is open before it, and holds the organization the drive's records are
// under (organization.go). Without the server's key (OpenWith) it keeps no
// secret it has to give again, and opens none.
func Open(ctx context.Context, path string, shared *directory.Directory) (*Store, error) {
	return OpenWith(ctx, path, shared, Keys{})
}

// OpenWith is Open with what the drive's secrets are sealed with (sealed.go).
func OpenWith(ctx context.Context, path string, shared *directory.Directory, keys Keys) (*Store, error) {
	if path == "" {
		return nil, errors.New("drive: no path for its data")
	}
	if err := shared.Ready(); err != nil {
		return nil, fmt.Errorf("drive: the organization it is in: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("drive: data folder: %w", err)
	}
	// A change takes the write lock as it begins, and waits for it: the drive
	// writes by one connection alone, but the replica that follows the file
	// holds the lock at times too, and a change that read first would be
	// refused at once then ("database is locked").
	db, err := datafiles.OpenDatabase("file:" + path +
		"?_pragma=busy_timeout(" + fmt.Sprint(busyTimeout.Milliseconds()) + ")" +
		"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("drive: open %s: %w", FileName, err)
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db, keys: keys}
	if err := store.migrate(ctx, shared); err != nil {
		db.Close()
		return nil, err
	}
	if err := store.takeID(ctx, shared); err != nil {
		db.Close()
		return nil, fmt.Errorf("drive: the organization's ID: %w", err)
	}
	if err := store.sealLeft(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("drive: encrypting its secrets: %w", err)
	}
	reads, err := openReads(path)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("drive: open %s to read: %w", FileName, err)
	}
	store.to = &DB{writes: db, reads: reads}
	return store, nil
}

// Close closes the database.
func (store *Store) Close() error {
	return errors.Join(datafiles.CloseDatabase(store.to.reads), datafiles.CloseDatabase(store.db))
}

// DB is the database for the drive's own packages.
func (store *Store) DB() *DB {
	return store.to
}

// Version is the version the drive's tables are at.
func (store *Store) Version(ctx context.Context) (int, error) {
	return ReadVersion(ctx, store.db)
}

// ReadVersion reads the version a drive database's tables are at, 0 for one
// with none, over any connection to it.
func ReadVersion(ctx context.Context, db *sql.DB) (int, error) {
	var exists int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'drive_migrations'`).Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, nil
	}
	var version sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT MAX(version) FROM drive_migrations`).Scan(&version)
	return int(version.Int64), err
}

// Newest is the newest version this build brings the drive's tables to.
func Newest() int {
	return migrations[len(migrations)-1].version
}
