package searchengine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Tokenizer is the FTS5 tokenizer an index is made with, the documents'
// and every service's: a word is a run of letters, digits, combining marks
// and private-use characters (the marks a morpheme's word and a word kept
// whole start with), lower-cased and without its diacritics.
const Tokenizer = `unicode61 remove_diacritics 2 categories 'L* N* Co M*'`

// FTS5 is the engine on SQLite's FTS5, an index in one table of the
// service's own SQLite file. Each entry is one row: its ID, scope and time
// kept beside it, its ID, scope and labels as words of their own (KeyToken)
// a search narrows by, its name and body folded (Fold), and the grams of
// each (Grams).
type FTS5 struct {
	db    *sql.DB
	table string
}

var _ Index = (*FTS5)(nil)

// fts5Name is a table's name an index takes.
var fts5Name = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// The kinds of an entry's words of its own (KeyToken).
const (
	fts5IDKind    = "i"
	fts5ScopeKind = "s"
	fts5LabelKind = "l"
)

// fts5Text are the columns a search's words are asked of; a phrase is asked
// of the words as written alone, not the grams.
const (
	fts5Text    = "{name body name_grams body_grams}"
	fts5Written = "{name body}"
)

// A relevant search weighs a word in an entry's name ten times one in its
// body, so the entries holding the words in their names come first.
const (
	fts5NameWeight = 10.0
	fts5BodyWeight = 1.0
)

// fts5FindMost is how many entries a search lists when it asks no Limit.
const fts5FindMost = 100

// FTS5Table is the statement that makes an index named table, which a
// service runs in its file's own upgrade step: a name of lower-case letters,
// digits and underscores.
func FTS5Table(table string) (string, error) {
	if !fts5Name.MatchString(table) {
		return "", fmt.Errorf("searchengine: %q names no index table", table)
	}
	return fmt.Sprintf(`CREATE VIRTUAL TABLE "%s" USING fts5(
	id UNINDEXED,
	scope UNINDEXED,
	at UNINDEXED,
	keys,
	name,
	body,
	name_grams,
	body_grams,
	tokenize = "%s"
)`, table, Tokenizer), nil
}

// NewFTS5 is the index in the table FTS5Table made in a service's file.
func NewFTS5(db *sql.DB, table string) (*FTS5, error) {
	if !fts5Name.MatchString(table) {
		return nil, fmt.Errorf("searchengine: %q names no index table", table)
	}
	return &FTS5{db: db, table: table}, nil
}

