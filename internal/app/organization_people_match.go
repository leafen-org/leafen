package app

import (
	"strings"
	"unicode/utf8"
)

// A person is found by what is typed held in their name, or in an address
// of theirs that is proven (a member by the start or the middle of their
// address, by the middle of a word of their name, in any case). Either side is read as search
// reads it (foldSearchText): "nguyen" finds "Nguyễn Văn An", "elodie"
// "Élodie", "aero" "Ærø", and "Élodie" typed as it is written finds her too,
// where the database's lower() leaves "É" as it is and found no one. A name
// also holds a query ending in a Hangul syllable being typed letter by letter
// (hangulTypingHolds).

// peopleSearchWide is a GLOB the text holding a letter past ASCII matches:
// such a name or address may fold to what is typed though the database's
// lower() can't tell, so the read takes it and the match is left to
// organizationPersonHolds.
const peopleSearchWide = "*[^\x01-\x7f]*"

// peopleSearchTyped is a query as a person's name and addresses are compared
// with it (foldSearchText), and as the read looks for it in the text of
// ASCII alone, which folds as lower() lowers it.
func peopleSearchTyped(query string) string {
	return foldSearchText(strings.TrimSpace(query))
}

// organizationPersonHolds reports whether a person read for a search answers
// what was typed: their name holds it, or one of their proven addresses.
func organizationPersonHolds(person storedOrganizationPerson, query string) bool {
	if personNameHolds(person.DisplayName, query) {
		return true
	}
	for _, address := range strings.Split(person.ProvenEmails, "\n") {
		if address = strings.TrimSpace(address); address != "" && strings.Contains(foldSearchText(address), peopleSearchTyped(query)) {
			return true
		}
	}
	return false
}

// personNameHolds reports whether a person's name holds what was typed, as
// search reads either (foldSearchText), or ends in a Hangul syllable being
// typed (hangulTypingHolds).
func personNameHolds(name, query string) bool {
	typed := peopleSearchTyped(query)
	if typed == "" {
		return true
	}
	folded := foldSearchText(name)
	return strings.Contains(folded, typed) || hangulTypingHolds(folded, strings.TrimSpace(query))
}

// hangulLeads are the lone consonants an input method shows while a syllable
// is begun, in the order of the syllables' first letters.
const hangulLeads = "ㄱㄲㄴㄷㄸㄹㅁㅂㅃㅅㅆㅇㅈㅉㅊㅋㅌㅍㅎ"

// hangulTypingHolds reports whether a name (as search folds it) holds a
// query ending in a Hangul syllable being typed, so people are found letter
// by letter ("ㅇ" finds a name holding "음"):
// a lone consonant stands for itself and every syllable it begins, a
// syllable with no last letter for itself with any; what comes before it is
// read as search folds it. Another query holds nowhere by this.
func hangulTypingHolds(name, query string) bool {
	runes := []rune(strings.ToLower(query))
	if len(runes) == 0 {
		return false
	}
	last := runes[len(runes)-1]
	var low, high rune
	if lead := strings.IndexRune(hangulLeads, last); lead >= 0 {
		low = rune(0xac00 + utf8.RuneCountInString(hangulLeads[:lead])*588)
		high = low + 587
	} else if last >= 0xac00 && last <= 0xd7a3 && (last-0xac00)%28 == 0 {
		low, high = last, last+27
	} else {
		return false
	}
	head := []rune(foldSearchText(string(runes[:len(runes)-1])))
	letters := []rune(name)
	for start := 0; start+len(head) < len(letters); start++ {
		if string(letters[start:start+len(head)]) != string(head) {
			continue
		}
		if next := letters[start+len(head)]; next == last || (next >= low && next <= high) {
			return true
		}
	}
	return false
}
