package app

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// peopleNameOrder orders people's names as a reader of a language reads a
// list of them, the order a people table in the app sorts by on the
// reader's screen (sortWorkspaceMembers: the language's collation, a
// letter's case and accents aside, numbers by their value) — so a list too
// long to sort on the screen comes from the server in the order a short one
// sorts in there. Unicode's collation gives the order within a script; a
// language also puts its own scripts ahead of the others (Korean its Hangul
// and Hanja before Latin, Russian its Cyrillic), which the collator here
// doesn't, so a name's first letter places it among those groups first.
type peopleNameOrder struct {
	tag      language.Tag
	collator *collate.Collator
	buffer   collate.Buffer
	lead     map[string]int
	// rest is the place of the scripts the language doesn't lead with.
	rest int
}

// peopleNameLeadScripts are the scripts each language the app's screens
// speak puts ahead of the root order, in that order; a group of scripts
// joined by "+" is one place, ordered within by the language's collation
// (Korean reads Hanja by their Hangul sound among Hangul). A language not
// listed keeps the root order: Latin, Greek, Cyrillic … Hangul, Kana, Han.
var peopleNameLeadScripts = map[string][]string{
	"am": {"Ethi"}, "ar": {"Arab"}, "az": {"Latn", "Cyrl"}, "bg": {"Cyrl"},
	"bn": {"Beng", "Deva", "Guru", "Gujr", "Orya", "Taml", "Telu", "Knda", "Mlym", "Sinh"},
	"el": {"Grek"}, "fa": {"Arab"},
	"gu": {"Gujr", "Deva", "Beng", "Guru", "Orya", "Taml", "Telu", "Knda", "Mlym", "Sinh"},
	"he": {"Hebr"},
	"hi": {"Deva", "Beng", "Guru", "Gujr", "Orya", "Taml", "Telu", "Knda", "Mlym", "Sinh"},
	"hr": {"Latn", "Cyrl"}, "ja": {"Latn", "Kana", "Hani"}, "kk": {"Cyrl"}, "km": {"Khmr"},
	"kn": {"Knda", "Deva", "Beng", "Guru", "Gujr", "Orya", "Taml", "Telu", "Mlym", "Sinh"},
	"ko": {"Hang+Hani"},
	"ml": {"Mlym", "Latn", "Deva", "Arab", "Taml", "Knda", "Telu", "Beng", "Guru", "Gujr", "Orya", "Sinh"},
	"mr": {"Deva", "Beng", "Guru", "Gujr", "Orya", "Taml", "Telu", "Knda", "Mlym", "Sinh"},
	"my": {"Mymr"}, "ne": {"Deva"},
	"pa": {"Guru", "Deva", "Beng", "Gujr", "Orya", "Taml", "Telu", "Knda", "Mlym", "Sinh", "Arab"},
	"ru": {"Cyrl"},
	"si": {"Sinh", "Deva", "Beng", "Guru", "Gujr", "Orya", "Taml", "Telu", "Knda", "Mlym"},
	"sr": {"Cyrl"},
	"ta": {"Taml", "Deva", "Beng", "Guru", "Gujr", "Orya", "Telu", "Knda", "Mlym", "Sinh"},
	"te": {"Telu", "Deva", "Beng", "Guru", "Gujr", "Orya", "Taml", "Knda", "Mlym", "Sinh"},
	"th": {"Thai"}, "uk": {"Cyrl"}, "ur": {"Arab"}, "zh": {"Hani"},
}

// peopleNameScripts names the scripts a lead list may hold.
var peopleNameScripts = []struct {
	code  string
	table *unicode.RangeTable
}{
	{"Latn", unicode.Latin}, {"Grek", unicode.Greek}, {"Cyrl", unicode.Cyrillic},
	{"Geor", unicode.Georgian}, {"Armn", unicode.Armenian}, {"Hebr", unicode.Hebrew},
	{"Arab", unicode.Arabic}, {"Ethi", unicode.Ethiopic}, {"Deva", unicode.Devanagari},
	{"Beng", unicode.Bengali}, {"Guru", unicode.Gurmukhi}, {"Gujr", unicode.Gujarati},
	{"Orya", unicode.Oriya}, {"Taml", unicode.Tamil}, {"Telu", unicode.Telugu},
	{"Knda", unicode.Kannada}, {"Mlym", unicode.Malayalam}, {"Sinh", unicode.Sinhala},
	{"Thai", unicode.Thai}, {"Laoo", unicode.Lao}, {"Mymr", unicode.Myanmar},
	{"Khmr", unicode.Khmer}, {"Mong", unicode.Mongolian}, {"Hang", unicode.Hangul},
	{"Kana", unicode.Hiragana}, {"Kana", unicode.Katakana}, {"Hani", unicode.Han},
}

// newPeopleNameOrder is the order for a reader of locale (a language tag
// such as "ko" or "pt-BR"; empty or unknown reads Unicode's root order).
func newPeopleNameOrder(locale string) *peopleNameOrder {
	tag, err := language.Parse(strings.TrimSpace(locale))
	if err != nil {
		tag = language.Und
	}
	base, _ := tag.Base()
	groups := peopleNameLeadScripts[base.String()]
	lead := map[string]int{}
	for place, group := range groups {
		for _, script := range strings.Split(group, "+") {
			lead[script] = place
		}
	}
	return &peopleNameOrder{
		tag:      tag,
		collator: collate.New(tag, collate.Loose, collate.Numeric),
		lead:     lead,
		rest:     len(groups),
	}
}

// peopleNameKey is where a name stands: its place among the reader's
// script groups, then its collation key.
type peopleNameKey struct {
	group int
	key   []byte
}

// key places name. A name in a script the language leads with stands in
// that script's place, one in another script or none after those, in
// Unicode's order; one that starts with no letter (a digit, a sign) stands
// before every script, as a collation puts them.
func (order *peopleNameOrder) key(name string) peopleNameKey {
	first, _ := utf8.DecodeRuneInString(name)
	group := order.place(first)
	order.buffer.Reset()
	return peopleNameKey{group: group, key: append([]byte(nil), order.collator.KeyFromString(&order.buffer, name)...)}
}

// place is where a character's script stands for the reader: its place among
// those the language leads with, rest for another's, and -1 for a character of
// none of them that is no letter.
func (order *peopleNameOrder) place(character rune) int {
	for _, script := range peopleNameScripts {
		if unicode.Is(script.table, character) {
			if place, ok := order.lead[script.code]; ok {
				return place
			}
			return order.rest
		}
	}
	if unicode.IsLetter(character) {
		return order.rest
	}
	return -1
}

// comparePeopleNameKeys orders two places, -1, 0 or 1.
func comparePeopleNameKeys(left, right peopleNameKey) int {
	switch {
	case left.group < right.group:
		return -1
	case left.group > right.group:
		return 1
	}
	return bytes.Compare(left.key, right.key)
}
