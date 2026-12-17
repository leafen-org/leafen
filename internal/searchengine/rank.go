package searchengine

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// A relevant search ranks the newest matches a window at a time
// (RelevantWindow), not every entry holding its words: by BM25 within the
// window, its term frequency and length parts (k1 1.2, b 0.75) and each word
// weighed the same. Every entry in a window holds every word asked, so the
// whole index's rarity of a word — the part of BM25 that counts, for each
// word, every entry holding it, which grows with the index — would only
// weigh the words against each other; it is left out, and a relevant search
// costs what its window costs, whatever the index's size.
const (
	rankK1 = 1.2
	rankB  = 0.75
)

// RelevantWindow is how many of the newest matches a relevant search ranks
// at a time.
const RelevantWindow = 2000

// RankTextMost is how many bytes of a field's text ranking reads: a long
// text is weighed by its start, so a window of long texts ranks about as
// quickly as one of short ones.
const RankTextMost = 1 << 12

// Field is a found entry's text as ranking weighs it: folded (Fold), each
// time a search's word stands in it counting Weight.
type Field struct {
	Text   string
	Weight float64
}

// Ranking orders the entries a search found by how well they match its
// words and phrases, weighed one at a time as they are read (Add). A word
// counts where it stands as written — the start of a word, a word of a
// paired script anywhere in a run of it, a number's word whole — and a
// phrase where its words stand whole in that order, or where the word it is
// found as stands (PhraseRule); a word an entry holds only in another form
// a search finds it by (its stem, its morphemes) adds nothing, so the
// entries holding it as written come first.
type Ranking struct {
	words   []string
	phrases [][]string
	tokens  []string
	scores  []rankedEntry
}

type rankedEntry struct {
	frequencies []float64
	length      int
}

// NewRanking is the ranking of a query's words and phrases.
func NewRanking(query Query) *Ranking {
	ranking := &Ranking{}
	for _, typed := range query.Words {
		ranking.words = append(ranking.words, Words(Fold(typed))...)
	}
	for _, phrase := range query.Phrases {
		words := Words(Fold(phrase))
		if word, ok := PhraseWord(words, query.PhraseRule); ok {
			// A phrase found as a word counts where the word stands.
			ranking.words = append(ranking.words, word)
		} else if len(words) > 0 {
			ranking.phrases = append(ranking.phrases, words)
		}
	}
	return ranking
}

// Add weighs the next entry found, by its fields.
func (ranking *Ranking) Add(fields ...Field) {
	entry := rankedEntry{frequencies: make([]float64, len(ranking.words)+len(ranking.phrases))}
	for _, field := range fields {
		text := field.Text
		if len(text) > RankTextMost {
			text = cutText(text, RankTextMost)
		}
		ranking.tokens = appendWords(ranking.tokens[:0], text)
		entry.length += len(ranking.tokens)
		for index, word := range ranking.words {
			entry.frequencies[index] += field.Weight * float64(occurrences(word, text, ranking.tokens))
		}
		for index, phrase := range ranking.phrases {
			entry.frequencies[len(ranking.words)+index] += field.Weight * float64(phraseOccurrences(phrase, ranking.tokens))
		}
	}
	ranking.scores = append(ranking.scores, entry)
}

// Order is the entries added, by their place in turn, the best match first;
// equal ones keep the order they were added in.
func (ranking *Ranking) Order() []int {
	total := 0
	for _, entry := range ranking.scores {
		total += max(entry.length, 1)
	}
	average := float64(total) / float64(max(len(ranking.scores), 1))
	scores := make([]float64, len(ranking.scores))
	for index, entry := range ranking.scores {
		norm := rankK1 * (1 - rankB + rankB*float64(max(entry.length, 1))/average)
		for _, frequency := range entry.frequencies {
			if frequency > 0 {
				scores[index] += frequency * (rankK1 + 1) / (frequency + norm)
			}
		}
	}
	order := make([]int, len(scores))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(i, j int) bool {
		if math.Abs(scores[order[i]]-scores[order[j]]) > 1e-9 {
			return scores[order[i]] > scores[order[j]]
		}
		return false
	})
	return order
}

// occurrences is how often a folded word stands in a folded text as
// written, its words tokens: a number's word as a word whole, a word of
// Hangul anywhere in a run of Hangul joined across its spaces, a word of
// another paired script anywhere in the text, and any other word as the
// start of a word.
func occurrences(word, text string, tokens []string) int {
	count := 0
	switch {
	case NumberWord(word):
		for _, token := range tokens {
			if token == word {
				count++
			}
		}
	case HangulWord(word):
		for _, run := range HangulJoined(text) {
			count += strings.Count(run, word)
		}
	case PairedWord(word):
		count = strings.Count(text, word)
	default:
		for _, token := range tokens {
			if strings.HasPrefix(token, word) {
				count++
			}
		}
	}
	return count
}

// phraseOccurrences is how often a phrase's words stand whole, in order,
// among a text's words.
func phraseOccurrences(phrase, tokens []string) int {
	count := 0
	for start := 0; start+len(phrase) <= len(tokens); start++ {
		same := true
		for index, word := range phrase {
			if tokens[start+index] != word {
				same = false
				break
			}
		}
		if same {
			count++
		}
	}
	return count
}

// appendWords appends a text's words as Words reads them.
func appendWords(words []string, text string) []string {
	for word := range strings.FieldsFuncSeq(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	}) {
		words = append(words, word)
	}
	return words
}

// cutText is a text's first most bytes, cut where a character starts.
func cutText(text string, most int) string {
	for most > 0 && most < len(text) && text[most]&0xC0 == 0x80 {
		most--
	}
	return text[:most]
}
