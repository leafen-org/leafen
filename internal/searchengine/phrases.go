package searchengine

import "strings"

// A phrase in double quotes is its words whole, in that order, in every
// service's original — but its words of a script searched by pairs
// (PairedWord) are found otherwise by each: Korean joins its particles and
// endings to a word ("심기에" is 심기 and 에), and Chinese and Japanese
// write their words without spaces between them. Each service asks a phrase
// as its original finds one (Query.PhraseRule), and the index, its ranking
// and a service's own match read the rule here alike.

// PhraseRule is how a phrase whose words are of a script searched by pairs
// is found; a phrase of other words is its words whole, in that order, by
// every rule.
type PhraseRule int

const (
	// PhraseWhole is each word whole, in that order, as Notion finds a
	// phrase: "사과나무 심기" finds "사과나무 심기 안내서", not "사과나무
	// 심기에", and "사과나무" not "사과나무를".
	PhraseWhole PhraseRule = iota
	// PhraseOneWord is a phrase of one word found as the word itself (Term),
	// one of more words as PhraseWhole, as Slack finds them: "나무" finds
	// "사과나무를", "사과나무 심기" not "사과나무 심기에".
	PhraseOneWord
	// PhraseInRun is a phrase of words of Hangul found as one word of them
	// joined, anywhere in a run of Hangul as a word of Hangul is (Term), and a
	// phrase of one word of another paired script as that word, as Google
	// Drive finds what a phrase's words spell side by side, reading Korean by
	// its morphemes: "사과나무 심기" finds "사과나무 심기에", "나무 심기"
	// finds it too, and neither finds "사과나무를 심기에". Its words stand
	// whole at both ends (phrase_ends.go): "사과나무 심" finds neither.
	PhraseInRun
)

// PhraseWord is the word a rule finds a phrase's folded words as, where it
// finds them as a word: the words of Hangul joined, or the one word of a
// paired script. Otherwise the phrase is its words whole (PhraseTerm).
func PhraseWord(words []string, rule PhraseRule) (string, bool) {
	switch {
	case rule == PhraseWhole || len(words) == 0:
		return "", false
	case len(words) == 1 && PairedWord(words[0]):
		return words[0], true
	case rule == PhraseInRun:
		for _, word := range words {
			if !HangulWord(word) {
				return "", false
			}
		}
		return strings.Join(words, ""), true
	}
	return "", false
}

// PhraseWords are the words phrases are found as by a rule (PhraseWord),
// whose longer forms a search reads with its words' (ReadHeld).
func PhraseWords(phrases []string, rule PhraseRule) []string {
	words := []string{}
	for _, phrase := range phrases {
		if word, ok := PhraseWord(Words(Fold(phrase)), rule); ok {
			words = append(words, word)
		}
	}
	return words
}

// PhraseTerm is a phrase's match by a rule, and whether it is asked as a
// word is, of an index's grams too, or of the words as written alone; "" for
// a phrase of no words.
func (held Held) PhraseTerm(phrase string, rule PhraseRule) (term string, grams bool) {
	words := Words(Fold(phrase))
	if len(words) == 0 {
		return "", false
	}
	if word, ok := PhraseWord(words, rule); ok {
		return held.Term(word), true
	}
	return `"` + strings.Join(words, " ") + `"`, false
}