// Put writes entries in one transaction, each in place of the one with its
// ID, at the row its time gives it (place). Their words are read before it
// begins (written): a service's file has one connection that writes, and
// everyone's changes there would wait while a long text, or the dictionary of
// Korean at its first use, was read.
func (index *FTS5) Put(ctx context.Context, entries ...Entry) error {
	if len(entries) == 0 {
		return nil
	}
	rows, err := written(ctx, entries)
	if err != nil {
		return err
	}
	tx, err := index.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// FTS5 writes what it gathered to the file whenever a row comes before
	// the one written last, so the entries before go first and the new ones
	// in their rows' order.
	for _, entry := range rows {
		if err := index.remove(ctx, tx, entry.ID); err != nil {
			return err
		}
	}
	insert := `INSERT INTO "` + index.table + `" (rowid, id, scope, at, keys, name, body, name_grams, body_grams) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	for _, entry := range rows {
		row, err := index.place(ctx, tx, entry.at)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, insert, row, entry.ID, entry.Scope, entry.at, entry.keys,
			entry.name.folded, entry.body.folded, entry.name.grams, entry.body.grams); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// writtenEntry is an entry as the index writes it.
type writtenEntry struct {
	Entry
	at         int64
	keys       string
	name, body readWords
}

// readWords is a text as the index holds it.
type readWords struct {
	text, folded, grams string
}

// read is a text's words, those read last when the text is the same one: a
// service may give an item under two IDs, its text and all.
func (last readWords) read(text string) readWords {
	if last.text == text {
		return last
	}
	folded := Fold(text)
	return readWords{text: text, folded: folded, grams: Grams(folded)}
}

// written are entries as the index writes them, in their rows' order, one
// given twice as it was given last. It ends with ctx.
func written(ctx context.Context, entries []Entry) ([]writtenEntry, error) {
	last := make(map[string]int, len(entries))
	for at, entry := range entries {
		last[entry.ID] = at
	}
	rows := make([]writtenEntry, 0, len(last))
	var name, body readWords
	for at, entry := range entries {
		if last[entry.ID] != at {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		keys := []string{KeyToken(fts5IDKind, entry.ID), KeyToken(fts5ScopeKind, entry.Scope)}
		for _, label := range entry.Labels {
			keys = append(keys, KeyToken(fts5LabelKind, label))
		}
		name, body = name.read(entry.Name), body.read(entry.Body)
		rows = append(rows, writtenEntry{Entry: entry, at: entryTime(entry), keys: strings.Join(keys, " "), name: name, body: body})
	}
	sort.SliceStable(rows, func(left, right int) bool { return rows[left].at < rows[right].at })
	return rows, nil
}

// entryTime is an entry's time as the index keeps it, in milliseconds, 0 for
// none.
func entryTime(entry Entry) int64 {
	if entry.At.IsZero() {
		return 0
	}
	return entry.At.UnixMilli()
}

// An entry's row is its own time (Entry.At): the millisecond, then its place
// among the entries of that millisecond. FTS5 gives a match's rows in their
// order, from the last back, reading only as far as they are asked for, so
// the newest matches, and those of a stretch of time, come without the
// others being read; ordered by a column beside the words, every match
// would be read first: past a second on a word three hundred thousand
// entries hold, now two thousandths of one. The word lists grow for it, each
// row further from the one before, an index by about a quarter in all.
const (
	// fts5RowBits is how many bits of a row are an entry's place among those
	// of its millisecond.
	fts5RowBits = 16
	// fts5TimeMost is the furthest millisecond from 1970 a row holds, some
	// two thousand years; an entry further is placed there.
	fts5TimeMost = 1 << (62 - fts5RowBits)
)

// fts5Row is the first row of a millisecond's entries.
func fts5Row(at int64) int64 {
	return min(max(at, -fts5TimeMost), fts5TimeMost) << fts5RowBits
}

// place is the row an entry of a time is written at: after every entry of
// its millisecond, so of two of one time the one written last is the newer.
// Past as many as a millisecond's rows hold, it is among the next one's.
func (index *FTS5) place(ctx context.Context, tx *sql.Tx, at int64) (int64, error) {
	for first := fts5Row(at); ; first += 1 << fts5RowBits {
		next := first + 1<<fts5RowBits
		var last int64
		err := tx.QueryRowContext(ctx, `SELECT rowid FROM "`+index.table+`" WHERE rowid >= ? AND rowid < ? ORDER BY rowid DESC LIMIT 1`,
			first, next).Scan(&last)
		if errors.Is(err, sql.ErrNoRows) {
			return first, nil
		}
		if err != nil {
			return 0, err
		}
		if last+1 < next {
			return last + 1, nil
		}
	}
}

// Remove lets go of the entries with these IDs in one transaction.
func (index *FTS5) Remove(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := index.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if err := index.remove(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (index *FTS5) remove(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM "`+index.table+`" WHERE rowid IN (SELECT rowid FROM "`+index.table+
		`" WHERE "`+index.table+`" MATCH ?)`, ColumnTerm("keys", KeyToken(fts5IDKind, id)))
	return err
}

