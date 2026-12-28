package datafiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// What people keep on a server is spread over its services' files, and where it
// is told of as a whole — that a broken disk loses all of it while nothing
// backs it up — each service's is asked of its file here, by what the service
// said of it as it registered the file (File.Holds). So a service that joins
// the set is told of with the others, whether it is on or off: a file at rest
// is read like any other. A file that can't be read, or whose service says
// nothing of it, is named as that; it is never taken for an empty one.

// HeldMost is how many of a kind are counted: past it there are more than so
// many, and a large server's start doesn't wait for the rest to be read.
const HeldMost = 10_000

// Counted is a kind of what people keep in a file: the word for one, for more,
// and a query of a row for each.
type Counted struct{ One, Many, Rows string }

// Held is how many of a kind there are, More when there are more than so many.
type Held struct {
	One, Many string
	Count     int
	More      bool
}

// Unread is a service what is in whose file couldn't be told, and why.
type Unread struct {
	Service string
	Err     error
}

// errUnsaid is a file whose service doesn't say what people keep in it.
var errUnsaid = errors.New("its service doesn't say what it holds")

// Holding is what people keep in the services' files in a data folder, the same
// kind of several files as one, and the services that couldn't be told of. A
// service that has made no file yet holds nothing.
func Holding(ctx context.Context, dataDir string) (held []Held, unread []Unread) {
	for _, file := range Services() {
		its, err := heldIn(ctx, dataDir, file, HeldMost)
		if err != nil {
			unread = append(unread, Unread{Service: file.Service, Err: err})
			continue
		}
		for _, kind := range its {
			held = Together(held, kind)
		}
	}
	return held, unread
}

// ServiceHolds is what one service's file holds, every one of it counted, or
// why it couldn't be told.
type ServiceHolds struct {
	Service string
	Held    []Held
	Err     error
}

// Whole is what each service's file in a data folder holds, counted to the
// last: what a server that took another's data in holds against what that one
// counted. A service with nothing in its file is among them with none.
func Whole(ctx context.Context, dataDir string) []ServiceHolds {
	var all []ServiceHolds
	for _, file := range Services() {
		held, err := heldIn(ctx, dataDir, file, 0)
		all = append(all, ServiceHolds{Service: file.Service, Held: held, Err: err})
	}
	return all
}

// heldIn is what a service's file holds: of each kind at most so many counted,
// or every one, and what only a whole count tells of, with 0.
func heldIn(ctx context.Context, dataDir string, file File, most int) (its []Held, err error) {
	err = OpenAt(dataDir, file, func(db *sql.DB) error {
		if file.Holds == nil {
			return unsaid(ctx, db, file)
		}
		limit := ""
		if most > 0 {
			limit = fmt.Sprintf(` LIMIT %d`, most+1)
		}
		for _, kind := range file.Holds {
			count := 0
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (`+kind.Rows+limit+`)`).Scan(&count); err != nil {
				return err
			}
			one := Held{One: kind.One, Many: kind.Many, Count: count}
			if most > 0 && count > most {
				one.Count, one.More = most, true
			}
			its = append(its, one)
		}
		if most > 0 || file.Whole == nil {
			return nil
		}
		more, err := file.Whole(ctx, db)
		its = append(its, more...)
		return err
	})
	return its, err
}

// unsaid is an error for a file someone's is in though its service doesn't say
// what, nil for one the file itself says nobody's is in yet (File.Made).
func unsaid(ctx context.Context, db *sql.DB, file File) error {
	if file.Made != nil {
		if _, used, err := file.Made(ctx, db); err != nil || !used {
			return err
		}
	}
	return errUnsaid
}

// Together adds a count to those of its kind among others; none of a kind isn't
// among them.
func Together(all []Held, one Held) []Held {
	if one.Count == 0 {
		return all
	}
	for at := range all {
		if all[at].One == one.One {
			all[at].Count, all[at].More = all[at].Count+one.Count, all[at].More || one.More
			return all
		}
	}
	return append(all, one)
}
