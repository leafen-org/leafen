//go:build !leafen_noapps

package app

import (
	"regexp"
	"strings"
)

// A field that names something to the server is no place for words, but a file
// written by hand may have some there, and they may stand before a person or an
// agent once they are in: whether a text is a name is told by how it looks, and
// by which field it is in only how often a name is worth saying. A name no
// server makes up is said once, whatever it names — a block, a view, a column,
// one of its options, a button's step — for a sentence with nothing between its
// words looks like one.
var (
	shareNamePattern = regexp.MustCompile(`^[A-Za-z0-9_:-]{1,64}$`)
	shareTimePattern = regexp.MustCompile(`^\d{4}-\d\d-\d\d[T ]\d\d:\d\d(?::\d\d(?:\.\d{1,9})?)?(?:Z|[+-]\d\d:\d\d)?$`)
	shareNameWord    = regexp.MustCompile(`(?:^|[^A-Za-z0-9])[A-Za-z]{2,}(?:$|[^A-Za-z0-9])`)
	// shareMadeName is what a server makes an ID of at random or from other ones, alone or in a longer name.
	shareMadeName = regexp.MustCompile(`[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}|[0-9a-f]{16,64}`)
	// shareRecordID is a record's own: one in thirty has as many letters in a row, and is said as well.
	shareRecordID    = regexp.MustCompile(`^[a-z0-9]{15}$`)
	shareLettersOnly = regexp.MustCompile(`[a-z]{12}`)
	// sharePlace is where a thing stands among others: a number, and a few letters where one was put between two.
	sharePlace = regexp.MustCompile(`^(?:[a-z][0-9]{1,12})?[!-~]{0,6}$`)
)

// shareKindFields hold the name of a kind, a colour or an icon: few in a part,
// and whoever writes one may make one up. Each is said once.
var shareKindFields = map[string]bool{"type": true, "kind": true, "contentType": true, "color": true, "icon": true, "iconType": true, "font": true, "format": true, "scope": true}

// shareNaming says a field names something to the server.
func shareNaming(field string) bool {
	switch field {
	case "id", "position", "sha256", "createdAt", "updatedAt":
		return true
	}
	return shareKindFields[field] || strings.HasSuffix(field, "Id") || strings.HasSuffix(field, "Ids") || strings.HasSuffix(field, "ID")
}

// unspoken says a text is what the server makes a name of, or an emoji alone, and no words.
func unspoken(field, text string) bool {
	return shareNaming(field) && (text == "" || field == "icon" && notionSingleEmoji(text) || field == "position" && sharePlace.MatchString(text) ||
		shareTimePattern.MatchString(text) || madeUpOf(text) == "")
}

// madeUpOf is a name without what of it a server made: what is left, someone wrote.
func madeUpOf(name string) string {
	if shareRecordID.MatchString(name) && !shareLettersOnly.MatchString(name) {
		return ""
	}
	return shareMadeName.ReplaceAllString(name, "")
}

// putBefore says a name was put before the reviewer in this part already, or one
// that differs from it in what the server made alone.
func (looks *shareLook) putBefore(field, text string) bool {
	if !shareNaming(field) {
		return false
	}
	if shareKindFields[field] {
		return isShareName(text) && !looks.first(field, text)
	}
	wrote := madeUpOf(text)
	return isShareName(wrote) && !looks.first("a name", wrote)
}

// first says whether a name of this field's hasn't been put before the reviewer in this part.
func (looks *shareLook) first(field, name string) bool {
	at := field + " " + name
	if looks.named[at] {
		return false
	}
	looks.named[at] = true
	return true
}

// isShareName says a text looks like an ID or a field's name, and not like words
// written with other marks between them than spaces.
func isShareName(text string) bool {
	words, rest := 0, text
	for at := shareNameWord.FindStringIndex(rest); at != nil; at = shareNameWord.FindStringIndex(rest) {
		words, rest = words+1, rest[max(1, at[1]-1):]
	}
	return shareNamePattern.MatchString(text) && words < 3
}
