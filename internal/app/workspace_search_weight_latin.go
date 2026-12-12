package app

import (
	"strings"
	"unicode"
)

// How search weighs a keyword a line holds only as a part of a word of
// Latin letters and digits ("qelv" and "77" in "qelv77"), which it reads as
// one word (each pair both ways round in the page; the weights are
// workspace_search_weight.go's):
//
//   - such a part, in a word holding letters or digits no keyword makes up,
//     weighs nothing beside a keyword standing as a word of its own: for
//     "qelv" and "qelv zorb", "qelv y" and "qelv 77" before "qelv77 x" and
//     "qelv88 x", and "qelv zorb" before "qelv77 zorb"; for "77", "qelv 77"
//     before "qelv77 x";
//   - a word the keywords make up whole, joined, is one mark: written, as
//     a word of its own, but where it holds the whole query in its order
//     ("qelv77" for "qelv 77"), which weighs as a keyword's other form —
//     for "77 qelv", "qelv77 x" before "qelv y", after "77 qelv" and "qelv
//     77"; for "qelv 77", "qelv y" and "77qelv x" before "qelv77 x", "qelv
//     77" before "77qelv x"; with a word of its own after it the query's run
//     is written, as ever: for "qelv 77 zorb", "qelv77 zorb" before "zorb y";
//   - a word of Latin letters and digits typed alone, its parts the
//     keywords, weighs its parts standing apart in their order as a
//     keyword's other form: for "qelv77", "qelv77 x" before "qelv 77", "77
//     qelv" before "qelv77 x"; its parts in another word weigh as ever ("qelv
//     y" and "qelv88 x" in the page's order).
//
// A part of a word of other letters weighs as a word ("брив77", "13차"), and
// so does a part of digits where the query holds letters of another script:
// for "77", "zorb 77" and "qelv 77", "qelv 77" before "qelv77 x", but for
// "брив 77" and "차 77" the page's order; for "차 qelv", "qelv y" before
// "qelv77 x" still.

// workspaceSearchTerms are a search's keywords as a line is looked through
// for them (workspaceSearchHighlightWords), with how the query typed them.
type workspaceSearchTerms struct {
	words []string
	// lighter is, for each word, whether it weighs less as a part of a word
	// of Latin letters and digits: a word typed as one of its own, of Latin
	// letters, or of digits in a query whose letters are all Latin.
	lighter []bool
	// joined is whether the query is one word of Latin letters and digits,
	// its words that word's parts.
	joined bool
}

func workspaceSearchTermsOf(plainQuery string) workspaceSearchTerms {
	terms := workspaceSearchTerms{words: workspaceSearchHighlightWords(plainQuery)}
	latinOnly := true
	for _, r := range plainQuery {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
			latinOnly = false
		}
	}
	typed, alone := []string{}, map[string]bool{}
	for _, field := range strings.Fields(plainQuery) {
		for _, word := range workspaceSearchWords(field) {
			typed = append(typed, word)
			if searchWordParts(word) == nil {
				latin, letters := searchLatinLetters([]rune(word))
				alone[word] = alone[word] || latin || !letters && latinOnly && searchNumberWord(word)
			}
		}
	}
	terms.lighter = make([]bool, len(terms.words))
	for index, word := range terms.words {
		terms.lighter[index] = alone[word]
	}
	if len(typed) == 1 && searchWordParts(typed[0]) != nil {
		terms.joined, _ = searchLatinLetters([]rune(typed[0]))
	}
	return terms
}

// searchLatinLetters is whether a word's letters are all Latin, and whether
// it has any.
func searchLatinLetters(word []rune) (latin, letters bool) {
	for _, r := range word {
		if unicode.IsLetter(r) {
			if !unicode.Is(unicode.Latin, r) {
				return false, true
			}
			letters = true
		}
	}
	return letters, letters
}

// workspaceSearchLatinPart is how a keyword found in a line stands in a word
// of Latin letters and digits.
type workspaceSearchLatinPart int

const (
	// workspaceSearchNotLatinPart: as a word of its own, or as a part that
	// weighs as one.
	workspaceSearchNotLatinPart workspaceSearchLatinPart = iota
	// workspaceSearchLatinPartAlone: in a word holding letters or digits
	// besides the keywords ("qelv" in "qelv88").
	workspaceSearchLatinPartAlone
	// workspaceSearchLatinPartJoined: in a word the keywords make up whole
	// ("qelv" and "77" in "qelv77").
	workspaceSearchLatinPartJoined
)

// workspaceSearchLatinParts are how each keyword found in a line (in the
// line's order) stands in a word of Latin letters and digits, and, at the
// first keyword of a word the keywords make up, how many make it up.
func workspaceSearchLatinParts(shown []rune, found []workspaceSearchKeywordAt, terms workspaceSearchTerms) ([]workspaceSearchLatinPart, []int) {
	parts, joined := make([]workspaceSearchLatinPart, len(found)), make([]int, len(found))
	spans := make([][2]int, len(found))
	for index, at := range found {
		if at.word >= len(terms.lighter) || !terms.lighter[at.word] {
			continue
		}
		start, end := at.place[0], at.place[1]
		for start > 0 && workspaceSearchWordRune(shown[start-1]) {
			start--
		}
		for end < len(shown) && workspaceSearchWordRune(shown[end]) {
			end++
		}
		if latin, _ := searchLatinLetters(shown[start:end]); !latin || start == at.place[0] && end == at.place[1] {
			continue
		}
		parts[index], spans[index] = workspaceSearchLatinPartAlone, [2]int{start, end}
	}
	for index := 0; index < len(found); {
		if parts[index] == workspaceSearchNotLatinPart {
			index++
			continue
		}
		next, at := index, spans[index][0]
		for ; next < len(found) && parts[next] != workspaceSearchNotLatinPart && spans[next] == spans[index]; next++ {
			if found[next].place[0] != at {
				at = -1
			} else if at >= 0 {
				at = found[next].place[1]
			}
		}
		if next-index > 1 && at == spans[index][1] {
			for offset := index; offset < next; offset++ {
				parts[offset] = workspaceSearchLatinPartJoined
			}
			joined[index] = next - index
		}
		index = next
	}
	return parts, joined
}

// workspaceSearchStandApart is whether keywords found one after another
// have anything between them.
func workspaceSearchStandApart(found []workspaceSearchKeywordAt) bool {
	for index := 1; index < len(found); index++ {
		if found[index-1].place[1] < found[index].place[0] {
			return true
		}
	}
	return false
}
