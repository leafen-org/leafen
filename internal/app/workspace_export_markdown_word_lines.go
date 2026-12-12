package app

import (
	"regexp"
	"strings"
)

// A block's words are written with a line break a plain line end
// (workspace_export_document_markdown.go), every line of them as it is. A
// line after a break that Markdown
// reads as another block's start then leaves the block when the file is
// imported again, in Leafen and in Notion alike (under a paragraph's or a
// quote's words "- b",
// "* b", "+ b", "1. b", "2. b", "1) b" and "- [ ] b" start a list, and
// "---", "===" or "-" makes the words above a heading), and a quote's line
// that starts with ">" loses it to the quote's markers. So such a line has
// its marker escaped, which Notion's import and Leafen's read as the words
// themselves ("\- b" is "- b"), and so have a fence, which code closing it
// further on would otherwise open, and HTML that starts a block of its own
// ("<aside>", "<div>"). So too a heading's "#", a ">" and a "$$": Notion's
// import and Leafen's keep those lines in the words, but CommonMark tools —
// Obsidian, the Import Toolbox's Markdown tools — read a heading, a quote
// and math there; escaped ("\#", "\>", "\$\$") every one of them reads the
// line as it was, a "\$\$" with words after it too, where "\$$" would
// leave "$x$" of "$$x$$" an equation. A
// line of "|" stays as it is, which every one of them
// keeps, and so does a block's first line, save one whose number a list
// would take: a first number other than 1, or a number right after the first
// marker ("2026. 12. 1. 회의", "3. 결론", "1. 2. b"), read again as lists
// counted from 1 (Leafen's, Notion's and the note tools' imports alike, and
// the export writes a list's own start as 1), would lose "2026", "12",
// "3" or "2". Its first marker is escaped ("2026\. 12. 1. 회의").

var (
	workspaceExportMarkdownLineBlock   = regexp.MustCompile(`^( {0,3})([-*+](?:[ \t]|$)|(?:=+|-+|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,}|(?:-[ \t]*){3,})[ \t]*$|` + "```|~~~)")
	workspaceExportMarkdownLineOrdered = regexp.MustCompile(`^( {0,3}\d{1,9})([.)](?:[ \t]|$))`)
	workspaceExportMarkdownLineMarked  = regexp.MustCompile(`^( {0,3})(#{1,6}(?:[ \t]|$)|>)`)
	workspaceExportMarkdownLineMath    = regexp.MustCompile(`^( {0,3})\$\$`)
	workspaceExportMarkdownLineNumber  = regexp.MustCompile(`^( {0,3})(\d{1,9})([.)])(?:[ \t]+(.*))?$`)
	// The HTML that starts a block of its own under words, as CommonMark
	// reads it (its HTML blocks of kinds 1 to 6).
	workspaceExportMarkdownLineHTML = regexp.MustCompile(`^( {0,3})(<(?:(?i:script|pre|style|textarea)(?:[ \t>]|$)|!--|\?|![A-Za-z]|!\[CDATA\[|/?(?i:address|article|aside|base|basefont|blockquote|body|caption|center|col|colgroup|dd|details|dialog|dir|div|dl|dt|fieldset|figcaption|figure|footer|form|frame|frameset|h[1-6]|head|header|hr|html|iframe|legend|li|link|main|menu|menuitem|nav|noframes|ol|optgroup|option|p|param|search|section|summary|table|tbody|td|tfoot|th|thead|title|tr|track|ul)(?:[ \t>]|/>|$)))`)
)

// workspaceExportMarkdownWordLines escapes, in a block's words, each line
// after the first that would start another block, and a first line whose
// number a list would take.
func workspaceExportMarkdownWordLines(words string) string {
	lines := strings.Split(words, "\n")
	if numbered := workspaceExportMarkdownLineNumber.FindStringSubmatch(lines[0]); numbered != nil &&
		(numbered[2] != "1" || workspaceExportMarkdownLineOrdered.MatchString(numbered[4])) {
		at := len(numbered[1]) + len(numbered[2])
		lines[0] = lines[0][:at] + `\` + lines[0][at:]
	}
	for index := 1; index < len(lines); index++ {
		line := lines[index]
		switch {
		case workspaceExportMarkdownLineBlock.MatchString(line):
			lines[index] = workspaceExportMarkdownLineBlock.ReplaceAllString(line, `$1\$2`)
		case workspaceExportMarkdownLineOrdered.MatchString(line):
			lines[index] = workspaceExportMarkdownLineOrdered.ReplaceAllString(line, `$1\$2`)
		case workspaceExportMarkdownLineHTML.MatchString(line):
			lines[index] = workspaceExportMarkdownLineHTML.ReplaceAllString(line, `$1\$2`)
		case workspaceExportMarkdownLineMarked.MatchString(line):
			lines[index] = workspaceExportMarkdownLineMarked.ReplaceAllString(line, `$1\$2`)
		case workspaceExportMarkdownLineMath.MatchString(line):
			lead := workspaceExportMarkdownLineMath.FindStringSubmatch(line)[1]
			lines[index] = lead + `\$\$` + line[len(lead)+2:]
		}
	}
	return strings.Join(lines, "\n")
}
