package searchengine

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A word asked as the start of a word ("word"*) makes FTS5 gather the rows
// of every word of that start in full before it gives the first: a start is
// read as one list FTS5 builds whole, where a word asked whole is read a row
// at a time, only as far as a search goes. The start of a common word in a
// large index then reads every row holding it — the twenty newest messages
// holding a word that one message in four holds read all of them — and a
// search's time grows with the index. So a search first reads which longer
// words the index holds that start with each of its words (ReadHeld), and
// asks each word whole beside those (Held's terms): the same rows found, each
// read only as far as the search goes. A word starting more than HeldMost
// words the index holds — a letter or two of a word being typed — is asked
// by its start, as is a word read in no index.

// HeldMost is the most longer words a word is asked beside; a word starting
// more is asked by its start.
const HeldMost = 32

// Held are, for the words a search asks, the longer words an index holds
// that start with each; a word not in it is asked by its start.
type Held map[string][]string

// heldVocabulary is the vocabulary of an index the words are read from, in
// a connection's own temporary schema: FTS5's vocabulary of each place a
// word stands, which finds the first word from a word on without reading
// any word's rows.
func heldVocabulary(table string) string {
	return table + "_held"
}

// heldRead reads the longer words an index holds that start with a word,
// one past the most a word is asked beside: from the first word after the
// word to the last that starts with it (the word and the highest character
// after it), each next word the first after the one before.
const heldRead = `WITH RECURSIVE held(term, n) AS (
	SELECT (SELECT term FROM temp."%[1]s" WHERE term >= ?1 || char(1) AND term <= ?1 || char(1114111) LIMIT 1), 1
	UNION ALL
	SELECT (SELECT term FROM temp."%[1]s" WHERE term >= held.term || char(1) AND term <= ?1 || char(1114111) LIMIT 1), n + 1
	FROM held WHERE held.term IS NOT NULL AND n <= ?2
)
SELECT term FROM held WHERE term IS NOT NULL`

// ReadHeld reads, on a connection of a service's file, the longer words an
// FTS5 index in it holds that start with each word: the index named table
// (FTS5Table's, or a service's own made with Tokenizer), through its
// vocabulary in the connection's temporary schema, made there the first time
// the connection reads one. Only a word the index reads as one word — its
// letters, digits and marks folded (Fold) — is read: a word holding another
// character is asked as the words the index reads it as, by its start.
func ReadHeld(ctx context.Context, conn *sql.Conn, table string, words []string) (Held, error) {
	if !fts5Name.MatchString(table) {
		return nil, fmt.Errorf("searchengine: %q names no index table", table)
	}
	held := Held{}
	made := false
	for _, word := range words {
		if _, read := held[word]; read || !heldWord(word) {
			continue
		}
		if !made {
			if _, err := conn.ExecContext(ctx, fmt.Sprintf(`CREATE VIRTUAL TABLE IF NOT EXISTS temp."%s" USING fts5vocab(main, "%s", 'instance')`,
				heldVocabulary(table), table)); err != nil {
				return nil, err
			}
			made = true
		}
		rows, err := conn.QueryContext(ctx, fmt.Sprintf(heldRead, heldVocabulary(table)), word, HeldMost)
		if err != nil {
			return nil, err
		}
		longer := []string{}
		for rows.Next() {
			var term string
			if err := rows.Scan(&term); err != nil {
				_ = rows.Close()
				return nil, err
			}
			longer = append(longer, term)
		}
		err = rows.Err()
		if closed := rows.Close(); err == nil {
			err = closed
		}
		if err != nil {
			return nil, err
		}
		if len(longer) <= HeldMost {
			held[word] = longer
		}
	}
	return held, nil
}

// heldWord is whether a word is one word to an index: folded letters,
// digits and marks, as Words splits a text and Fold folds it, none the index
// reads apart or folds again.
func heldWord(word string) bool {
	if word == "" || NumberWord(word) || !utf8.ValidString(word) {
		return false
	}
	for _, r := range word {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) {
			return false
		}
	}
	return Fold(word) == word
}

// starts are a word's start as a search asks it: the word whole and each
// longer word the index holds, or its start.
func (held Held) starts(word string) []string {
	longer, ok := held[word]
	if !ok {
		return []string{`"` + word + `"*`}
	}
	terms := make([]string, 0, len(longer)+1)
	terms = append(terms, `"`+word+`"`)
	for _, term := range longer {
		terms = append(terms, `"`+term+`"`)
	}
	return terms
}

// anyTerm is terms joined by OR, one term itself.
func anyTerm(terms []string) string {
	if len(terms) == 1 {
		return terms[0]
	}
	return "(" + strings.Join(terms, " OR ") + ")"
}
