// Package filenames is the one rule for the name a file is kept under,
// whichever service keeps it — the pages' files, the drive, the messenger —
// and whichever road it comes by: an upload, a form's file part, an API's or
// an agent's name, a rename. What a name shows stays: the letters and marks
// of every script (Arabic, Hebrew, Devanagari, Hangul …), digits,
// punctuation, symbols, emoji with the joiners that build them, and "/" and
// "\", which name no folder in a kept name. What shows nothing, or changes
// how the rest of the name reads, goes: a right-to-left override makes
// "invoice\u202Efdp.exe" read as "invoiceexe.pdf", a program that runs
// showing as a document, and the other direction marks, embeddings and
// isolates turn a name around the same way; controls, invisible format
// characters and private-use characters show nothing a person can read or
// find a file by. A tab or a line break is a space.
package filenames

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kept is a name, in UTF-8, as a file is kept under it: each tab or line
// break a space (a "\r\n" one), what shows nothing taken out (Shows), and the
// spaces at either end trimmed. A name of nothing that shows is "".
func Kept(name string) string {
	if !changes(name) {
		return strings.TrimSpace(name)
	}
	var kept strings.Builder
	kept.Grow(len(name))
	last := rune(-1)
	for _, current := range name {
		switch {
		case current == '\n' && last == '\r':
		case breaks(current):
			kept.WriteByte(' ')
		case Shows(last, current):
			kept.WriteRune(current)
		default:
			continue
		}
		last = current
	}
	return strings.TrimSpace(kept.String())
}

// changes says whether Kept takes out or changes any character of name.
func changes(name string) bool {
	last := rune(-1)
	for _, current := range name {
		if breaks(current) || !Shows(last, current) {
			return true
		}
		last = current
	}
	return false
}

// breaks is a tab or a line break, which a name keeps as a space.
func breaks(current rune) bool {
	switch current {
	case '\t', '\n', '\v', '\f', '\r', 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// Shows says whether a character stays in a kept name after last, the
// character kept before it (-1 for none): every letter, mark, digit,
// punctuation mark, symbol and space does, an unassigned one too (a newer
// script's letter or emoji), and so do the zero-width joiner and non-joiner
// (emoji and Persian and Indic words are built with them) and the tag
// letters that follow a black flag (a region's flag is built with them).
// What goes is what shows nothing or changes how the rest reads: controls,
// the other format characters — the right-to-left and left-to-right marks,
// embeddings, overrides and isolates, the invisible tag letters elsewhere,
// zero-width spaces —, private-use characters, surrogates and
// noncharacters.
func Shows(last, current rune) bool {
	switch {
	case current == 0x200c, current == 0x200d:
		return true
	case current >= 0xe0020 && current <= 0xe007f:
		return last == 0x1f3f4 || last >= 0xe0020 && last <= 0xe007f
	case current < utf8.RuneSelf:
		return current >= 0x20 && current != 0x7f
	case unicode.In(current, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs),
		current >= 0xfdd0 && current <= 0xfdef, current&0xfffe == 0xfffe:
		return false
	}
	return true
}

// Base is name's last part after a "/" or a "\", the file a path a sender
// gave names, whichever system's separator it uses.
func Base(name string) string {
	return name[strings.LastIndexAny(name, `/\`)+1:]
}
