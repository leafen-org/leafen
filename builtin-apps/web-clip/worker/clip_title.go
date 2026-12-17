package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// A clip with no title of its own is named by its text: its first heading,
// else the first block that shows words — its words up to their first line
// break, as the page shows them: a link's or emphasis's words without the
// marks, code's own words without its fence, a table's first row's cells,
// a quote's, a list item's or a heading's words without the marks opening
// them. A picture shows no words, so the block after it names the clip.

// titleFromMarkdown is a clip's title from its markdown.
func titleFromMarkdown(markdown string) string {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	fence := ""
	for _, line := range lines {
		body := strings.TrimSpace(line)
		if fence != "" {
			if closesFence(body, fence) {
				fence = ""
			}
			continue
		}
		if fence = codeFence(body); fence != "" {
			continue
		}
		if heading, ok := strings.CutPrefix(body, "# "); ok {
			if words := firstLine(visibleWords(heading)); words != "" {
				return words
			}
		}
	}
	for index := 0; index < len(lines); index++ {
		body := blockOpening(lines[index])
		if body == "" || isRule(body) {
			continue
		}
		if fence := codeFence(body); fence != "" {
			// Code: its first line of words.
			words := ""
			for index++; index < len(lines); index++ {
				code := blockInside(lines[index])
				if closesFence(code, fence) {
					break
				}
				if words == "" {
					words = strings.TrimSpace(code)
				}
			}
			if words != "" {
				return oneLine(words)
			}
			continue
		}
		if strings.HasPrefix(body, "|") && index+1 < len(lines) && isDelimiterRow(blockInside(lines[index+1])) {
			// A table: its first row's cells' words.
			cells := []string{}
			for _, cell := range tableRowCells(body) {
				if words := oneLine(visibleWords(cell)); words != "" {
					cells = append(cells, words)
				}
			}
			for index+1 < len(lines) && strings.HasPrefix(blockInside(lines[index+1]), "|") {
				index++
			}
			if len(cells) > 0 {
				return strings.Join(cells, " ")
			}
			continue
		}
		if level := headingMarks(body); level > 0 {
			if words := firstLine(visibleWords(body[level:])); words != "" {
				return words
			}
			continue
		}
		// Words: their lines up to the next block, as a link or emphasis
		// may go on past a line break.
		words := []string{body}
		for index+1 < len(lines) {
			next := blockInside(lines[index+1])
			if next == "" || codeFence(next) != "" || headingMarks(next) > 0 || strings.HasPrefix(next, "|") || listMark(next) > 0 || isRule(next) {
				break
			}
			words = append(words, next)
			index++
		}
		if title := firstLine(visibleWords(strings.Join(words, "\n"))); title != "" {
			return title
		}
	}
	return ""
}

// firstLine is words up to their first line break, their spaces as one.
func firstLine(words string) string {
	line, _, _ := strings.Cut(strings.TrimLeft(words, " \t\n"), "\n")
	return oneLine(line)
}

// blockInside is a line of a block without the quotes' marks and the
// spaces opening it.
func blockInside(line string) string {
	line = strings.TrimSpace(line)
	for strings.HasPrefix(line, ">") {
		line = strings.TrimLeft(line[1:], " \t")
	}
	return line
}

// blockOpening is the first line of a block without the marks of the
// quotes and list items it opens, a task's box among them.
func blockOpening(line string) string {
	line = blockInside(line)
	for {
		width := listMark(line)
		if width == 0 {
			break
		}
		line = blockInside(line[width:])
		if len(line) >= 3 && line[0] == '[' && line[2] == ']' && strings.IndexByte(" xX", line[1]) >= 0 && (len(line) == 3 || line[3] == ' ') {
			line = strings.TrimLeft(line[3:], " \t")
		}
	}
	return line
}

