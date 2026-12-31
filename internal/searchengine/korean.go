package searchengine

import (
	"fmt"
	"log"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	ko "github.com/ikawaha/kagome-dict-ko"
	"github.com/ikawaha/kagome/v2/tokenizer"
)

// Korean is searched by its morphemes too: a word read without its
// particles and endings, a verb or an adjective by its stem, a compound noun
// by its parts — "꿀벌" finds the name "벌꿀" (꿀 and 벌) and a text holding
// "벌고" (the stem 벌), "꿀벌얼마를벌었다" marks "[얼마]를 [벌]고". The words
// are read by kagome with mecab-ko-dic, the dictionary Lucene's and
// Elasticsearch's Korean analyzer (nori) is built from, and their morphemes
// kept as nori keeps them by default: its parts of speech it leaves out —
// endings, particles, suffixes and prefixes, adverbs, determiners,
// interjections, marks — are left out here too.
//
// A word of Korean is a run of Hangul between spaces, marks and other
// scripts; each is read on its own, so the same word reads the same in a
// name, a body and the keywords. An index holds each morpheme as a word of
// its own marked by a private-use character (MorphemeMark), which no keyword
// holds, among a text's grams, beside the pairs it holds a run of Hangul by
// (Grams): the pairs find a word as written, the morphemes a word's other
// forms (MorphemeTerm), which a service may list after it.
//
// The dictionary is read at its first use, or ahead of it (LoadKorean),
// about a second, and kept, some 60 MB. Of it only what the reading needs is
// kept — the parts of speech as one bit each and how a compound or an
// inflected form is made, read from a table made from the dictionary ahead
// (korean_made.go) — and its words' other features aren't read.

// MorphemeMark starts a morpheme's word in an index.
const MorphemeMark = '\uE003'

// KoreanSpan is a stretch of a word of Korean, in characters, and the
// morphemes search finds it by; Stem is one that is a verb's or an adjective's
// stem, which takes an ending after it and stands for no word alone.
type KoreanSpan struct {
	Start, End int
	Morphemes  []string
	Stem       bool
}

type koreanReader struct {
	tokenizer *tokenizer.Tokenizer
	// kept is, for each of the dictionary's words, whether its first part
	// of speech is one search keeps; stems, whether it is a verb's or an
	// adjective's stem.
	kept, stems []uint64
	// made are the words made of others — a compound, an inflected form, an
	// analysed one — by their IDs in order, each with where its parts start
	// in parts: each part its form and a byte, koreanPartKept or
	// koreanPartLeft.
	made  []int32
	at    []uint32
	parts string
}

const (
	koreanPartKept = '\x01'
	koreanPartLeft = '\x02'
	koreanPartEnds = "\x01\x02"
)

var korean struct {
	once   sync.Once
	reader *koreanReader
	// readFrom and readTo are when the dictionary was read, in Unix
	// nanoseconds.
	readFrom, readTo atomic.Int64
}

// LoadKorean reads the dictionary now, if it hasn't been, so a first text
// or search holding Korean doesn't wait for it: a server whose index holds
// Korean calls it as it starts, in the background. It is whether the
// dictionary could be read; when it can't, Korean is found by its pairs
// alone.
func LoadKorean() bool {
	return koreanReaderLoaded() != nil
}

// LoadKoreanFor is LoadKorean where what is about to be written holds Korean:
// texts, or what JSON says, any text in it. A service whose texts' words are
// read inside its file's write calls it before the write begins, for everyone
// else's writes there wait until it ends.
func LoadKoreanFor(written ...any) {
	if korean.readTo.Load() == 0 && slices.ContainsFunc(written, koreanWithin) {
		LoadKorean()
	}
}

func koreanWithin(value any) bool {
	switch value := value.(type) {
	case string:
		return KoreanHolds(value)
	case []any:
		return slices.ContainsFunc(value, koreanWithin)
	case map[string]any:
		for _, one := range value {
			if koreanWithin(one) {
				return true
			}
		}
	}
	return false
}

