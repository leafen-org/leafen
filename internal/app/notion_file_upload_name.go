package app

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/filenames"
)

// notionFileUploadName is the name the Notion-compatible File Upload API
// keeps a file under, composed first as Leafen keeps all text
// (composed_text.go). Each whitespace character becomes "_". Its ending —
// from its last "." on — keeps only what the API's extension rule reads
// (notionFileUploadPlain), so an extension is taken, refused or given a type
// the same whatever letters sit beside it. Before that the name keeps the
// same ASCII, and beyond ASCII every character that shows something by the
// rule every file name is kept by (filenames.Shows): a name in Arabic,
// Hebrew, Devanagari, Greek, with accents or with emoji keeps its words, as a
// file that lost them could no longer be found by its name.
func notionFileUploadName(value string) string {
	value = composedText(value)
	ending := strings.LastIndexByte(value, '.')
	if ending < 0 {
		ending = len(value)
	}
	var kept strings.Builder
	last := rune(-1)
	for at, current := range value {
		switch {
		case notionFileUploadSpace(current):
			kept.WriteByte('_')
		case notionFileUploadPlain(current),
			at < ending && current >= utf8.RuneSelf && filenames.Shows(last, current):
			kept.WriteRune(current)
		default:
			continue
		}
		last = current
	}
	return kept.String()
}

// notionFileUploadPlain is the characters a name's extension is read from:
// ASCII letters, digits and "!()-_.", Cyrillic, Hangul jamo, CJK punctuation
// and kana, the CJK and Hangul ranges from U+3130, and the full- and
// half-width forms through U+FF9F. A "/" or "\" is never among them, so a
// kept name never names a folder.
func notionFileUploadPlain(current rune) bool {
	switch {
	case current >= 'a' && current <= 'z', current >= 'A' && current <= 'Z', current >= '0' && current <= '9',
		strings.ContainsRune("!()-_.", current),
		current >= 0x0400 && current <= 0x052f, current >= 0x1100 && current <= 0x11ff,
		current >= 0x3001 && current <= 0x30ff, current >= 0x3130 && current <= 0xd7ff,
		current >= 0xff00 && current <= 0xff9f:
		return true
	}
	return false
}

// notionFileUploadSpace is JavaScript's whitespace, which the API's names
// turn into "_" (U+FEFF among it, U+0085 not).
func notionFileUploadSpace(current rune) bool {
	switch current {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return current >= 0x2000 && current <= 0x200a
}

// notionFileUploadNameWithin is a kept name within most bytes, and whether
// it fits. The limit counts what the API's own rule keeps
// (notionFileUploadPlain), so the names it refuses are the same; a name over
// it only by the letters Leafen keeps beside those is cut before its ending,
// between characters, rather than refused.
func notionFileUploadNameWithin(name string, most int) (string, bool) {
	if len(name) <= most {
		return name, true
	}
	plain := 0
	for _, current := range name {
		if notionFileUploadPlain(current) {
			plain += utf8.RuneLen(current)
		}
	}
	if plain > most {
		return "", false
	}
	ending := strings.LastIndexByte(name, '.')
	if ending < 0 {
		ending = len(name)
	}
	return fileNameCut(name[:ending], most-(len(name)-ending)) + name[ending:], true
}

// fileNameCut is a name cut to at most room bytes between characters: never
// inside a letter, nor between a letter and the marks, joiners or emoji
// modifiers that go with it.
func fileNameCut(name string, room int) string {
	if len(name) <= room {
		return name
	}
	cut := max(room, 0)
	for cut > 0 && !utf8.RuneStart(name[cut]) {
		cut--
	}
	for cut > 0 {
		next, _ := utf8.DecodeRuneInString(name[cut:])
		last, size := utf8.DecodeLastRuneInString(name[:cut])
		if !fileNameJoined(next) && last != 0x200c && last != 0x200d {
			break
		}
		cut -= size
	}
	return name[:cut]
}

// fileNameJoined says whether a character goes with the one before it: a
// mark, a joiner or an emoji's skin tone.
func fileNameJoined(current rune) bool {
	return unicode.IsMark(current) || current == 0x200c || current == 0x200d ||
		current >= 0x1f3fb && current <= 0x1f3ff
}