// listMark is the width of a list item's mark opening a line ("- ", "* ",
// "+ ", "1. ", "1) "), none when the line opens no list item.
func listMark(line string) int {
	width := 0
	switch {
	case line != "" && strings.IndexByte("-*+", line[0]) >= 0:
		width = 1
	default:
		for width < len(line) && width < 9 && isDigit(line[width]) {
			width++
		}
		if width == 0 || width >= len(line) || (line[width] != '.' && line[width] != ')') {
			return 0
		}
		width++
	}
	if width < len(line) && line[width] != ' ' && line[width] != '\t' {
		return 0
	}
	return width
}

// headingMarks is the width of a heading's marks and the space after them.
func headingMarks(line string) int {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 {
		return 0
	}
	if level == len(line) {
		return level
	}
	if line[level] != ' ' && line[level] != '\t' {
		return 0
	}
	return level + 1
}

// isRule says whether a line is a rule: three or more of one of "-", "*"
// or "_", spaces between them.
func isRule(line string) bool {
	marks := strings.ReplaceAll(strings.ReplaceAll(line, " ", ""), "\t", "")
	return len(marks) >= 3 && strings.IndexByte("-*_", marks[0]) >= 0 && strings.Trim(marks, marks[:1]) == ""
}

// codeFence is the fence opening a code block, none when the line opens none.
func codeFence(line string) string {
	for _, mark := range []string{"```", "~~~"} {
		if strings.HasPrefix(line, mark) {
			width := len(mark)
			for width < len(line) && line[width] == mark[0] {
				width++
			}
			if mark[0] == '`' && strings.Contains(line[width:], "`") {
				return ""
			}
			return line[:width]
		}
	}
	return ""
}

// closesFence says whether a line closes the code a fence opened.
func closesFence(line, fence string) bool {
	return strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == ""
}

// isDelimiterRow says whether a line is the row under a table's head.
func isDelimiterRow(line string) bool {
	line = strings.TrimSpace(line)
	return strings.Contains(line, "-") && strings.Trim(line, "|:- \t") == ""
}

// tableRowCells is a table row's cells as written, an escaped bar kept in
// its cell.
func tableRowCells(row string) []string {
	row = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(row), "|"), "|")
	cells := []string{}
	var cell strings.Builder
	for index := 0; index < len(row); index++ {
		switch {
		case row[index] == '\\' && index+1 < len(row):
			cell.WriteString(row[index : index+2])
			index++
		case row[index] == '|':
			cells = append(cells, cell.String())
			cell.Reset()
		default:
			cell.WriteByte(row[index])
		}
	}
	return append(cells, cell.String())
}

// visibleWords is markdown's words as the page shows them: an escaped mark
// the mark alone, a character reference its character (a line break inside
// a heading or a table's cell, lineBreak, a space), code its own words, a
// link its words, a picture nothing, an address in "<…>" the address, and
// emphasis and strikethrough marks left out.
func visibleWords(text string) string {
	runs := emphasisRuns(text)
	var out strings.Builder
	for index := 0; index < len(text); {
		character := text[index]
		switch {
		case character == '\\' && index+1 < len(text) && isPunctuation(text[index+1]):
			out.WriteByte(text[index+1])
			index += 2
		case character == '\\' && index+1 < len(text) && text[index+1] == '\n':
			out.WriteByte('\n')
			index += 2
		case strings.HasPrefix(text[index:], lineBreak):
			out.WriteByte(' ')
			index += len(lineBreak)
		case character == '&':
			end := strings.IndexByte(text[index:], ';')
			if end > 1 && end <= 33 {
				if reference := text[index : index+end+1]; html.UnescapeString(reference) != reference {
					out.WriteString(html.UnescapeString(reference))
					index += end + 1
					continue
				}
			}
			out.WriteByte(character)
			index++
		case character == '`':
			run := markRun(text, index)
			closing := codeSpanEnd(text, index+run, run)
			if closing < 0 {
				out.WriteString(text[index : index+run])
				index += run
				continue
			}
			code := strings.ReplaceAll(text[index+run:closing], "\n", " ")
			if len(code) > 1 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
				code = code[1 : len(code)-1]
			}
			out.WriteString(code)
			index = closing + run
		case character == '[' || character == '!' && index+1 < len(text) && text[index+1] == '[':
			picture := character == '!'
			open := index
			if picture {
				open++
			}
			words, end := linkParts(text, open)
			if end < 0 {
				out.WriteByte(character)
				index++
				continue
			}
			if !picture {
				out.WriteString(visibleWords(words))
			}
			index = end
		case character == '<':
			end := strings.IndexByte(text[index:], '>')
			if inside := text[index+1 : max(index+1, index+end)]; end > 1 && isAutolink(inside) {
				out.WriteString(inside)
				index += end + 1
				continue
			}
			out.WriteByte(character)
			index++
		case character == '*' || character == '_' || character == '~':
			run := markRun(text, index)
			before, _ := utf8.DecodeLastRuneInString(text[:index])
			after, _ := utf8.DecodeRuneInString(text[index+run:])
			spaced := func(r rune) bool { return r == utf8.RuneError || unicode.IsSpace(r) }
			inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
			if runs[character] < 2 || spaced(before) && spaced(after) || character == '_' && inWord(before) && inWord(after) {
				out.WriteString(text[index : index+run])
			}
			index += run
		default:
			out.WriteByte(character)
			index++
		}
	}
	return out.String()
}