// koreanReaderLoaded is the reader, read at its first use; nil when the
// dictionary can't be read.
func koreanReaderLoaded() *koreanReader {
	korean.once.Do(func() {
		korean.readFrom.Store(time.Now().UnixNano())
		defer func() {
			// The dictionary package panics on data it can't read.
			if recover() != nil {
				korean.reader = nil
			}
			korean.readTo.Store(time.Now().UnixNano())
		}()
		korean.reader = loadKoreanReader()
	})
	return korean.reader
}

// KoreanReadingWithin is how much of a stretch of time went on reading the
// dictionary, once for the whole server: an index timing its own work
// leaves that out.
func KoreanReadingWithin(from, to time.Time) time.Duration {
	start, end := korean.readFrom.Load(), korean.readTo.Load()
	if start == 0 || end == 0 {
		return 0
	}
	return time.Duration(max(min(end, to.UnixNano())-max(start, from.UnixNano()), 0))
}

func loadKoreanReader() *koreanReader {
	table, err := koreanMadeTableFor(koreanMadeTable, koreanDictionaryRelease())
	dictionary := ko.Dict
	if err == nil {
		dictionary = ko.DictShrink
	}
	read := dictionary()
	if err == nil && table.morphs != len(read.Morphs) {
		err = fmt.Errorf("the table is of %d words, the dictionary has %d", table.morphs, len(read.Morphs))
		cleared(read)
		read = ko.Dict()
	}
	if err != nil {
		// A build with another release of the dictionary reads its words'
		// features as they are, the whole dictionary at once.
		log.Printf("leafen: search reads the whole Korean dictionary, its table of made words doesn't fit (%v); go run ./cmd/leafen-korean-table -write makes it again", err)
		table.made, table.at, table.parts = koreanMadeOf(read.Contents)
	}
	reader := &koreanReader{kept: make([]uint64, (len(read.Morphs)+63)/64), stems: make([]uint64, (len(read.Morphs)+63)/64), made: table.made, at: table.at, parts: table.parts}
	names := read.POSTable.NameList
	for id := range read.Morphs {
		if tags := read.POSTable.POSs[id]; len(tags) > 0 && int(tags[0]) < len(names) && koreanTagKept(names[tags[0]]) {
			reader.kept[id/64] |= 1 << (id % 64)
			if koreanTagStem(names[tags[0]]) {
				reader.stems[id/64] |= 1 << (id % 64)
			}
		}
	}
	// What the reading needs is kept above; the parts of speech of every
	// word, and the features when they were read, go.
	read.Contents, read.POSTable.POSs = nil, nil
	made, err := tokenizer.New(read, tokenizer.OmitBosEos())
	if err != nil {
		return nil
	}
	reader.tokenizer = made
	// Reading the dictionary held more at once than stays — some 140 MB,
	// of which about 60 stay: the rest goes back to the system now, not as
	// the runtime gets round to it.
	debug.FreeOSMemory()
	return reader
}

// cleared lets go of all a value holds.
func cleared[T any](value *T) {
	var empty T
	*value = empty
}

// koreanTagKept is whether search keeps a morpheme of a part of speech
// (mecab-ko-dic's tags), by the first of a word's tags: not those nori's
// part of speech filter leaves out by default — endings (E…), particles
// (J…), interjections, adverbs, determiners, prefixes and suffixes — nor
// marks and other scripts (S…). A word the dictionary doesn't know is kept,
// a noun.
func koreanTagKept(tags string) bool {
	tag, _, _ := strings.Cut(tags, "+")
	switch {
	case tag == "" || tag[0] == 'E' || tag[0] == 'J' || tag[0] == 'S':
		return false
	}
	switch tag {
	case "IC", "MAG", "MAJ", "MM", "XPN", "XSA", "XSN", "XSV", "UNA", "NA", "VSV":
		return false
	}
	return true
}

// koreanTagStem is whether a part of speech is a verb's or an adjective's stem
// alone, no ending with it.
func koreanTagStem(tags string) bool {
	return tags == "VV" || tags == "VA" || tags == "VX"
}

