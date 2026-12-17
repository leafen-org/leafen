package main

import "strings"

// A page's words read as written once Leafen takes the clip's markdown, by
// the rule Leafen's own HTML import writes them with: within a line, what
// markdown reads as formatting, code, a link, a table cell's edge or an
// equation, an "&" that would start a character reference, a "!" ending a
// piece of words (a link right after it would read as a picture), and an
// address's "http:", "https:" or "mailto:" and a mail address's "@", which
// would be linked where the page had words (escapeMarkdown); and at a line's
// start, what would open a block of its own — a heading, a list item, a
// numbered item, a rule or a heading's underline (escapeLineStart): a
// paragraph "- 줄표" stays a paragraph, not a list item.

// lineMarks are the characters markdown reads as marks within a line.
const lineMarks = "\\`*_[]<>~|@$#"

// escapeMarkdown keeps a piece of words as written within a line.
func escapeMarkdown(text string) string {
	var out strings.Builder
	for index := 0; index < len(text); index++ {
		character := text[index]
		switch {
		case strings.IndexByte(lineMarks, character) >= 0, character == '&' && characterReference(text[index+1:]):
			out.WriteByte('\\')
		case character == ':' && addressScheme(text[:index]):
			out.WriteByte('\\')
		case character == '!' && index == len(text)-1:
			out.WriteByte('\\')
		}
		out.WriteByte(character)
	}
	return out.String()
}

// characterReference says whether the words after an "&" make it a
// character reference markdown reads: "#35;", "#x23;" or "amp;".
func characterReference(after string) bool {
	end := strings.IndexByte(after, ';')
	if end < 1 {
		return false
	}
	name := after[:end]
	switch {
	case name[0] == '#' && len(name) > 2 && (name[1] == 'x' || name[1] == 'X'):
		return len(name) <= 8 && all(name[2:], isHexDigit)
	case name[0] == '#':
		return len(name) >= 2 && len(name) <= 8 && all(name[1:], isDigit)
	}
	return len(name) >= 2 && len(name) <= 32 && isLetter(name[0]) && all(name, func(c byte) bool { return isLetter(c) || isDigit(c) })
}

// addressScheme says whether the words before a ":" end with an address's
// scheme, in any case.
func addressScheme(before string) bool {
	for _, scheme := range []string{"http", "https", "mailto"} {
		if len(before) >= len(scheme) && strings.EqualFold(before[len(before)-len(scheme):], scheme) {
			return true
		}
	}
	return false
}

// escapeLineStart keeps a line of words from opening a block of its own:
// after up to three spaces, a "#", "=", "+" or "-", or a number with "." or
// ")" after it.
func escapeLineStart(line string) string {
	lead := 0
	for lead < len(line) && lead < 3 && line[lead] == ' ' {
		lead++
	}
	rest := line[lead:]
	if rest != "" && strings.IndexByte("#=+-", rest[0]) >= 0 {
		return line[:lead] + `\` + rest
	}
	digits := 0
	for digits < len(rest) && isDigit(rest[digits]) {
		digits++
	}
	if digits > 0 && digits < len(rest) && (rest[digits] == '.' || rest[digits] == ')') {
		return line[:lead+digits] + `\` + rest[digits:]
	}
	return line
}

// tableCell is a cell's words with each bar escaped once, a bar in its code
// too, so it stays in the cell.
func tableCell(words string) string {
	var out strings.Builder
	for index := 0; index < len(words); index++ {
		switch {
		case words[index] == '\\' && index+1 < len(words) && words[index+1] == '|':
			out.WriteString(`\|`)
			index++
			continue
		case words[index] == '|':
			out.WriteByte('\\')
		}
		out.WriteByte(words[index])
	}
	return out.String()
}

func all(text string, is func(byte) bool) bool {
	for index := 0; index < len(text); index++ {
		if !is(text[index]) {
			return false
		}
	}
	return true
}

func isDigit(c byte) bool    { return c >= '0' && c <= '9' }
func isHexDigit(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }
func isLetter(c byte) bool   { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isPunctuation(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}
