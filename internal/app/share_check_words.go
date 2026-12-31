//go:build !leafen_noapps

package app

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/bringin"
)

// Every text of a shared file goes with the part's words, each after where it
// is, for whoever reviews it to read them all in one place. A line that begins
// with where it is is the report's own: a text's lines after its first begin with
// shareWordsOn, so that no text says something as the report. Beside that, what
// reads as someone's, what isn't seen and where an address leads are listed one
// by one.

const (
	// shareBulkRunes is a text longer than anyone reads through, and shareUnbroken letters with no space among them.
	shareBulkRunes = 60000
	shareUnbroken  = 1500
	shareWordsOn   = "  | "
	// shareReadMost is what of a file is read through: among more, a line meant to be missed is.
	// A text counts as shareTextLeast letters at the least, for where it is has to be read too.
	shareReadMost  = 300000
	shareTextLeast = 20
)

// reads counts what whoever reviews the file has to read of it, over all its parts.
func (looks *shareLook) reads(where, text string) {
	before := looks.read
	looks.read += max(utf8.RuneCountInString(text), shareTextLeast)
	if before <= shareReadMost && looks.read > shareReadMost {
		looks.found(shareFoundUnlisted, where, fmt.Sprintf("over %d letters to read in all, more than anyone reads through", shareReadMost))
	}
}

// shareLineBreak is whatever ends a line, in one reader or another.
var shareLineBreak = regexp.MustCompile(`\r\n|[\n\r\v\f\x{85}\x{2028}\x{2029}]`)

// onOneLine is where something is, which a file may have named over several lines.
func onOneLine(where string) string { return shareLineBreak.ReplaceAllString(where, " ") }

// allWords writes the words read since the last time, as one file.
func (looks *shareLook) allWords() error {
	said := looks.said.String()
	looks.said.Reset()
	if said == "" {
		return nil
	}
	path, err := looks.takeOut("words", ".txt", []byte(said))
	if err != nil {
		return err
	}
	looks.list(shareListed{What: shareListedWords, Where: "all", Path: path, Count: utf8.RuneCountInString(said)})
	return nil
}

var (
	shareMailPattern   = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}`)
	shareMadeUpPattern = regexp.MustCompile(`(?i)(?:@|\.)(?:example\.(?:com|org|net)|example|test|invalid|localhost)$`)
	// A number with a country's sign, a Korean one, a resident's number, an account's in three groups or more, and a card's.
	sharePhonePattern   = regexp.MustCompile(`\+\d{1,3}[ .-]?\(?\d{1,4}\)?(?:[ .-]?\d{2,4}){2,4}\b|\b0(?:1[016789]|2|[3-6]\d|70)[ .-]?\d{3,4}[ .-]?\d{4}\b`)
	shareNumberPattern  = regexp.MustCompile(`\b\d{2,6}(?:-\d{2,7}){2,3}\b|\b\d{6}-[1-4]\d{6}\b|\b\d{4}(?:[ -]?\d{4}){3}\b`)
	shareDatePattern    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:-\d+)?$`)
	shareSchemePattern  = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	sharePlainAddress   = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s"'<>)\]]+`)
	shareAddressInWords = regexp.MustCompile(`(?i)\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}\b`)
)

// words reads a text as whoever opens it would, and as whoever shared it may not have meant to.
func (looks *shareLook) words(where, text string) {
	for _, address := range sharePlainAddress.FindAllString(text, -1) {
		looks.link(where, address, address)
	}
	looks.says(where, text)
}

// says is words but for the addresses among them, for a field that is one.
func (looks *shareLook) says(where, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	looks.reads(where, text)
	fmt.Fprintf(&looks.said, "[%s] %s\n", onOneLine(where), shareLineBreak.ReplaceAllString(text, "\n"+shareWordsOn))
	looks.letters(where, text)
	for _, mail := range shareMailPattern.FindAllString(text, -1) {
		said := mail
		if shareMadeUpPattern.MatchString(mail) {
			said += " (a name kept for examples)"
		}
		looks.list(shareListed{What: shareListedPerson, Where: where, Text: said})
	}
	phones := sharePhonePattern.FindAllStringIndex(text, -1)
	for _, pattern := range []*regexp.Regexp{sharePhonePattern, shareNumberPattern} {
		for _, at := range pattern.FindAllStringIndex(text, -1) {
			// A phone's reads as an account's too: it is told once.
			if pattern == shareNumberPattern && slices.ContainsFunc(phones, func(phone []int) bool { return at[0] < phone[1] && phone[0] < at[1] }) {
				continue
			}
			if number := text[at[0]:at[1]]; standsAlone(text, at) && !shareDatePattern.MatchString(number) && isSomeonesNumber(number) {
				looks.list(shareListed{What: shareListedPerson, Where: where, Text: number})
			}
		}
	}
	if runes := utf8.RuneCountInString(text); runes > shareBulkRunes {
		looks.list(shareListed{What: shareListedUnseen, Where: where, Text: "a text longer than anyone reads through", Count: runes})
	} else if longest := longestWord(text); longest > shareUnbroken {
		looks.list(shareListed{What: shareListedUnseen, Where: where, Text: "letters with no space among them", Count: longest})
	}
}

