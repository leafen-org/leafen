package app

import (
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	ko "github.com/ikawaha/kagome-dict-ko"
	"github.com/ikawaha/kagome/v2/tokenizer"
)

// Korean is searched by its morphemes too: a
// word read without its particles and endings, a verb or an adjective by its
// stem, a compound noun by its parts — "꿀벌" lists the title "벌꿀" (꿀 and
// 벌) and, below it, a page holding "벌고" (the stem 벌), "꿀벌얼마를벌었다"
// marks "[얼마]를 [벌]고". The words are read by kagome with mecab-ko-dic, the
// dictionary Lucene's and Elasticsearch's Korean analyzer (nori) is built
// from, and their morphemes kept as nori keeps them by default: its parts of
// speech it leaves out — endings, particles, suffixes and prefixes,
// adverbs, determiners, interjections, marks — are left out here too.
//
// A word of Korean is a run of Hangul between spaces, marks and other
// scripts; each is read on its own, so the same word reads the same in a
// title, a body and the keywords. The index holds each morpheme as a word of
// its own marked by a private-use character (searchMorphemeMark), which no
// keyword holds, beside the pairs it holds a run of Hangul by
// (workspace_search_language.go): the pairs find a word as written, the
// morphemes a word's other forms, listed after it (workspace_search_tiers.go).
//
// The dictionary is read at its first use, or as the server starts when its
// index holds Korean (warmSearchKorean), about a second, and kept, some 90 MB.
// Of it only what the reading needs is kept — the parts of speech as one bit
// each and how a compound or an inflected form is made — and its words' other
// features let go.

// searchMorphemeMark starts a morpheme's word in the index.
const searchMorphemeMark = ''

// searchKoreanSpan is a stretch of a word of Korean, in characters, and the
// morphemes search finds it by.
type searchKoreanSpan struct {
	start, end int
	morphemes  []string
}

type searchKoreanReader struct {
	tokenizer *tokenizer.Tokenizer
	// kept is, for each of the dictionary's words, whether its first part
	// of speech is one search keeps.
	kept []uint64
	// made are the words made of others — a compound, an inflected form, an
	// analysed one — by their IDs in order, each with where its parts start
	// in parts: each part its form and a byte, searchKoreanPartKept or
	// searchKoreanPartLeft.
	made  []int32
	at    []uint32
	parts string
}

const (
	searchKoreanPartKept = '\x01'
	searchKoreanPartLeft = '\x02'
	searchKoreanPartEnds = "\x01\x02"
)

var searchKorean struct {
	once   sync.Once
	reader *searchKoreanReader
	// readFrom and readTo are when the dictionary was read, in Unix
	// nanoseconds.
	readFrom, readTo atomic.Int64
}

