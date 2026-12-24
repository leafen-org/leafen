package searchengine

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// A phrase of words of Hangul found in a run of them (PhraseInRun) is found by
// its pairs, which say nothing of where a word of the text begins or ends: a
// phrase is what it means, read by its morphemes, so "사과나무 심" finds no
// "사과나무 심기에", whose 심 is a verb's stem with its ending, nor "무 심기"
// "사과나무 심기". So what the pairs find is read here for the phrase standing
// in it with no word cut at either end: between two morphemes, and not after
// the stem of a verb or an adjective where more than particles follow. A noun
// before whatever it is joined to stands: 산책 in "산책했다", 사과 in "사과밭".

// wholeRead is how many entries one search reads further for where a phrase
// stands in them, past the start its ranking reads (RankTextMost), and
// wholeTextMost how much of each, in characters; the ones after, and a text
// past that, stay found, as the pairs found them. wholeRowsMost is how many
// of its matches such a search reads at most: one whose phrase most of them
// cut stops there, saying so (ErrCut), not reading on through a large
// index's every match.
const (
	wholeRead     = 50
	wholeTextMost = 1 << 16
	wholeRowsMost = 4 * RelevantWindow
)

// runPhrases are a query's phrases found in a run of Hangul, each its words
// joined; none for a query that asks no such phrase of two words or more.
func runPhrases(query Query) [][]rune {
	if query.PhraseRule != PhraseInRun {
		return nil
	}
	var phrases [][]rune
	for _, phrase := range query.Phrases {
		words := Words(Fold(phrase))
		if len(words) < 2 {
			continue
		}
		if joined, ok := PhraseWord(words, query.PhraseRule); ok {
			phrases = append(phrases, []rune(joined))
		}
	}
	return phrases
}

// standsWhole says whether a phrase stands in a folded text with no word cut
// at either end.
func standsWhole(text string, phrase []rune) bool {
	for line := range strings.SplitSeq(text, "\n") {
		// The line's runs of Hangul as an index pairs them (LineGrams): words
		// with nothing but spaces between them.
		var run []rune
		var words []KoreanWordAt
		ends := func() bool {
			found := runStandsWhole(run, words, phrase)
			run, words = run[:0], words[:0]
			return found
		}
		runes := []rune(line)
		last := 0
		for _, word := range KoreanWordsIn(runes) {
			if len(run) > 0 && strings.IndexFunc(string(runes[last:word.Start]), func(r rune) bool { return !LineSpace(r) }) >= 0 && ends() {
				return true
			}
			words = append(words, KoreanWordAt{len(run), len(run) + word.End - word.Start})
			run, last = append(run, runes[word.Start:word.End]...), word.End
		}
		if ends() {
			return true
		}
	}
	return false
}

func runStandsWhole(run []rune, words []KoreanWordAt, phrase []rune) bool {
	text, wanted := string(run), string(phrase)
	var follow followingParticles
	for from, at := 0, 0; ; {
		next := strings.Index(text[from:], wanted)
		if next < 0 {
			return false
		}
		at += utf8.RuneCountInString(text[from : from+next])
		if startsWhole(run, words, at) && endsWhole(run, words, at+len(phrase), &follow) {
			return true
		}
		_, size := utf8.DecodeRuneInString(text[from+next:])
		from, at = from+next+size, at+1
	}
}

// wordOver is the word of a run a place is within, not at its ends: the
// words are in the run's order, so it is found by halves.
func wordOver(words []KoreanWordAt, at int) (KoreanWordAt, bool) {
	next := sort.Search(len(words), func(index int) bool { return words[index].End > at })
	if next < len(words) && words[next].Start < at {
		return words[next], true
	}
	return KoreanWordAt{}, false
}

// spansAround are the spans of a word of a run (KoreanSpans) that may hold a
// place within it or end there, at the run's places: of a word longer than
// one read whole (koreanWordRunes), those of the pieces it is read in that
// hold the place and the character before it — not every piece of it, for
// every place a phrase stands in it.
func spansAround(run []rune, word KoreanWordAt, at int) []KoreanSpan {
	text := run[word.Start:word.End]
	from, to := 0, len(text)
	if len(text) > koreanWordRunes {
		within := at - word.Start
		from, to = (within-1)/koreanWordRunes*koreanWordRunes, min(len(text), (within/koreanWordRunes+1)*koreanWordRunes)
	}
	var spans []KoreanSpan
	for start := from; start < to; start += koreanWordRunes {
		for _, span := range KoreanSpans(string(text[start:min(start+koreanWordRunes, to)])) {
			span.Start, span.End = word.Start+start+span.Start, word.Start+start+span.End
			spans = append(spans, span)
		}
	}
	return spans
}

func startsWhole(run []rune, words []KoreanWordAt, at int) bool {
	word, within := wordOver(words, at)
	if !within {
		return true
	}
	for _, span := range spansAround(run, word, at) {
		if span.Start < at && at < span.End {
			return false
		}
	}
	return true
}

func endsWhole(run []rune, words []KoreanWordAt, at int, follow *followingParticles) bool {
	word, within := wordOver(words, at)
	if !within {
		return true
	}
	for _, span := range spansAround(run, word, at) {
		if span.Start < at && at < span.End || span.End == at && span.Stem && !follow.alone(run, word, at) {
			return false
		}
	}
	return true
}

// followingParticles is, for the last word of a run a phrase ended within,
// whether particles alone follow each place of it to its end: read once for
// the word, whichever of its places the phrase ends at.
type followingParticles struct {
	word KoreanWordAt
	read []bool
}

func (follow *followingParticles) alone(run []rune, word KoreanWordAt, at int) bool {
	if follow.read == nil || follow.word != word {
		follow.word, follow.read = word, particlesAlone(run[word.Start:word.End])
	}
	return follow.read[at-word.Start]
}

// koreanParticles are the particles (조사) written after a noun, the longest
// of one start first.
var koreanParticles = []string{
	"에서부터", "으로부터", "으로서", "으로써", "에서는", "에서도", "이라도", "이라는", "이라고", "까지", "마저", "만큼", "밖에", "보다", "부터", "에게", "에는", "에도", "에서", "으로", "이나", "이란", "이랑", "조차", "처럼", "하고", "한테", "께서", "라도", "라는", "라고", "로서", "로써", "은커녕", "는커녕", "마다", "대로",
	"가", "과", "나", "는", "도", "랑", "로", "를", "만", "와", "을", "은", "의", "이", "에", "께", "야", "아",
}

// particleRunes are koreanParticles, as their characters.
var particleRunes = func() [][]rune {
	all := make([][]rune, len(koreanParticles))
	for at, particle := range koreanParticles {
		all[at] = []rune(particle)
	}
	return all
}()

// particlesAlone says of each place of a text whether particles alone
// follow it to the text's end, its end among them. Some particles read as
// two as well ("이나" is "이" and "나"), so the text is read from its end,
// each place once, by what is known of the places after it: the ways of
// reading a run of particles aren't tried one by one.
func particlesAlone(text []rune) []bool {
	alone := make([]bool, len(text)+1)
	alone[len(text)] = true
	for at := len(text) - 1; at >= 0; at-- {
		for _, particle := range particleRunes {
			if end := at + len(particle); end <= len(text) && alone[end] && slices.Equal(text[at:end], particle) {
				alone[at] = true
				break
			}
		}
	}
	return alone
}
