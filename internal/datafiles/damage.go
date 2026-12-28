package datafiles

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// A file of the data folder can be damaged while the server is off or runs on
// it — a disk that loses what it was given, two processes that didn't see each
// other's locks on one file (beside_linux.go) — and SQLite says so only where
// it reads the damaged part: the server starts on it, brings it up to its
// steps and copies it aside before that, and only what reads that part, a page
// or a save, fails. So a server that serves has each of its files checked once,
// a while after it starts (Damaged), and says of one found damaged what was
// found and the way back from a backup. Nothing waits for the check, and
// nothing stops for what it finds: the rest of the file and the rest of the
// server serve on.

// Damage is a file of the data folder SQLite's quick check found damaged.
type Damage struct {
	// Name is the file's name in the data folder, Service the service whose
	// file it is: Documents for data.db, "" for the server's log database.
	Name, Service string
	// Found is what the check found, its first lines.
	Found []string
}

// damageFoundLines is how many of what the check finds a damage keeps; the
// check stops once it has found that many.
const damageFoundLines = 5

// checkRestMost bounds the rest between two files.
const checkRestMost = time.Minute

// Damaged checks each file of the set the data folder holds, and the server's
// log database, with SQLite's quick check, the documents' first and the log's
// last, and gives those it found damaged. It checks one file at a time over
// one connection that only reads, so it takes one core at the most, and rests
// between two files as long as the last one took. A large file takes a while —
// a 7.5 GB data.db over four minutes on a NAS's slower cores, and more beside
// requests that keep the server busy, which are answered as quickly as
// without it — and a stop cuts it off at once. A file a service keeps closed
// (Rest) isn't opened for it; among, when given, checks the files of those
// services alone, as they are turned on. A file it couldn't check for
// another reason than its damage — one being changed under it as it began, a
// disk that doesn't answer — is in the error, beside the damages found in the
// others; one cut off by ctx ends it.
func Damaged(ctx context.Context, dataDir string, among ...string) ([]Damage, error) {
	type checked struct{ name, service string }
	files := []checked{}
	if len(among) == 0 {
		files = append(files, checked{DocumentsFile, Documents})
	}
	for _, file := range Services() {
		if !Resting(file) && (len(among) == 0 || slices.Contains(among, file.Service)) {
			files = append(files, checked{file.Name, file.Service})
		}
	}
	if len(among) == 0 {
		files = append(files, checked{logFile, ""})
	}
	damaged, failed := []Damage{}, []error{}
	for index, file := range files {
		path := filepath.Join(dataDir, file.name)
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			failed = append(failed, err)
			continue
		}
		began := time.Now()
		found, err := quickCheck(ctx, path)
		switch {
		case ctx.Err() != nil:
			return damaged, ctx.Err()
		case err != nil:
			failed = append(failed, fmt.Errorf("%s wasn't checked: %w", file.name, err))
		case len(found) > 0:
			damaged = append(damaged, Damage{Name: file.name, Service: file.service, Found: found})
		}
		if index == len(files)-1 {
			break
		}
		rest := time.NewTimer(min(time.Since(began), checkRestMost))
		select {
		case <-rest.C:
		case <-ctx.Done():
			rest.Stop()
			return damaged, ctx.Err()
		}
	}
	return damaged, errors.Join(failed...)
}

// quickCheck is what SQLite's quick check of the file at path finds, none for
// a whole file; an error where it couldn't run to its end for another reason.
// It opens the file as a live database, which the server and others may have
// open beside it (OpenDatabase), to read only.
func quickCheck(ctx context.Context, path string) ([]string, error) {
	db, err := OpenDatabase("file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath() + "?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	found := []string{}
	rows, err := db.QueryContext(ctx, `PRAGMA quick_check(`+strconv.Itoa(damageFoundLines)+`)`)
	if err == nil {
		for rows.Next() {
			line := ""
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				return nil, err
			}
			found = append(found, foundLines(line)...)
		}
		err = errors.Join(rows.Err(), rows.Close())
	}
	// What SQLite refuses to read on as damaged, as it opens the file or in the
	// check, is found as well: past what was found before it, it is all there is
	// to say.
	if err != nil && DamageError(err) {
		found, err = append(found, err.Error()), nil
	}
	if err != nil {
		return nil, err
	}
	if len(found) > damageFoundLines {
		found = found[:damageFoundLines]
	}
	return found, nil
}

// foundLines are a line of the check's answer as it names what it found: "ok"
// for nothing, and a database's heading kept out.
func foundLines(line string) []string {
	found := []string{}
	for _, part := range strings.Split(line, "\n") {
		part = strings.TrimSpace(part)
		if part != "" && part != "ok" && !strings.HasPrefix(part, "*** in database ") {
			found = append(found, part)
		}
	}
	return found
}

// DamageError says whether SQLite refused a file as damaged, or as not a
// database at all.
func DamageError(err error) bool {
	var refused *sqlite.Error
	if !errors.As(err, &refused) {
		return false
	}
	// The primary code, whatever extended one came with it.
	switch refused.Code() & 0xff {
	case 11, 26: // SQLITE_CORRUPT, SQLITE_NOTADB
		return true
	}
	return false
}