// letters lists the letters of a text no one sees: every kind there is of them, and how many.
func (looks *shareLook) letters(where, text string) {
	if said, count := unseenLetters(text); count > 0 {
		looks.list(shareListed{What: shareListedUnseen, Where: where, Text: said, Count: count})
	}
}

// link lists an address by where it stands and the words shown there: whether
// those read as another address than where it leads.
func (looks *shareLook) link(where, address, shown string) {
	address = strings.TrimSpace(address)
	// One that begins with a slash, or a mark of the page's own, stays on this server; a host
	// written alone is gone to as an https address.
	if address == "" || partName.MatchString(address) || !bringin.Outside(address) && strings.ContainsAny(address[:1], "/#?") {
		return
	}
	thing := shareListed{What: shareListedLink, Where: where, Address: address, Text: shown}
	if !shareSchemePattern.MatchString(address) && !bringin.Outside(address) {
		address = "https://" + address
	}
	at, err := url.Parse(address)
	host := ""
	if err == nil {
		host = strings.ToLower(at.Hostname())
	}
	plain := !strings.HasPrefix(host, "xn--") && !strings.Contains(host, ".xn--") && !strings.ContainsFunc(host, func(letter rune) bool { return letter > 127 })
	thing.Differs = err != nil || !plain || at.User != nil
	for _, said := range shareAddressInWords.FindAllString(strings.ToLower(shown), -1) {
		if host != "" && host != said && !strings.HasSuffix(host, "."+said) && !strings.HasSuffix(said, "."+host) {
			thing.Differs = true
		}
		break
	}
	looks.list(thing)
}

// standsAlone says a number isn't a stretch of a longer name, as of an ID.
func standsAlone(text string, at []int) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:at[0]])
	after, _ := utf8.DecodeRuneInString(text[at[1]:])
	joins := func(letter rune) bool {
		return letter == '-' || letter == '_' || letter < 128 && (unicode.IsLetter(letter) || unicode.IsDigit(letter))
	}
	return !joins(before) && !joins(after)
}

// isSomeonesNumber says whether it has as many digits as one of these does, a
// card's by the digit it ends in.
func isSomeonesNumber(number string) bool {
	digits := []int{}
	for _, letter := range number {
		if letter >= '0' && letter <= '9' {
			digits = append(digits, int(letter-'0'))
		}
	}
	if len(digits) == 16 {
		sum := 0
		for at, digit := range digits {
			if at%2 == 0 {
				if digit *= 2; digit > 9 {
					digit -= 9
				}
			}
			sum += digit
		}
		return sum%10 == 0
	}
	return len(digits) >= 9
}

// longestWord is of what is written with spaces; Chinese, Japanese and Thai aren't.
func longestWord(text string) int {
	longest, run := 0, 0
	for _, letter := range text {
		if letter > 127 || letter == ' ' || letter == '\n' || letter == '\t' {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

// unseenLetters names the kinds of letters no one sees in a text and counts
// them. A joiner or a direction's mark by itself stands in many languages' words
// and in emoji: three together are something written in them.
func unseenLetters(text string) (string, int) {
	kinds, count, run := []string{}, 0, []rune{}
	note := func(letters ...rune) {
		for _, letter := range letters {
			if name := fmt.Sprintf("U+%04X", letter); !strings.Contains(strings.Join(kinds, " "), name) {
				kinds = append(kinds, name)
			}
		}
		count += len(letters)
	}
	end := func() {
		if len(run) >= 3 {
			note(run...)
		}
		run = run[:0]
	}
	for at, letter := range text {
		switch {
		case letter == 0x200C, letter == 0x200D, letter == 0x200E, letter == 0x200F, letter == 0x00AD, letter == 0x034F:
			run = append(run, letter)
			continue
		case letter == 0x200B, letter >= 0x202A && letter <= 0x202E, letter >= 0x2060 && letter <= 0x2069,
			letter == 0x3164, letter == 0x115F, letter == 0x1160, letter == 0xFFA0, letter == 0xFEFF && at > 0, letter == 0x180E:
			note(letter)
		case letter >= 0xE0000 && letter <= 0xE007F && !strings.Contains(text[max(0, at-40):at], "\U0001F3F4"):
			// A flag of a part of a country is written with these after a black one.
			note(letter)
		}
		end()
	}
	end()
	return strings.Join(kinds, " "), count
}
