package searchengine

import (
	"encoding/hex"
	"strings"
	"unicode"
)

// A search's folded words are asked of an FTS5 index as the terms below,
// each in FTS5's query syntax, which a match joins with AND, OR and column
// filters.

// Term is a word's term in a search: the start of a word, for an English
// word also the words of its stem (EnglishStemForms), for a word of a paired
// script its pairs in a row, and for a number's word the word whole
// (NumberWord).
func Term(word string) string {
	return Held(nil).Term(word)
}

// Term is a word's term in a search (Term), its start asked as the words
// the index holds of it.
func (held Held) Term(word string) string {
	if NumberWord(word) {
		return `"` + word + `"`
	}
	starts := held.starts(word)
	clusters := Clusters(word)
	for _, cluster := range clusters {
		if !PairedCluster(cluster) {
			for _, form := range EnglishStemForms(word) {
				starts = append(starts, `"`+form+`"`)
			}
			return anyTerm(starts)
		}
	}
	if len(clusters) < 2 {
		return anyTerm(starts)
	}
	pairs := make([]string, 0, len(clusters)-1)
	for index := 0; index+1 < len(clusters); index++ {
		pairs = append(pairs, clusters[index]+clusters[index+1])
	}
	// The start of a word too, while a text waits to be indexed in pairs.
	return anyTerm(append(starts, `"`+strings.Join(pairs, " ")+`"`))
}

// LooseTerm is Term with a word's pairs in any order, for a row whose words
// and pairs an index holds without their order.
func LooseTerm(word string) string {
	term := Term(word)
	clusters := Clusters(word)
	if len(clusters) < 3 || !PairedWord(word) {
		return term
	}
	pairs := make([]string, 0, len(clusters)-1)
	for index := 0; index+1 < len(clusters); index++ {
		pairs = append(pairs, `"`+clusters[index]+clusters[index+1]+`"`)
	}
	return `("` + word + `"* OR (` + strings.Join(pairs, " AND ") + `))`
}

// WholeTerm is a word's term held whole: the word, for an English word also
// the words of its stem, each whole, and for a number's word the word
// (Term). A word of a paired script keeps its term.
func WholeTerm(word string) string {
	if PairedWord(word) {
		return Term(word)
	}
	if forms := EnglishStemWholeForms(word); len(forms) > 0 {
		return `("` + word + `" OR "` + strings.Join(forms, `" OR "`) + `")`
	}
	return `"` + word + `"`
}

// NumberWord is whether a keyword is digits alone, a number's word, found
// whole: "11/23" finds no "110/230", "1123" or "114-67 2383", "8123" no text
// holding "81234".
func NumberWord(word string) bool {
	if word == "" {
		return false
	}
	for _, r := range word {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// StartTerm is a word's term as the start of a word alone.
func StartTerm(word string) string {
	return `"` + word + `"*`
}

// OrderedPairsTerm is an ordered term of Term without the start of the
// word: its pairs alone. A row indexed in pairs holds them wherever it holds
// the word, and a start of a word reads every row holding a word of that
// start before it can say anything about one item. A phrase in quotes is
// itself.
func OrderedPairsTerm(term string) string {
	start, pairs, found := strings.Cut(term, `"* OR "`)
	if !found || !strings.HasPrefix(start, `("`) || !strings.HasSuffix(pairs, `")`) {
		return term
	}
	return `"` + strings.TrimSuffix(pairs, ")")
}

// MorphemeTerm is a morpheme's word as a match asks it (korean.go).
func MorphemeTerm(morpheme string) string {
	return `"` + string(MorphemeMark) + morpheme + `"`
}

// MorphemesTerm is a match asking morphemes, joined by AND or OR.
func MorphemesTerm(morphemes []string, join string) string {
	terms := make([]string, 0, len(morphemes))
	for _, morpheme := range morphemes {
		terms = append(terms, MorphemeTerm(morpheme))
	}
	if len(terms) == 1 {
		return terms[0]
	}
	return "(" + strings.Join(terms, " "+join+" ") + ")"
}

// KeyToken is a value as one word of an index, which only the same value
// matches: kind, a letter or a few that say what the value is, then the
// value's bytes in hex. An index holds an item's ID or its scope so, in a
// column of its own a search narrows by (ColumnTerm).
func KeyToken(kind, value string) string {
	return kind + hex.EncodeToString([]byte(value))
}

// ColumnTerm is a match asking a column for a word whole.
func ColumnTerm(column, token string) string {
	return column + `:"` + strings.ReplaceAll(token, `"`, `""`) + `"`
}
