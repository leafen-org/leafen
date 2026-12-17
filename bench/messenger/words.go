package main

import (
	"math/rand/v2"
	"strings"
)

// vocabularySize is how many words the synthetic messages draw from.
const vocabularySize = 30000

// vocabulary is the synthetic words, the most used first: made-up Latin
// words and, one in five, made-up Hangul words, the same for every run so
// measure finds what make wrote. Messages draw them by Zipf's law, as people's
// words fall, so a search for a word of a given rank meets about as many
// messages as one for a real word of that rank would.
func vocabulary() []string {
	random := rand.New(rand.NewPCG(7, 11))
	onsets := []string{"b", "c", "d", "f", "g", "h", "j", "k", "l", "m", "n", "p", "r", "s", "t", "v", "w", "z", "br", "st", "tr", "pl"}
	vowels := []string{"a", "e", "i", "o", "u", "ai", "ou", "ea"}
	codas := []string{"", "", "", "n", "r", "s", "t", "l", "m", "k"}
	seen := map[string]bool{}
	words := make([]string, 0, vocabularySize)
	for len(words) < vocabularySize {
		var word strings.Builder
		if random.IntN(5) == 0 {
			for range 2 + random.IntN(2) {
				word.WriteRune(rune(0xAC00 + (random.IntN(19)*21+random.IntN(21))*28 + random.IntN(28)))
			}
		} else {
			for range 1 + random.IntN(3) {
				word.WriteString(onsets[random.IntN(len(onsets))])
				word.WriteString(vowels[random.IntN(len(vowels))])
				word.WriteString(codas[random.IntN(len(codas))])
			}
		}
		if text := word.String(); !seen[text] && len([]rune(text)) > 1 {
			seen[text] = true
			words = append(words, text)
		}
	}
	return words
}

// sentence is a message's text: about a dozen words, drawn by rank.
type sentences struct {
	words  []string
	zipf   *rand.Zipf
	random *rand.Rand
}

func newSentences(random *rand.Rand) *sentences {
	words := vocabulary()
	return &sentences{words: words, random: random, zipf: rand.NewZipf(random, 1.07, 2, uint64(len(words)-1))}
}

func (s *sentences) next() string {
	count := 1 + int(s.random.ExpFloat64()*11)
	if count > 60 {
		count = 60
	}
	var text strings.Builder
	for i := range count {
		if i > 0 {
			text.WriteByte(' ')
		}
		text.WriteString(s.words[s.zipf.Uint64()])
	}
	return text.String()
}
