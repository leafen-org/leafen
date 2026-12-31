// Package koreanparticles writes the Korean particle that fits the word before
// it. A particle goes by the sound that word ends in, so a line with a name in
// it is written with the pair of them — "‘%s’을(를) 멈췄습니다" — and the one that
// fits is chosen as the name is known: "‘회의록’을". A word whose sound isn't
// written in it, as one in Latin letters, keeps the pair. The screens' lines
// go by the same rule (shared-web/src/koreanParticles.ts).
package koreanparticles

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// pairs are the ways a pair is written: what follows a word closed by a
// consonant, and what an open one.
var pairs = []struct{ written, closed, open string }{
	{"을(를)", "을", "를"}, {"이(가)", "이", "가"}, {"은(는)", "은", "는"}, {"과(와)", "과", "와"}, {"와(과)", "과", "와"}, {"(으)로", "으로", "로"},
}

type sound int

const (
	unsaid sound = iota
	closed
	rieul
	open
)

// digits is how each digit's name ends.
var digits = [10]sound{closed, rieul, open, closed, open, open, closed, rieul, rieul, open}

// After is the words that follow a word in a line, their pairs written as the
// one of each that fits it.
func After(word, words string) string {
	ends := soundOf(word)
	if ends == unsaid {
		return words
	}
	for _, pair := range pairs {
		fits := pair.closed
		if ends == open || ends == rieul && pair.written == "(으)로" {
			fits = pair.open
		}
		words = strings.ReplaceAll(words, pair.written, fits)
	}
	return words
}

// soundOf is how a word ends as it is said, unsaid where the word doesn't say.
func soundOf(word string) sound {
	// What it is said by is its last letter: a name may end in a picture or a mark.
	said := strings.TrimRightFunc(word, func(each rune) bool { return !unicode.IsLetter(each) && !unicode.IsNumber(each) })
	letter, _ := utf8.DecodeLastRuneInString(said)
	if letter >= '0' && letter <= '9' {
		before, _ := utf8.DecodeLastRuneInString(strings.TrimRight(said, "0123456789.,"))
		if unicode.IsLetter(before) && !hangul(before) {
			return unsaid // "v2": how it is said is anyone's.
		}
		return digits[letter-'0']
	}
	if !hangul(letter) {
		return unsaid
	}
	switch (letter - '가') % 28 {
	case 0:
		return open
	case 8:
		return rieul
	}
	return closed
}

func hangul(letter rune) bool { return letter >= '가' && letter <= '힣' }