// madeParts is a word's parts, its form and whether search keeps it each,
// when it is made of others.
func (reader *koreanReader) madeParts(id int) ([]string, []bool, bool) {
	low, high := 0, len(reader.made)
	for low < high {
		middle := (low + high) / 2
		if int(reader.made[middle]) < id {
			low = middle + 1
		} else {
			high = middle
		}
	}
	if low == len(reader.made) || int(reader.made[low]) != id {
		return nil, nil, false
	}
	written := reader.parts[reader.at[low]:reader.at[low+1]]
	forms, kept := []string{}, []bool{}
	for written != "" {
		end := strings.IndexAny(written, koreanPartEnds)
		if end < 0 {
			break
		}
		forms, kept = append(forms, written[:end]), append(kept, written[end] == koreanPartKept)
		written = written[end+1:]
	}
	return forms, kept, true
}

// read is a word of Korean's spans: each word of the dictionary it is read
// as, a compound by its parts where they spell it, and the morphemes of each
// search keeps — a word made of others by its parts' forms ("갔" is 가), one
// unknown by itself.
func (reader *koreanReader) read(word string) []KoreanSpan {
	spans := []KoreanSpan{}
	for _, token := range reader.tokenizer.Analyze(word, tokenizer.Normal) {
		switch token.Class {
		case tokenizer.KNOWN:
			forms, kept, made := reader.madeParts(token.ID)
			if !made {
				if reader.kept[token.ID/64]&(1<<(token.ID%64)) != 0 && KoreanHolds(token.Surface) {
					spans = append(spans, KoreanSpan{Start: token.Start, End: token.End, Morphemes: []string{token.Surface},
						Stem: reader.stems[token.ID/64]&(1<<(token.ID%64)) != 0})
				}
				continue
			}
			if strings.Join(forms, "") == token.Surface {
				at := token.Start
				for index, form := range forms {
					length := utf8.RuneCountInString(form)
					if kept[index] && KoreanHolds(form) {
						spans = append(spans, KoreanSpan{Start: at, End: at + length, Morphemes: []string{form}})
					}
					at += length
				}
				continue
			}
			span := KoreanSpan{Start: token.Start, End: token.End}
			for index, form := range forms {
				if kept[index] && KoreanHolds(form) {
					span.Morphemes = append(span.Morphemes, form)
				}
			}
			if len(span.Morphemes) > 0 {
				spans = append(spans, span)
			}
		case tokenizer.UNKNOWN:
			if KoreanHolds(token.Surface) {
				spans = append(spans, KoreanSpan{Start: token.Start, End: token.End, Morphemes: []string{token.Surface}})
			}
		}
	}
	return spans
}

// koreanRead keeps the words read lately: a text's words repeat, and a
// search reads its results' names and lines again.
var koreanRead = struct {
	sync.Mutex
	spans map[string][]KoreanSpan
}{spans: map[string][]KoreanSpan{}}

const (
	koreanReadMost = 1 << 16
	// koreanWordRunes is the longest word read whole; a longer run of
	// Hangul without a space, no word of the language, is read in pieces.
	koreanWordRunes = 64
)

// KoreanSpans is a word of Korean's spans: each stretch of it the
// dictionary reads as a word, with the morphemes search keeps of it; none
// while the dictionary can't be read.
func KoreanSpans(word string) []KoreanSpan {
	// A longer one is its pieces', each kept as a word is: what is kept
	// stays as small as a word, however long a run without a space.
	if utf8.RuneCountInString(word) > koreanWordRunes {
		var spans []KoreanSpan
		runes := []rune(word)
		for start := 0; start < len(runes); start += koreanWordRunes {
			for _, span := range KoreanSpans(string(runes[start:min(start+koreanWordRunes, len(runes))])) {
				span.Start, span.End = span.Start+start, span.End+start
				spans = append(spans, span)
			}
		}
		return spans
	}
	koreanRead.Lock()
	spans, known := koreanRead.spans[word]
	koreanRead.Unlock()
	if known {
		return spans
	}
	reader := koreanReaderLoaded()
	if reader == nil {
		return nil
	}
	spans = reader.read(word)
	koreanRead.Lock()
	if len(koreanRead.spans) >= koreanReadMost {
		clear(koreanRead.spans)
	}
	koreanRead.spans[word] = spans
	koreanRead.Unlock()
	return spans
}