// Find lists the entries a query finds, in its order; a query asking no
// word, phrase, scope or label finds none.
func (index *FTS5) Find(ctx context.Context, query Query) ([]Hit, error) {
	if FTS5Match(query) == "" {
		return nil, nil
	}
	// The words' starts are read and asked on one connection, whose
	// temporary schema holds the index's vocabulary (ReadHeld).
	conn, err := index.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	words := PhraseWords(query.Phrases, query.PhraseRule)
	for _, typed := range query.Words {
		words = append(words, Words(Fold(typed))...)
	}
	held, err := ReadHeld(ctx, conn, index.table, words)
	if err != nil {
		return nil, err
	}
	where := ` FROM "` + index.table + `" WHERE "` + index.table + `" MATCH ?`
	arguments := []any{held.FTS5Match(query)}
	if !query.Since.IsZero() {
		where += ` AND rowid >= ?`
		arguments = append(arguments, fts5Row(query.Since.UnixMilli()))
	}
	if !query.Until.IsZero() {
		where += ` AND rowid < ?`
		arguments = append(arguments, fts5Row(query.Until.UnixMilli()))
	}
	limit := query.Limit
	if limit <= 0 {
		limit = fts5FindMost
	}
	offset := max(query.Offset, 0)
	whole := index.wholePhrases(conn, query)
	if query.Order == Relevant {
		return index.findRelevant(ctx, conn, query, whole, where, arguments, limit, offset)
	}
	if whole != nil {
		return index.findWhole(ctx, conn, whole, where, arguments, limit, offset)
	}
	rows, err := conn.QueryContext(ctx, `SELECT id, scope, at`+where+` ORDER BY rowid DESC LIMIT ? OFFSET ?`,
		append(arguments, limit, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := []Hit{}
	for rows.Next() {
		var hit Hit
		var at int64
		if err := rows.Scan(&hit.ID, &hit.Scope, &at); err != nil {
			return nil, err
		}
		hits = append(hits, foundAt(hit, at))
	}
	return hits, rows.Err()
}

// findRelevant lists a relevant search's entries: its newest matches, a
// window at a time (RelevantWindow), each window ranked (Ranking) — the
// first window's best match first, the next window's after the first's
// last. whole, where there is one, leaves out what cuts a phrase's words.
func (index *FTS5) findRelevant(ctx context.Context, conn *sql.Conn, query Query, whole *wholePhrases, where string, arguments []any, limit, offset int) ([]Hit, error) {
	hits := []Hit{}
	// How many come before the ones asked for: counted a window at a time,
	// or, where some of a window's are left out, from the first on.
	window := offset / RelevantWindow
	skip := offset - window*RelevantWindow
	if whole != nil {
		window, skip = 0, offset
	}
	for each := newWindows(conn, where, arguments, window*RelevantWindow, whole); len(hits) < limit; {
		read, last, err := each.next(ctx)
		if err != nil {
			return hits, err
		}
		ranking := NewRanking(query)
		found := []Hit{}
		for _, one := range read {
			if stands, err := whole.stand(ctx, one); err != nil {
				return nil, err
			} else if !stands {
				continue
			}
			ranking.Add(Field{Text: one.name, Weight: fts5NameWeight}, Field{Text: one.body, Weight: fts5BodyWeight})
			found = append(found, foundAt(one.hit, one.at))
		}
		order := ranking.Order()
		passed := min(skip, len(order))
		skip -= passed
		for _, place := range order[passed:] {
			if len(hits) == limit {
				break
			}
			hits = append(hits, found[place])
		}
		if last {
			break
		}
	}
	return hits, nil
}

// foundAt is a hit with the time kept beside it, 0 for none.
func foundAt(hit Hit, at int64) Hit {
	if at != 0 {
		hit.At = time.UnixMilli(at)
	}
	return hit
}

// FTS5Match is the match a query asks of an FTS5 index FTS5Table made: each
// word by its Term or, a word of Korean, by its morphemes all, each phrase
// in order by the query's rule (PhraseTerm), an entry of one of the scopes
// and with every label; "" when it asks none of them.
func FTS5Match(query Query) string {
	return Held(nil).FTS5Match(query)
}

// FTS5Match is FTS5Match, the words' starts asked as the words the index
// holds of them.
func (held Held) FTS5Match(query Query) string {
	terms := []string{}
	for _, typed := range query.Words {
		for _, word := range Words(Fold(typed)) {
			term := held.Term(word)
			if morphemes := KeywordMorphemes(word); len(morphemes) > 0 {
				term = "(" + term + " OR " + MorphemesTerm(morphemes, "AND") + ")"
			}
			terms = append(terms, fts5Text+" : "+term)
		}
	}
	for _, phrase := range query.Phrases {
		switch term, grams := held.PhraseTerm(phrase, query.PhraseRule); {
		case term == "":
		case grams:
			terms = append(terms, fts5Text+" : "+term)
		default:
			terms = append(terms, fts5Written+" : "+term)
		}
	}
	if len(query.Scopes) > 0 {
		scopes := make([]string, 0, len(query.Scopes))
		for _, scope := range query.Scopes {
			scopes = append(scopes, ColumnTerm("keys", KeyToken(fts5ScopeKind, scope)))
		}
		terms = append(terms, "("+strings.Join(scopes, " OR ")+")")
	}
	for _, label := range query.Labels {
		terms = append(terms, ColumnTerm("keys", KeyToken(fts5LabelKind, label)))
	}
	return strings.Join(terms, " AND ")
}