// emphasisRuns counts the runs of each emphasis mark that touch words, an
// escaped mark none: a mark alone, with no other to pair with, is words.
func emphasisRuns(text string) map[byte]int {
	runs := map[byte]int{}
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '\\':
			index++
		case '*', '_', '~':
			run := markRun(text, index)
			before, _ := utf8.DecodeLastRuneInString(text[:index])
			after, _ := utf8.DecodeRuneInString(text[index+run:])
			if !(before == utf8.RuneError || unicode.IsSpace(before)) || !(after == utf8.RuneError || unicode.IsSpace(after)) {
				runs[text[index]]++
			}
			index += run - 1
		}
	}
	return runs
}

// codeSpanEnd is where the run of run backticks closing code that starts at
// from begins, -1 when none closes it.
func codeSpanEnd(text string, from, run int) int {
	for at := from; at < len(text); {
		if text[at] != '`' {
			at++
			continue
		}
		width := markRun(text, at)
		if width == run {
			return at
		}
		at += width
	}
	return -1
}

// markRun is how many of the same mark stand together from index.
func markRun(text string, index int) int {
	run := 1
	for index+run < len(text) && text[index+run] == text[index] {
		run++
	}
	return run
}

// linkParts reads a link written from the "[" at open: its words and the
// index right after its address's ")", or -1 when no link is written there.
func linkParts(text string, open int) (string, int) {
	depth := 0
	for index := open; index < len(text); index++ {
		switch text[index] {
		case '\\':
			index++
		case '[':
			depth++
		case ']':
			depth--
			if depth > 0 {
				continue
			}
			if index+1 >= len(text) || text[index+1] != '(' {
				return "", -1
			}
			words := text[open+1 : index]
			nested := 0
			for at := index + 2; at < len(text); at++ {
				switch text[at] {
				case '\\':
					at++
				case '<':
					if closing := strings.IndexByte(text[at:], '>'); closing > 0 {
						at += closing
					}
				case '(':
					nested++
				case ')':
					if nested == 0 {
						return words, at + 1
					}
					nested--
				case '\n':
					return "", -1
				}
			}
			return "", -1
		}
	}
	return "", -1
}

// isAutolink says whether the words in "<…>" are an address markdown links:
// a scheme and no spaces, or a mail address.
func isAutolink(inside string) bool {
	if inside == "" || strings.ContainsAny(inside, " \t\n<") {
		return false
	}
	if scheme, _, ok := strings.Cut(inside, ":"); ok && len(scheme) >= 2 && isLetter(scheme[0]) && all(scheme, func(c byte) bool { return isLetter(c) || isDigit(c) || c == '+' || c == '.' || c == '-' }) {
		return true
	}
	at := strings.IndexByte(inside, '@')
	return at > 0 && strings.Contains(inside[at:], ".")
}
