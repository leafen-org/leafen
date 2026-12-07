package app

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Words side by side — a phrase in quotes, a joined run (workspace_search_joined.go)
// — stand in one line of a page's search text: a block, its own line breaks
// being spaces there (searchBlockText), or a sub-page's title, a database's
// name, a table's row (workspace_search_child_lines.go). Notion's search holds
// them so: for "qzxbor vemlak" in quotes it lists the block holding those words
// side by side, and the one holding them across a line break inside it, but
// no page holding "qzxbor." at a paragraph's end and "vemlak" at the next
// one's start, with or without the mark, in its search window and through its
// agent's search tool alike; typed without quotes, such a page stands among
// those holding the words apart, below the block holding them side by side
// (seen 2026-12-07 on synthetic pages). The index reads a chunk's lines as one
// run of words, so it finds a phrase across a line's end too: a chunk it finds
// one in is read again, line by line.

// workspaceSearchFoundRow is a row of the index found holding words side by
// side, and the page it is of.
type workspaceSearchFoundRow struct {
	PageID string `db:"page_id"`
	Row    int64  `db:"row"`
}

// searchIndexWordRune is whether a character is a word's to the index: a
// letter, a digit, a mark or a private-use character, as its tokenizer
// reads them (schema_baseline.json).
func searchIndexWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || unicode.Is(unicode.Co, r)
}

// searchLinesHoldPhrase is whether a line of folded search text holds one of
// phrases, its words side by side in order, as the index matches a phrase: in
// the line's words or, with grams, in the words and pairs the index adds for
// it (searchLineGrams). A phrase of one word is the index's word alone (the
// word a database item's ID is: database_unique_id_search.go).
func searchLinesHoldPhrase(text string, phrases [][]string, grams bool) bool {
	for line := range strings.SplitSeq(text, "\n") {
		for _, phrase := range phrases {
			if searchLineHoldsPhrase(line, phrase, grams) {
				return true
			}
		}
	}
	return false
}

func searchLineHoldsPhrase(line string, phrase []string, grams bool) bool {
	if len(phrase) == 0 {
		return false
	}
	for _, word := range phrase {
		if !strings.Contains(line, word) {
			return false
		}
	}
	if searchWordsHoldPhrase(strings.FieldsFunc(line, func(r rune) bool { return !searchIndexWordRune(r) }), phrase) {
		return true
	}
	if !grams {
		return false
	}
	made := strings.Builder{}
	searchLineGrams(&made, line, nil)
	return searchWordsHoldPhrase(strings.Fields(made.String()), phrase)
}

func searchWordsHoldPhrase(words, phrase []string) bool {
	for start := 0; start+len(phrase) <= len(words); start++ {
		if slices.Equal(words[start:start+len(phrase)], phrase) {
			return true
		}
	}
	return false
}

// workspaceSearchRowsHoldInALine is which pages of rows the index found
// holding a phrase hold it in a line of one of them: each page's rows are
// read a few at a time, its first at once, until one does — a chunk with the
// end of the one before it (workspace_search_chunks.go), a page's row indexed
// before chunks with its title as its first line.
func workspaceSearchRowsHoldInALine(app core.App, found []workspaceSearchFoundRow, phrases [][]string, grams bool) (map[string]bool, error) {
	pages, rows := []string{}, map[string][]int64{}
	for _, row := range found {
		if _, seen := rows[row.PageID]; !seen {
			pages = append(pages, row.PageID)
		}
		rows[row.PageID] = append(rows[row.PageID], row.Row)
	}
	held, read := map[string]bool{}, map[string]int{}
	for size := 1; ; size *= 2 {
		asked, of := []int64{}, map[int64]string{}
		for _, page := range pages {
			if held[page] {
				continue
			}
			next := rows[page][read[page]:min(len(rows[page]), read[page]+size)]
			read[page] += len(next)
			for _, row := range next {
				asked, of[row] = append(asked, row), page
			}
		}
		if len(asked) == 0 {
			return held, nil
		}
		encoded, err := json.Marshal(asked)
		if err != nil {
			return nil, err
		}
		texts := []struct {
			Row  int64  `db:"row"`
			Text string `db:"text"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[rowid]] AS [[row]], [[title]] || char(10) || [[body]] AS [[text]] FROM {{leafen_search_pages_fts}}
			WHERE [[rowid]] IN (SELECT [[value]] FROM json_each({:rows}))
		`).Bind(dbx.Params{"rows": string(encoded)}).All(&texts); err != nil {
			return nil, err
		}
		for _, text := range texts {
			if page := of[text.Row]; !held[page] && searchLinesHoldPhrase(text.Text, phrases, grams) {
				held[page] = true
			}
		}
	}
}
