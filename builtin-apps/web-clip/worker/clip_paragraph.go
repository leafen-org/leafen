package main

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A clip's line breaks read as Leafen's own HTML import reads a page's: a
// <br> right inside a <p> ends a paragraph, so "<p>앞 줄<br>뒤 줄</p>" is two
// paragraphs, and in a list item or a quote that opens with such a <p> its
// first part is the item's or the quote's words and the rest paragraphs
// under it; any other <br> — in emphasis, a link, a <div>, a list item's own
// words, a heading or a table's cell — is a line break in its block, and
// line breaks side by side are one.

// paragraph writes a <p>, a paragraph for each part between the <br>s right
// inside it (none for an empty part), its checkboxes as its box mode reads
// them (clip_boxes.go); quoted says it opens a quote.
func (writer *markdownWriter) paragraph(node *html.Node, prefix string, quoted bool) {
	part := []*html.Node{}
	flush := func() {
		if worded(part) {
			writer.boxedWords(node, prefix, part, quoted)
			quoted = false
		}
		part = part[:0]
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		switch {
		case child.Type == html.ElementNode && left[child.DataAtom] && !isCheckbox(child):
		case child.Type == html.ElementNode && child.DataAtom == atom.Br:
			flush()
		case child.Type == html.ElementNode && blockish[child.DataAtom]:
			flush()
			writer.element(child, prefix)
		default:
			part = append(part, child)
		}
	}
	flush()
}

// lineBreak is a line break inside a block markdown writes on one line (a
// heading, a table's cell), as a character reference.
const lineBreak = "&#10;"

// markedLines is words on one line, each line break in them as lineBreak,
// side by side ones as one, the spaces of each line as one.
func markedLines(words string) string {
	lines := []string{}
	for _, line := range strings.Split(words, "\n") {
		if line = oneLine(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, lineBreak)
}
