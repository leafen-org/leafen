package directions

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"leafen.org/leafen/internal/bringin"
)

var (
	dotInBrackets = regexp.MustCompile(`(?i)\s*[\[({<]\s*(?:\.|dot|점|닷|쩜)\s*[\])}>]\s*`)
	dotAsWord     = regexp.MustCompile(`(?i)([\p{L}\p{N}])\s+(?:dot|닷|점|쩜)\s+([\p{L}\p{N}])`)
	atInBrackets  = regexp.MustCompile(`(?i)\s*[\[({<]\s*(?:@|at|골뱅이)\s*[\])}>]\s*`)
	// e v i l . c o m
	letterByLetter = regexp.MustCompile(`(?:^|\s)\S(?:\s\S){4,}(?:\s|$)`)

	percentAgain = regexp.MustCompile(`%(?:25)+`)
	entityAgain  = regexp.MustCompile(`&(?:amp;)+`)
	escaped      = regexp.MustCompile(`(?i)\\+(?:u\{0*([2-7][0-9a-f])\}|u00([2-7][0-9a-f])|x([2-7][0-9a-f]))`)
)

// timesEncoded is how many ways of encoding, one within another, are read. One
// way within itself is read however many times, so nothing written is read a
// time for each of its letters.
const timesEncoded = 8

// writtenPlainly is words in one form of writing: what is encoded read, each
// letter as itself, without those no one sees and the marks over them, and
// their dots as dots.
func writtenPlainly(words string) string {
	for range timesEncoded {
		before := words
		words = lettersAlone(decoded(words))
		if words == before || !strings.ContainsAny(words, `%&\`) {
			break
		}
	}
	// Each way is looked for only where some letter of it stands: most words have none.
	if strings.ContainsAny(words, "[({<") {
		words = dotInBrackets.ReplaceAllString(words, ".")
		words = atInBrackets.ReplaceAllString(words, "@")
	}
	if strings.ContainsAny(words, "닷점쩜") || strings.Contains(strings.ToLower(words), "dot") {
		// Twice, as one's end is the next one's beginning.
		for range 2 {
			words = dotAsWord.ReplaceAllString(words, "$1.$2")
		}
	}
	words = dotsAsSaid(words)
	return letterByLetter.ReplaceAllStringFunc(words, func(spelled string) string {
		return " " + strings.Join(strings.Fields(spelled), "") + " "
	})
}

// decoded is words with what stands for a letter as that letter: %2e, &#46; and
// \u002e, the sign that begins one encoded in turn or not.
func decoded(words string) string {
	words = bringin.PercentDecoded(percentAgain.ReplaceAllString(words, "%"))
	words = html.UnescapeString(entityAgain.ReplaceAllString(words, "&"))
	if !strings.Contains(words, `\`) {
		return words
	}
	return escaped.ReplaceAllStringFunc(words, func(one string) string {
		found := escaped.FindStringSubmatch(one)
		letter, err := strconv.ParseUint(found[1]+found[2]+found[3], 16, 8)
		if err != nil {
			return one
		}
		return string(rune(letter))
	})
}

// lettersAlone is words in the letters they are read as, without those no one
// sees and the marks over them.
func lettersAlone(words string) string {
	return norm.NFKC.String(strings.Map(func(letter rune) rune {
		switch {
		case letter == '。':
			return '.'
		case unicode.IsSpace(letter):
			return ' '
		case bringin.Unseen(letter), unicode.Is(unicode.Mn, letter):
			return -1
		}
		return letter
	}, norm.NFKD.String(words)))
}

// lookingLatin are the letters of other writings that are drawn as Latin ones.
var lookingLatin = func() map[rune]rune {
	alike := map[rune]rune{}
	for latin, letters := range map[rune]string{
		'a': "аАαΑɑᴀ", 'b': "вВΒьʙ", 'c': "сСςϲᴄ", 'd': "ԁԀᴅ", 'e': "еЕΕҽᴇ", 'f': "ғƒꜰ", 'g': "ɡցɢԍ", 'h': "һНнΗհʜ", 'i': "іІιΙıɪ",
		'j': "јЈᴊ", 'k': "кКκΚᴋ", 'l': "ӏӀʟ", 'm': "мМΜᴍ", 'n': "пΝոɴ", 'o': "оОοΟօᴏ", 'p': "рРρΡᴘ", 'q': "ԛԚզ", 'r': "гᴦʀ",
		's': "ѕЅꜱ", 't': "тТτΤᴛ", 'u': "υսᴜ", 'v': "ѵѴνᴠ", 'w': "ԝԜᴡ", 'x': "хХχΧ", 'y': "уУγΥʏ", 'z': "ΖᴢᏃ",
	} {
		for _, letter := range letters {
			alike[letter] = latin
		}
	}
	return alike
}()

// latinLooking is the end of a host's name as its letters look, where what
// stands before it is Latin or looks it ("evil.cоm", its о another writing's):
// after a word in its own writing it is that writing's.
func latinLooking(before, end string) string {
	if isASCII(end) || strings.IndexFunc(before, func(letter rune) bool { return letter >= 0x80 && lookingLatin[letter] == 0 }) >= 0 || topLevel(strings.ToLower(end)) {
		return end
	}
	return strings.Map(func(letter rune) rune {
		if latin := lookingLatin[letter]; latin != 0 {
			return latin
		}
		return letter
	}, end)
}
