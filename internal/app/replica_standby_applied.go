package app

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	sqlite3 "modernc.org/sqlite/lib"
)

// What a standby has of the replica's files, a row a file in a small database
// of its own beside them: the path, and the SHA-256 of the content the file
// there is whole with. Held in memory and written out whole after every
// change, half a million files took a standby three hundred megabytes, and
// some ninety written for each file someone put in.
//
// A file is on its way in or out where its row names no content. That is
// kept before the folder is touched, and the content once the disk has the
// file; so a standby cut off anywhere finds every file it may have left in
// part, or for nothing, and brings it again or takes it away.

const (
	standbyAppliedName = "applied.db"
	// standbyAppliedListName is the list versions before kept instead.
	standbyAppliedListName = "applied.json"
	// standbyAppliedRead is how many rows are read at once where all of them
	// are gone through.
	standbyAppliedRead = 1000
)

var errStandbyAppliedDamaged = errors.New("it is damaged")

type standbyApplied struct{ db *sql.DB }

// standbyAppliedFile is a path with the content its file is whole with, ""
// for one on its way.
type standbyAppliedFile struct{ path, content string }

// openStandbyApplied opens the list in the folder a standby follows into,
// taking in the one a version before kept. One that is damaged goes: the
// replica has all the files.
func openStandbyApplied(folder string) (*standbyApplied, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(folder, standbyAppliedName)
	applied, err := openStandbyAppliedAt(path)
	if errors.Is(err, errStandbyAppliedDamaged) || isSQLiteBaseCode(err, sqlite3.SQLITE_CORRUPT, sqlite3.SQLITE_NOTADB) {
		removeFollowedCopy(path)
		applied, err = openStandbyAppliedAt(path)
	}
	if err == nil {
		if err = applied.takeList(filepath.Join(folder, standbyAppliedListName)); err != nil {
			err = errors.Join(err, applied.close())
		}
	}
	if err != nil {
		return nil, fmt.Errorf("the list of the files followed: %w", err)
	}
	return applied, nil
}

func openStandbyAppliedAt(path string) (*standbyApplied, error) {
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()+
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=journal_size_limit(4194304)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	found := ""
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS files (path TEXT PRIMARY KEY NOT NULL, content TEXT NOT NULL) WITHOUT ROWID`); err == nil {
		err = db.QueryRow(`PRAGMA quick_check(1)`).Scan(&found)
	}
	if err == nil && found != "ok" {
		err = errStandbyAppliedDamaged
	}
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &standbyApplied{db: db}, nil
}

func (applied *standbyApplied) close() error {
	if applied == nil {
		return nil
	}
	return applied.db.Close()
}

// change makes changes together, on the disk once it answers.
func (applied *standbyApplied) change(changes func(*sql.Tx) error) error {
	tx, err := applied.db.Begin()
	if err != nil {
		return err
	}
	if err := changes(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

const standbyAppliedKeep = `INSERT INTO files (path, content) VALUES (?, ?) ON CONFLICT (path) DO UPDATE SET content = excluded.content`

// takeList takes in the list a version before kept, all of it before it goes.
// One that can't be read says nothing, as it did for that version: the files
// come again.
func (applied *standbyApplied) takeList(path string) error {
	list, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer list.Close()
	if err := applied.change(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM files`); err != nil {
			return err
		}
		keep, err := tx.Prepare(standbyAppliedKeep)
		if err != nil {
			return err
		}
		defer keep.Close()
		var kept error
		unread := errors.New("not a list of the files followed")
		reader := newReplicaListReader(bufio.NewReader(list), unread)
		if err := reader.object(func(path string) error {
			content := ""
			if err := reader.value(&content); err != nil {
				return err
			}
			_, kept = keep.Exec(path, content)
			return kept
		}); err != nil && kept == nil {
			_, kept = tx.Exec(`DELETE FROM files`)
		}
		return kept
	}); err != nil {
		return err
	}
	if err := errors.Join(list.Close(), os.Remove(path), syncPath(filepath.Dir(path))); err != nil {
		return err
	}
	// The log it went through takes as much room as the list.
	_, err = applied.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

// empty is whether it names no file.
func (applied *standbyApplied) empty() (bool, error) {
	any := false
	err := applied.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM files)`).Scan(&any)
	return !any, err
}

// content is what the file at a path is whole with, "" for one on its way,
// and whether there is one.
func (applied *standbyApplied) content(path string) (content string, there bool, err error) {
	err = applied.db.QueryRow(`SELECT content FROM files WHERE path = ?`, path).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return content, err == nil, err
}

// keep keeps files as they are now: whole with a content, or on their way.
func (applied *standbyApplied) keep(files []standbyAppliedFile) error {
	if len(files) == 0 {
		return nil
	}
	return applied.change(func(tx *sql.Tx) error {
		keep, err := tx.Prepare(standbyAppliedKeep)
		if err != nil {
			return err
		}
		defer keep.Close()
		for _, file := range files {
			if _, err := keep.Exec(file.path, file.content); err != nil {
				return err
			}
		}
		return nil
	})
}

// forget lets go of paths whose files are gone.
func (applied *standbyApplied) forget(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return applied.change(func(tx *sql.Tx) error {
		for _, path := range paths {
			if _, err := tx.Exec(`DELETE FROM files WHERE path = ?`, path); err != nil {
				return err
			}
		}
		return nil
	})
}

// forgetUnder lets go of every path under a folder, all of them for "".
func (applied *standbyApplied) forgetUnder(folder string) error {
	_, err := applied.db.Exec(`DELETE FROM files WHERE substr(path, 1, length(?)) = ?`, folder, folder)
	return err
}

// standbyAppliedRows are the files there, in the order of their paths, read a
// few at a time: those passed may be changed meanwhile.
type standbyAppliedRows struct {
	applied *standbyApplied
	files   []standbyAppliedFile
	last    string
	over    bool
}

func (applied *standbyApplied) rows() *standbyAppliedRows {
	return &standbyAppliedRows{applied: applied}
}

// first is the next file, false once all are passed.
func (rows *standbyAppliedRows) first() (standbyAppliedFile, bool, error) {
	if len(rows.files) == 0 && !rows.over {
		if err := rows.read(); err != nil {
			return standbyAppliedFile{}, false, err
		}
	}
	if len(rows.files) == 0 {
		return standbyAppliedFile{}, false, nil
	}
	return rows.files[0], true, nil
}

// pass goes past the next file.
func (rows *standbyAppliedRows) pass() { rows.files = rows.files[1:] }

func (rows *standbyAppliedRows) read() error {
	next, err := rows.applied.db.Query(`SELECT path, content FROM files WHERE path > ? ORDER BY path LIMIT ?`, rows.last, standbyAppliedRead)
	if err != nil {
		return err
	}
	defer next.Close()
	rows.files = make([]standbyAppliedFile, 0, standbyAppliedRead)
	for next.Next() {
		file := standbyAppliedFile{}
		if err := next.Scan(&file.path, &file.content); err != nil {
			return err
		}
		rows.files = append(rows.files, file)
	}
	if rows.over = len(rows.files) < standbyAppliedRead; len(rows.files) > 0 {
		rows.last = rows.files[len(rows.files)-1].path
	}
	return next.Err()
}
