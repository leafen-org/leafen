package searchengine

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Fold is text as search compares it — the documents' search across a
// workspace and for an agent, a database view's search and its filters'
// "contains" alike (FoldLetters) — its letters composed again. An index
// holds its text folded, and a search folds its words the same way.
func Fold(value string) string {
	for index := 0; index < len(value); index++ {
		if value[index] >= utf8.RuneSelf {
			return norm.NFC.String(FoldLetters(value))
		}
	}
	return strings.ToLower(value)
}

// FoldLetters is text as search compares it, either side, before its
// letters are composed again (the documents' screen folds the same way,
// foldSearchLetters in shared-web/src/searchFold.ts): in its compatibility form
// ("ｃａｆｅ" is "cafe", "ﬁle" "file", "ﾘｽﾃｨﾝｸﾞ" "リスティング"), lower case,
// the final sigma as σ and ß as ss, without its diacritic marks in any
// script — accents, the Cyrillic breve ("иод" finds "йод"), Greek tonos,
// Hebrew points, Arabic vowel marks and hamza ("اسعار" finds "أسعار"), the
// Devanagari virama and nukta, Thai tone marks — but the kana voicing marks
// ("かくせい" doesn't find "がくせい"), with the Latin letters that carry a
// stroke as their letter (ł l, đ d, ø o, ħ h, ŧ t, ı i), those written as two
// as their two (æ ae, œ oe, þ th, ð d), and the Arabic letters written alike
// as one (ى and ی as ي, ة as ه, ک as ك, the tatweel left out): "strasse"
// finds "Straße", "lodz" "Łódź", "دبى" "دبي". It folds the same everywhere,
// so full-width letters a Japanese input method writes and Arabic typed
// without its marks find what they name. Left decomposed, a Hangul syllable
// finds the syllables it begins, as a view's search does ("해" finds "행").
func FoldLetters(value string) string {
	decomposed := strings.ToLower(norm.NFKD.String(value))
	var out strings.Builder
	out.Grow(len(decomposed))
	for _, r := range decomposed {
		if folded, ok := foldedLetters[r]; ok {
			out.WriteString(folded)
		} else if !droppedMark(r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// droppedMark is a diacritic mark search leaves out: a nonspacing mark of
// the Diacritic property, but the kana voicing marks; and the Hebrew and
// Arabic marks that property leaves out — Hebrew points, the hamza and madda
// an alef, waw or yeh carries ("أ" decomposed is "ا" and a hamza above), the
// dagger alef and the Quran's marks.
func droppedMark(r rune) bool {
	if r < 0x300 || r == 0x3099 || r == 0x309A || !unicode.Is(unicode.Mn, r) {
		return false
	}
	return unicode.Is(unicode.Diacritic, r) || r >= 0x0591 && r <= 0x05C7 || r >= 0x0610 && r <= 0x061A ||
		r >= 0x064B && r <= 0x065F || r == 0x0670 || r >= 0x06D6 && r <= 0x06ED || r >= 0x08D3 && r <= 0x08FF
}

// foldedLetters are the lower-case letters no decomposition takes apart, as
// search reads them, and the Arabic letters written alike, as search engines
// read Arabic and Persian (Lucene's normalizers).
var foldedLetters = map[rune]string{
	'ß': "ss", 'ς': "σ", 'æ': "ae", 'œ': "oe", 'þ': "th", 'ð': "d",
	'đ': "d", 'ħ': "h", 'ı': "i", 'ł': "l", 'ø': "o", 'ŧ': "t",
	'\u0649': "\u064a", '\u06cc': "\u064a", '\u0629': "\u0647", '\u06a9': "\u0643", '\u0640': "",
}
