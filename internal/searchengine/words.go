package searchengine

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Search finds a word in any language. An index reads text as words, a word
// being letters, digits and their combining marks — a vowel sign stays with
// its consonant, so a Devanagari or Myanmar word isn't cut into consonants
// (Tokenizer, Words). Scripts written without spaces between words, or that
// join words — Hangul, Han, Hiragana, Katakana, Thai, Lao, Khmer, Myanmar,
// Tibetan — are also indexed as pairs of characters, and a word of them is
// searched as its pairs in a row, so a word is found inside a longer run
// ("계약서" in "물품공급계약서를", "合同" in a Chinese sentence) and a
// two-character word as well. Diacritics fold in any script ("resume" finds
// "résumé", "hop dong" finds "hợp đồng", "иод" finds "йод"; Fold), and an
// Arabic, Persian, Urdu or Hebrew word is also indexed without the particles
// joined to its front ("العقد" finds "والعقد", "חוזה" finds "החוזה"). A Latin
// word joined of others ("Kaufvertrag") isn't split, as search engines don't.
//
// Korean is written with spaces between its words, and a Korean reader types
// a compound joined or spaced as it comes ("주거불평등" for "주거 불평등",
// "청년세대" for "청년 세대의"): a run of Hangul goes on across the spaces
// between its letters on a line, so a word of Hangul alone is found there,
// joined or spaced, in the index (LineGrams) and in a text (HangulRuns)
// alike. Only spaces join a run: a line's end, a punctuation mark or another
// script's word ends it.

// Words are a text's words as an index reads them: its runs of letters,
// digits and marks.
func Words(text string) []string {
	words := []string{}
	for _, part := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	}) {
		if part = strings.TrimSpace(part); part != "" {
			words = append(words, part)
		}
	}
	return words
}

// PairedScript reports a letter of the scripts searched by pairs.
func PairedScript(r rune) bool {
	return unicode.In(r, unicode.Hangul, unicode.Han, unicode.Hiragana, unicode.Katakana,
		unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar, unicode.Tibetan) ||
		// The prolonged sound marks belong to no script.
		r == 'ー' || r == 'ｰ'
}

// Clusters splits text into characters, each with the marks after it.
func Clusters(text string) []string {
	clusters := []string{}
	start := -1
	for index, r := range text {
		if start >= 0 && unicode.IsMark(r) {
			continue
		}
		if start >= 0 {
			clusters = append(clusters, text[start:index])
		}
		start = index
	}
	if start >= 0 {
		clusters = append(clusters, text[start:])
	}
	return clusters
}

// PairedCluster is whether a character is of a script searched by pairs.
func PairedCluster(cluster string) bool {
	r, _ := utf8.DecodeRuneInString(cluster)
	return PairedScript(r)
}

// HangulCluster is whether a character is of Hangul.
func HangulCluster(cluster string) bool {
	r, _ := utf8.DecodeRuneInString(cluster)
	return unicode.Is(unicode.Hangul, r)
}

// LineSpace is a space between words on one line.
func LineSpace(r rune) bool {
	return r != '\n' && r != '\r' && unicode.IsSpace(r)
}

// PairedWord is whether a word is of a script written without spaces
// between words alone, found anywhere in a run of it.
func PairedWord(word string) bool {
	clusters := Clusters(word)
	for _, cluster := range clusters {
		if !PairedCluster(cluster) {
			return false
		}
	}
	return len(clusters) > 0
}

// HangulWord is whether a word is of Hangul alone, which search finds in a
// run of Hangul joined across its spaces (above).
func HangulWord(word string) bool {
	clusters := Clusters(word)
	for _, cluster := range clusters {
		if !HangulCluster(cluster) {
			return false
		}
	}
	return len(clusters) > 0
}

// HangulRun is a run of Hangul on a line with the spaces between its
// letters left out (Text), and where each of its characters stands in the
// text the runs were read from, in characters (At).
type HangulRun struct {
	Text []rune
	At   []int
}

// HangulRuns are a folded text's runs of Hangul, each with the spaces
// between its letters on a line left out.
func HangulRuns(text []rune) []HangulRun {
	runs := []HangulRun{}
	var run HangulRun
	spaced := false
	end := func() {
		if len(run.Text) > 0 {
			runs = append(runs, run)
		}
		run, spaced = HangulRun{}, false
	}
	for index, r := range text {
		switch {
		case unicode.Is(unicode.Hangul, r), len(run.Text) > 0 && !spaced && unicode.IsMark(r):
			run.Text, run.At, spaced = append(run.Text, r), append(run.At, index), false
		case len(run.Text) > 0 && LineSpace(r):
			spaced = true
		default:
			end()
		}
	}
	end()
	return runs
}

// HangulJoined are a folded text's runs of Hangul as HangulRuns reads them,
// each as one word.
func HangulJoined(text string) []string {
	joined := []string{}
	for _, run := range HangulRuns([]rune(text)) {
		joined = append(joined, string(run.Text))
	}
	return joined
}
