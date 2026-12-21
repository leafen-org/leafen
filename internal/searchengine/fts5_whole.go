package searchengine

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"unicode/utf8"
)

// What an FTS5 index reads of the entries it found beside their hits: the
// starts of their names and bodies, which ranking weighs and a phrase of
// Hangul is read in (phrase_ends.go).

// foundRow is an entry's row as a search reads it: its hit, its time as kept,
// the starts of its name and its body.
type foundRow struct {
	hit        Hit
	at, row    int64
	name, body string
}

// foundWindow reads a window of the newest entries a match finds, as the
// statement's end asks them (where, with its arguments): those older than
// the last a window before read (after, its rowid), or, for a first window,
// from the skip'th on — so a search going on through its matches passes
// over none of them again.
func foundWindow(ctx context.Context, conn *sql.Conn, where string, arguments []any, after *int64, skip int) ([]foundRow, error) {
	if after != nil {
		where, arguments, skip = where+` AND rowid < ?`, append(slices.Clip(arguments), *after), 0
	}
	rows, err := conn.QueryContext(ctx, `SELECT id, scope, at, substr(name, 1, ?), substr(body, 1, ?), rowid`+where+` ORDER BY rowid DESC LIMIT ? OFFSET ?`,
		append(append([]any{RankTextMost, RankTextMost}, arguments...), RelevantWindow, skip)...)
	if err != nil {
		return nil, err
	}
	read := []foundRow{}
	for rows.Next() {
		var one foundRow
		if err := rows.Scan(&one.hit.ID, &one.hit.Scope, &one.at, &one.name, &one.body, &one.row); err != nil {
			_ = rows.Close()
			return nil, err
		}
		read = append(read, one)
	}
	return read, errors.Join(rows.Err(), rows.Close())
}

// windows reads a match's windows one after another (foundWindow), each
// after the last's last entry, as far as a search goes: for one that leaves
// some out (whole), wholeRowsMost of its matches, past which next answers
// ErrCut.
type windows struct {
	conn      *sql.Conn
	where     string
	arguments []any
	after     *int64
	skip      int
	read      int
	most      int
}

func newWindows(conn *sql.Conn, where string, arguments []any, skip int, whole *wholePhrases) *windows {
	most := 0
	if whole != nil {
		most = wholeRowsMost
	}
	return &windows{conn: conn, where: where, arguments: arguments, skip: skip, most: most}
}

// next is the next window, none past the last, and whether it was the last.
func (each *windows) next(ctx context.Context) ([]foundRow, bool, error) {
	if each.most > 0 && each.read >= each.most {
		return nil, true, ErrCut
	}
	if err := ctx.Err(); err != nil {
		return nil, true, err
	}
	read, err := foundWindow(ctx, each.conn, each.where, each.arguments, each.after, each.skip)
	if err != nil {
		return nil, true, err
	}
	each.read += len(read)
	if len(read) > 0 {
		each.after = &read[len(read)-1].row
	}
	return read, len(read) < RelevantWindow, nil
}

// wholePhrases reads entries for a query's phrases standing in them with their
// words whole (phrase_ends.go).
type wholePhrases struct {
	index   *FTS5
	conn    *sql.Conn
	phrases [][]rune
	read    int
}

// wholePhrases is what a query's entries are read for, nil for a query whose
// phrases the index finds as they are.
func (index *FTS5) wholePhrases(conn *sql.Conn, query Query) *wholePhrases {
	phrases := runPhrases(query)
	if len(phrases) == 0 {
		return nil
	}
	return &wholePhrases{index: index, conn: conn, phrases: phrases}
}

// stand says whether every phrase stands whole in an entry: in the starts
// read of its name and body, or else in more of them (wholeTextMost), for the
// first few entries that need it (wholeRead) — what isn't read of them is
// taken to hold it, as the pairs found it.
func (whole *wholePhrases) stand(ctx context.Context, one foundRow) (bool, error) {
	if whole == nil {
		return true, nil
	}
	standIn := func(name, body string) bool {
		for _, phrase := range whole.phrases {
			if !standsWhole(name, phrase) && !standsWhole(body, phrase) {
				return false
			}
		}
		return true
	}
	if standIn(one.name, one.body) {
		return true, nil
	}
	if utf8.RuneCountInString(one.name) < RankTextMost && utf8.RuneCountInString(one.body) < RankTextMost {
		return false, nil
	}
	if whole.read++; whole.read > wholeRead {
		return true, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := whole.conn.QueryRowContext(ctx, `SELECT substr(name, 1, ?1), substr(body, 1, ?1) FROM "`+whole.index.table+`" WHERE rowid = ?2`,
		wholeTextMost, one.row).Scan(&one.name, &one.body); err != nil {
		return false, err
	}
	return standIn(one.name, one.body) || utf8.RuneCountInString(one.name) >= wholeTextMost || utf8.RuneCountInString(one.body) >= wholeTextMost, nil
}

// findWhole lists the newest entries a query finds in which its phrases stand
// whole, reading a window of them at a time.
func (index *FTS5) findWhole(ctx context.Context, conn *sql.Conn, whole *wholePhrases, where string, arguments []any, limit, offset int) ([]Hit, error) {
	hits := []Hit{}
	for each := newWindows(conn, where, arguments, 0, whole); len(hits) < limit; {
		read, last, err := each.next(ctx)
		if err != nil {
			return hits, err
		}
		for _, one := range read {
			if len(hits) == limit {
				break
			}
			stands, err := whole.stand(ctx, one)
			if err != nil {
				return nil, err
			}
			if !stands {
				continue
			}
			if offset > 0 {
				offset--
				continue
			}
			hits = append(hits, foundAt(one.hit, one.at))
		}
		if last {
			break
		}
	}
	return hits, nil
}