// warmSearchKorean reads the dictionary as the server starts, in the
// background, when a title in the index holds Hangul: a first search of
// Korean then doesn't wait for it. A server with none reads it when a page
// or a search first holds some.
func warmSearchKorean(app core.App) {
	holds := 0
	// dropped read: only reads the dictionary ahead; unread, it is read at its first use
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_search_pages}} WHERE [[title_folded]] GLOB {:hangul})`).
		Bind(dbx.Params{"hangul": "*[가-힣]*"}).Row(&holds); err != nil || holds == 0 {
		return
	}
	searchKoreanReaderLoaded()
}

// searchKoreanReaderLoaded is the reader, read at its first use; nil when
// the dictionary can't be read, search then finding Korean by its pairs
// alone.
func searchKoreanReaderLoaded() *searchKoreanReader {
	searchKorean.once.Do(func() {
		searchKorean.readFrom.Store(time.Now().UnixNano())
		defer func() {
			// The dictionary package panics on data it can't read.
			if recover() != nil {
				searchKorean.reader = nil
			}
			searchKorean.readTo.Store(time.Now().UnixNano())
		}()
		searchKorean.reader = loadSearchKoreanReader()
	})
	return searchKorean.reader
}

// searchKoreanReadingWithin is how much of a stretch of time went on reading
// the dictionary. The first page holding Korean that the index makes waits
// about a second for it, once for the whole server: that is not the page's
// own making, by which it waits for its next turn (projection_pace.go) — a
// long page being written to would otherwise wait some ten seconds, and the
// words written meanwhile not be found until then.
func searchKoreanReadingWithin(from, to time.Time) time.Duration {
	start, end := searchKorean.readFrom.Load(), searchKorean.readTo.Load()
	if start == 0 || end == 0 {
		return 0
	}
	return time.Duration(max(min(end, to.UnixNano())-max(start, from.UnixNano()), 0))
}

func loadSearchKoreanReader() *searchKoreanReader {
	dictionary := ko.Dict()
	reader := &searchKoreanReader{kept: make([]uint64, (len(dictionary.Morphs)+63)/64)}
	names := dictionary.POSTable.NameList
	parts := strings.Builder{}
	for id := range dictionary.Morphs {
		if tags := dictionary.POSTable.POSs[id]; len(tags) > 0 && int(tags[0]) < len(names) && searchKoreanTagKept(names[tags[0]]) {
			reader.kept[id/64] |= 1 << (id % 64)
		}
		// A word's features after its part of speech: meaning, final
		// consonant, reading, type, first and last part, expression.
		if id >= len(dictionary.Contents) {
			continue
		}
		features := dictionary.Contents[id]
		if len(features) < 7 || features[3] == "*" {
			continue
		}
		reader.made, reader.at = append(reader.made, int32(id)), append(reader.at, uint32(parts.Len()))
		for _, part := range strings.Split(features[6], "+") {
			fields := strings.Split(part, "/")
			if len(fields) < 2 || fields[0] == "" {
				continue
			}
			parts.WriteString(fields[0])
			if searchKoreanTagKept(fields[1]) {
				parts.WriteByte(searchKoreanPartKept)
			} else {
				parts.WriteByte(searchKoreanPartLeft)
			}
		}
	}
	reader.at = append(reader.at, uint32(parts.Len()))
	reader.parts = parts.String()
	// What the reading needs is kept above; the features and parts of
	// speech of every word, most of the dictionary's memory, go.
	dictionary.Contents, dictionary.POSTable.POSs = nil, nil
	made, err := tokenizer.New(dictionary, tokenizer.OmitBosEos())
	if err != nil {
		return nil
	}
	reader.tokenizer = made
	// Reading the dictionary held some 220 MB at once, of which about 90
	// stay: the rest goes back to the system now, not as the runtime gets
	// round to it.
	debug.FreeOSMemory()
	return reader
}

// searchKoreanTagKept is whether search keeps a morpheme of a part of speech
// (mecab-ko-dic's tags), by the first of a word's tags: not those nori's part
// of speech filter leaves out by default — endings (E…), particles (J…),
// interjections, adverbs, determiners, prefixes and suffixes — nor marks and
// other scripts (S…). A word the dictionary doesn't know is kept, a noun.
func searchKoreanTagKept(tags string) bool {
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

// madeParts is a word's parts, its form and whether search keeps it each,
// when it is made of others.
func (reader *searchKoreanReader) madeParts(id int) ([]string, []bool, bool) {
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
		end := strings.IndexAny(written, searchKoreanPartEnds)
		if end < 0 {
			break
		}
		forms, kept = append(forms, written[:end]), append(kept, written[end] == searchKoreanPartKept)
		written = written[end+1:]
	}
	return forms, kept, true
}

// read is a word of Korean's spans: each word of the dictionary it is read
// as, a compound by its parts where they spell it, and the morphemes of each
// search keeps — a word made of others by its parts' forms ("갔" is 가), one
// unknown by itself.
func (reader *searchKoreanReader) read(word string) []searchKoreanSpan {
	spans := []searchKoreanSpan{}
	for _, token := range reader.tokenizer.Analyze(word, tokenizer.Normal) {
		switch token.Class {
		case tokenizer.KNOWN:
			forms, kept, made := reader.madeParts(token.ID)
			if !made {
				if reader.kept[token.ID/64]&(1<<(token.ID%64)) != 0 && searchKoreanHolds(token.Surface) {
					spans = append(spans, searchKoreanSpan{start: token.Start, end: token.End, morphemes: []string{token.Surface}})
				}
				continue
			}
			if strings.Join(forms, "") == token.Surface {
				at := token.Start
				for index, form := range forms {
					length := utf8.RuneCountInString(form)
					if kept[index] && searchKoreanHolds(form) {
						spans = append(spans, searchKoreanSpan{start: at, end: at + length, morphemes: []string{form}})
					}
					at += length
				}
				continue
			}
			span := searchKoreanSpan{start: token.Start, end: token.End}
			for index, form := range forms {
				if kept[index] && searchKoreanHolds(form) {
					span.morphemes = append(span.morphemes, form)
				}
			}
			if len(span.morphemes) > 0 {
				spans = append(spans, span)
			}
		case tokenizer.UNKNOWN:
			if searchKoreanHolds(token.Surface) {
				spans = append(spans, searchKoreanSpan{start: token.Start, end: token.End, morphemes: []string{token.Surface}})
			}
		}
	}
	return spans
}

// searchKoreanRead keeps the words read lately: a page's words repeat, and a
// search reads its results' titles and lines again.
var searchKoreanRead = struct {
	sync.Mutex
	spans map[string][]searchKoreanSpan
}{spans: map[string][]searchKoreanSpan{}}

const (
	searchKoreanReadMost = 1 << 16
	// searchKoreanWordRunes is the longest word read whole; a longer run of
	// Hangul without a space, no word of the language, is read in pieces.
	searchKoreanWordRunes = 64
)

// searchKoreanSpans is a word of Korean's spans (searchKoreanReader.read);
// none while the dictionary can't be read.
func searchKoreanSpans(word string) []searchKoreanSpan {
	searchKoreanRead.Lock()
	spans, known := searchKoreanRead.spans[word]
	searchKoreanRead.Unlock()
	if known {
		return spans
	}
	reader := searchKoreanReaderLoaded()
	if reader == nil {
		return nil
	}
	runes := []rune(word)
	for start := 0; start < len(runes); start += searchKoreanWordRunes {
		piece := runes[start:min(start+searchKoreanWordRunes, len(runes))]
		for _, span := range reader.read(string(piece)) {
			span.start, span.end = span.start+start, span.end+start
			spans = append(spans, span)
		}
	}
	searchKoreanRead.Lock()
	if len(searchKoreanRead.spans) >= searchKoreanReadMost {
		clear(searchKoreanRead.spans)
	}
	searchKoreanRead.spans[word] = spans
	searchKoreanRead.Unlock()
	return spans
}

// searchKoreanWordAt is where a word of Korean stands in a text, in
// characters.
type searchKoreanWordAt struct{ start, end int }

// searchKoreanWordsIn are a text's words of Korean: its runs of Hangul.
func searchKoreanWordsIn(text []rune) []searchKoreanWordAt {
	words := []searchKoreanWordAt{}
	start := -1
	for index, r := range text {
		hangul := unicode.Is(unicode.Hangul, r)
		switch {
		case hangul && start < 0:
			start = index
		case !hangul && start >= 0:
			words, start = append(words, searchKoreanWordAt{start, index}), -1
		}
	}
	if start >= 0 {
		words = append(words, searchKoreanWordAt{start, len(text)})
	}
	return words
}

// searchKoreanMorphemes are a text's morphemes, each once, in order.
func searchKoreanMorphemes(text string) []string {
	runes := []rune(text)
	morphemes, seen := []string{}, map[string]bool{}
	for _, word := range searchKoreanWordsIn(runes) {
		for _, span := range searchKoreanSpans(string(runes[word.start:word.end])) {
			for _, morpheme := range span.morphemes {
				if !seen[morpheme] {
					seen[morpheme] = true
					morphemes = append(morphemes, morpheme)
				}
			}
		}
	}
	return morphemes
}

// writeSearchKoreanMorphemes writes a folded line's morphemes as the index
// holds them, each a word with a space after it.
func writeSearchKoreanMorphemes(grams *strings.Builder, line string) {
	if !searchKoreanHolds(line) {
		return
	}
	for _, morpheme := range searchKoreanMorphemes(line) {
		grams.WriteRune(searchMorphemeMark)
		grams.WriteString(morpheme)
		grams.WriteByte(' ')
	}
}

// searchKoreanHolds is whether a text holds a syllable of Hangul, not its
// letters alone (the ending "ᆫ지", a letter typed on its own).
func searchKoreanHolds(text string) bool {
	for _, r := range text {
		if r >= 0xAC00 && r <= 0xD7A3 {
			return true
		}
	}
	return false
}

// searchMorphemeTerm is a morpheme's word as a match asks it.
func searchMorphemeTerm(morpheme string) string {
	return `"` + string(searchMorphemeMark) + morpheme + `"`
}
