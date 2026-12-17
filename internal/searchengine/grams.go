package searchengine

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// An index holds, beside a text's folded words, what Grams adds for them: a
// text's words are what a search finds by their start, the grams what it
// finds a word by otherwise.
//
// A service may keep a word of its text whole — an ID such as "HQ-2" found
// only as written: WholeMark before it and WholeJoiner for each of its
// hyphens make it one word of the index (Tokenizer takes private-use
// characters as a word's own letters), which no word a person types starts,
// and the index adds no grams for it.

const (
	// WholeMark starts a word an index keeps whole.
	WholeMark = '\uE001'
	// WholeJoiner stands for a hyphen inside a word kept whole.
	WholeJoiner = '\uE002'
)

// Grams is what an index adds for folded text: each run of a paired script
// as its pairs and its last character, so every character starts an indexed
// word (a run of Hangul across the spaces between its letters), the Arabic
// and Hebrew words without the particles joined to their front, the parts of
// a word of letters and digits, and the morphemes of its words of Korean
// (korean.go). A run and a word end with their line, so the text's grams are
// its lines' in turn (LineGrams makes one line's, for an index that keeps a
// long text's lines).
func Grams(text string) string {
	grams := strings.Builder{}
	var run []string
	for line := range strings.SplitSeq(text, "\n") {
		run = LineGrams(&grams, line, run)
	}
	return strings.TrimSpace(grams.String())
}

// LineGrams writes a folded line's grams, each with a space after it, going
// through its characters as they come; run is room for a run's characters,
// given back for the next line.
func LineGrams(grams *strings.Builder, line string, run []string) []string {
	run = run[:0]
	// A word kept whole is one word of the index alone.
	line = withoutWholeWords(line)
	flush := func() {
		for index := 0; index+1 < len(run); index++ {
			grams.WriteString(run[index])
			grams.WriteString(run[index+1])
			grams.WriteByte(' ')
		}
		if len(run) > 0 {
			grams.WriteString(run[len(run)-1])
			grams.WriteByte(' ')
		}
		run = run[:0]
	}
	// A run of Hangul goes on across the spaces between its letters.
	spaced := false
	cluster := func(text string) {
		if PairedCluster(text) {
			if spaced && !(HangulCluster(text) && len(run) > 0 && HangulCluster(run[len(run)-1])) {
				flush()
			}
			run, spaced = append(run, text), false
			return
		}
		if len(run) > 0 && HangulCluster(run[len(run)-1]) {
			if r, _ := utf8.DecodeRuneInString(text); LineSpace(r) {
				spaced = true
				return
			}
		}
		spaced = false
		flush()
	}
	// Each character with the marks after it, as Clusters splits them.
	start := -1
	for index, r := range line {
		if start >= 0 && unicode.IsMark(r) {
			continue
		}
		if start >= 0 {
			cluster(line[start:index])
		}
		start = index
	}
	if start >= 0 {
		cluster(line[start:])
	}
	flush()
	// The words as Words finds them.
	for word := range strings.FieldsFuncSeq(line, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	}) {
		for _, stem := range WordStems(word) {
			grams.WriteString(stem)
			grams.WriteByte(' ')
		}
		for _, part := range WordParts(word) {
			grams.WriteString(part)
			grams.WriteByte(' ')
		}
	}
	// The morphemes of its words of Korean, last (korean.go).
	writeKoreanMorphemes(grams, line)
	return run
}

// withoutWholeWords is a line of folded text without its words kept whole,
// a space for each, whose grams an index doesn't add.
func withoutWholeWords(line string) string {
	at := strings.IndexRune(line, WholeMark)
	if at < 0 {
		return line
	}
	kept := strings.Builder{}
	for at >= 0 {
		kept.WriteString(line[:at])
		kept.WriteByte(' ')
		line = line[at+utf8.RuneLen(WholeMark):]
		end := strings.IndexFunc(line, func(r rune) bool {
			return r != WholeJoiner && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
		})
		if end < 0 {
			line = ""
			break
		}
		line = line[end:]
		at = strings.IndexRune(line, WholeMark)
	}
	kept.WriteString(line)
	return kept.String()
}

var (
	arabicConjunctions = []string{"", "و", "ف"}
	arabicPrepositions = []string{"", "ب", "ك", "ل"}
	hebrewPrefixes     = "הובלמשכ"
)

// WordParts are a word of letters and digits cut where they meet ("page12":
// page, 12), each a word of its own; none for a word of either alone.
func WordParts(word string) []string {
	parts := []string{}
	start, letters := 0, false
	for index, r := range word {
		if unicode.IsMark(r) {
			continue
		}
		digit := unicode.IsDigit(r)
		if index > 0 && digit == letters {
			parts = append(parts, word[start:index])
			start = index
		}
		letters = !digit
	}
	if len(parts) == 0 {
		return nil
	}
	return append(parts, word[start:])
}

// WordStems are an Arabic-script or Hebrew word without the particles
// joined to its front: and, so, by, as, for, the (و ف ب ك ل ال; ل with ال
// is لل), and Hebrew's one-letter ones (ה ו ב ל מ ש כ), up to two of them.
// A stem keeps two letters at least.
func WordStems(word string) []string {
	first, _ := utf8.DecodeRuneInString(word)
	stems := []string{}
	add := func(stem string) {
		if utf8.RuneCountInString(stem) < 2 {
			return
		}
		for _, existing := range stems {
			if existing == stem {
				return
			}
		}
		stems = append(stems, stem)
	}
	switch {
	case unicode.Is(unicode.Arabic, first):
		for _, conjunction := range arabicConjunctions {
			for _, preposition := range arabicPrepositions {
				for _, article := range []string{"", "ال"} {
					prefix := conjunction + preposition + article
					if preposition == "ل" && article == "ال" {
						prefix = conjunction + "لل"
					}
					if prefix == "" || !strings.HasPrefix(word, prefix) {
						continue
					}
					rest := strings.TrimPrefix(word, prefix)
					add(rest)
					if article == "ال" && utf8.RuneCountInString(rest) >= 2 {
						add("ال" + rest)
					}
				}
			}
		}
	case unicode.Is(unicode.Hebrew, first):
		rest := word
		for strip := 0; strip < 2; strip++ {
			letter, size := utf8.DecodeRuneInString(rest)
			if !strings.ContainsRune(hebrewPrefixes, letter) {
				break
			}
			rest = rest[size:]
			add(rest)
		}
	}
	return stems
}