// KoreanWordAt is where a word of Korean stands in a text, in characters.
type KoreanWordAt struct{ Start, End int }

// KoreanWordsIn are a text's words of Korean: its runs of Hangul.
func KoreanWordsIn(text []rune) []KoreanWordAt {
	words := []KoreanWordAt{}
	start := -1
	for index, r := range text {
		hangul := unicode.Is(unicode.Hangul, r)
		switch {
		case hangul && start < 0:
			start = index
		case !hangul && start >= 0:
			words, start = append(words, KoreanWordAt{start, index}), -1
		}
	}
	if start >= 0 {
		words = append(words, KoreanWordAt{start, len(text)})
	}
	return words
}

// KoreanMorphemes are a text's morphemes, each once, in order.
func KoreanMorphemes(text string) []string {
	runes := []rune(text)
	morphemes, seen := []string{}, map[string]bool{}
	for _, word := range KoreanWordsIn(runes) {
		for _, span := range KoreanSpans(string(runes[word.Start:word.End])) {
			for _, morpheme := range span.Morphemes {
				if !seen[morpheme] {
					seen[morpheme] = true
					morphemes = append(morphemes, morpheme)
				}
			}
		}
	}
	return morphemes
}

// writeKoreanMorphemes writes a folded line's morphemes as an index holds
// them, each a word with a space after it.
func writeKoreanMorphemes(grams *strings.Builder, line string) {
	if !KoreanHolds(line) {
		return
	}
	for _, morpheme := range KoreanMorphemes(line) {
		grams.WriteRune(MorphemeMark)
		grams.WriteString(morpheme)
		grams.WriteByte(' ')
	}
}

// KoreanHolds is whether a text holds a syllable of Hangul, not its
// letters alone (the ending "ᆫ지", a letter typed on its own).
func KoreanHolds(text string) bool {
	for _, r := range text {
		if r >= 0xAC00 && r <= 0xD7A3 {
			return true
		}
	}
	return false
}

// KeywordMorphemes are a keyword's morphemes, a word of Hangul alone, when
// they are other than the word itself; nil otherwise: "검색" is its one
// morpheme, which its pairs find already.
func KeywordMorphemes(word string) []string {
	if !HangulWord(word) || !KoreanHolds(word) {
		return nil
	}
	morphemes := KoreanMorphemes(word)
	if len(morphemes) == 0 || len(morphemes) == 1 && morphemes[0] == word {
		return nil
	}
	return morphemes
}

// KoreanWanted is a keyword's morphemes as a set (KeywordMorphemes), none
// for a keyword of none.
func KoreanWanted(keyword string) map[string]bool {
	morphemes := KeywordMorphemes(keyword)
	if len(morphemes) == 0 {
		return nil
	}
	wanted := make(map[string]bool, len(morphemes))
	for _, morpheme := range morphemes {
		wanted[morpheme] = true
	}
	return wanted
}

// KoreanWordMarks are where a word of Korean, folded, holds some of the
// morphemes wanted, in its characters, for a screen to mark them: each
// stretch of it read as one of them, stretches side by side one — "벌꿀"
// whole for "꿀벌", "[벌]고" for "벌꿀", "[얼마]를 [벌]고" for
// "꿀벌얼마를벌었다". The morphemes found go in held.
func KoreanWordMarks(word string, wanted, held map[string]bool) [][2]int {
	marks := [][2]int{}
	for _, span := range KoreanSpans(word) {
		hit := false
		for _, morpheme := range span.Morphemes {
			if wanted[morpheme] {
				hit, held[morpheme] = true, true
			}
		}
		if !hit {
			continue
		}
		if last := len(marks) - 1; last >= 0 && marks[last][1] == span.Start {
			marks[last][1] = span.End
		} else {
			marks = append(marks, [2]int{span.Start, span.End})
		}
	}
	return marks
}
