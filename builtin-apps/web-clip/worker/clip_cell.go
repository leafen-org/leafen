package main

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A cell of a table of more than one column is one markdown line, its line
// breaks as lineBreak. One holding blocks has their words on lines, as
// Leafen's own HTML import writes such a cell (web/src/lib/htmlImportCellLines.ts):
// a paragraph's, a heading's (bold), code's (as code) or a quote's words, and
// words between blocks, a line each — a blank line after a <div>'s, a
// quote's or a paragraph's holding a checkbox — and a list as listLines
// writes it, a blank line after it when it ends with words standing apart.
// A list after words standing on their own (no <br> ending them) comes after
// a blank line. Any other cell is its words, a line break in them kept and
// side by side ones as one. A checkbox in such a cell is its mark, "[ ] " or
// "[x] ", on a line of its own (cellBox). A quote that opens with a list
// holding a box of words or a checkbox has that list's lines as its words
// (quoteOpeningList).

// cellBoxes says a wider table's cell is being read (cellBox).
var cellBoxes bool

// cellText is a cell of a wider table as one markdown line.
func cellText(cell *html.Node) string {
	cellBoxes = true
	defer func() { cellBoxes = false }()
	if !holdsBlocks(cell) {
		return markedLines(inlines(cell))
	}
	return strings.ReplaceAll(joinedPieces(cellPieces(cell)), "\n", lineBreak)
}

// cellBox is a checkbox's words in a wider table's cell, and in words that
// show a box as its mark (lineBoxes), as Leafen's HTML import writes them
// there (web/src/lib/htmlImportCheckboxes.ts boxWords).
func cellBox(node *html.Node) (string, bool) {
	switch {
	case !isCheckbox(node):
		return "", false
	case todoBoxes:
		return todoBox, true
	case gapBoxes:
		return boxGap, true
	case !cellBoxes && !lineBoxes:
		return "", false
	}
	for _, attr := range node.Attr {
		if attr.Namespace == "" && attr.Key == "checked" {
			return "\n\\[x\\]&#32;\n", true
		}
	}
	return "\n\\[ \\]&#32;\n", true
}

func isCheckbox(node *html.Node) bool {
	return node.Type == html.ElementNode && node.DataAtom == atom.Input && strings.EqualFold(attribute(node, "type"), "checkbox")
}

func holdsBlocks(node *html.Node) bool {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && blockish[child.DataAtom] && !left[child.DataAtom] {
			return true
		}
	}
	return false
}

// cellPiece is a piece of a cell's words: what comes after it, and whether
// it is a list, or words standing on their own and ending with a <br>.
type cellPiece struct {
	text, after         string
	list, words, broken bool
}

var cellBullets = []string{"• ", "◦ ", "▪ "}

const cellLevel = "    "

func cellPieces(node *html.Node) []cellPiece {
	pieces := []cellPiece{}
	var run strings.Builder
	broken := false
	flush := func() {
		if text := wordLines(run.String()); text != "" {
			pieces = append(pieces, cellPiece{text: text, after: "\n", words: true, broken: broken})
		}
		run.Reset()
		broken = false
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		switch {
		case child.Type == html.ElementNode && left[child.DataAtom] && !isCheckbox(child):
		case child.Type != html.ElementNode || !blockish[child.DataAtom]:
			run.WriteString(inline(child))
			if child.Type == html.ElementNode {
				broken = child.DataAtom == atom.Br
			} else if strings.TrimSpace(child.Data) != "" {
				broken = false
			}
		default:
			flush()
			switch kind := child.DataAtom; {
			case kind == atom.Ul || kind == atom.Ol:
				lines, apart := listLines(child, 0, false)
				after := "\n"
				if apart {
					after = "\n\n"
				}
				pieces = append(pieces, cellPiece{text: lines, after: after, list: true})
			case kind == atom.Blockquote:
				pieces = append(pieces, cellPiece{text: joinedPieces(cellPieces(child)), after: "\n\n"})
			case kind == atom.Pre:
				pieces = append(pieces, cellPiece{text: codeLines(textContent(child)), after: "\n"})
			case headingLevels[kind] > 0:
				pieces = append(pieces, cellPiece{text: wrapped(wordLines(inlines(child)), "**"), after: "\n"})
			case holdsBlocks(child):
				pieces = append(pieces, cellPieces(child)...)
			default:
				after := "\n"
				if kind == atom.Div || holdsCheckbox(child) {
					after = "\n\n"
				}
				pieces = append(pieces, cellPiece{text: wordLines(inlines(child)), after: after})
			}
		}
	}
	flush()
	kept := pieces[:0]
	for _, piece := range pieces {
		if piece.text != "" {
			kept = append(kept, piece)
		}
	}
	return kept
}

func joinedPieces(pieces []cellPiece) string {
	var text strings.Builder
	for index, piece := range pieces {
		if index > 0 {
			before := pieces[index-1]
			if piece.list && before.words && !before.broken {
				text.WriteString("\n\n")
			} else {
				text.WriteString(before.after)
			}
		}
		text.WriteString(piece.text)
	}
	return text.String()
}

// wordLines is words' lines, each one's spaces as one, blank ones left out.
func wordLines(words string) string {
	lines := []string{}
	for _, line := range strings.Split(words, "\n") {
		if line = oneLine(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// codeLines is code's lines, each as code.
func codeLines(code string) string {
	lines := strings.Split(strings.TrimRight(code, "\n"), "\n")
	for index, line := range lines {
		if strings.TrimSpace(line) == "" {
			lines[index] = ""
			continue
		}
		fence := "`"
		for strings.Contains(line, fence) {
			fence += "`"
		}
		lines[index] = fence + line + fence
	}
	return strings.Join(lines, "\n")
}

// listLines is a list's items as lines: "• ", "◦ ", "▪ " by level and "• "
// again below them, a numbered item its place in its list ("1. ") — a
// quote's own numbered item (own) its words alone — each level four spaces
// further in, an item's lines as itemLines writes them. An item after one
// that ends with words standing apart comes after a blank line. It says
// whether the last item ends so.
func listLines(list *html.Node, level int, own bool) (string, bool) {
	boxes, alone := holdsCheckbox(list), own && list.DataAtom == atom.Ol
	var text strings.Builder
	apart, number := false, 0
	for item := list.FirstChild; item != nil; item = item.NextSibling {
		if item.Type != html.ElementNode || item.DataAtom != atom.Li {
			continue
		}
		number++
		mark := cellBullets[level%len(cellBullets)]
		if alone {
			mark = ""
		} else if list.DataAtom == atom.Ol {
			mark = strconv.Itoa(number) + ". "
		}
		if number > 1 {
			text.WriteString("\n")
			if apart {
				text.WriteString("\n")
			}
		}
		lines, itemApart := itemLines(item, strings.Repeat(cellLevel, level)+mark, level, boxes && !alone, alone)
		text.WriteString(lines)
		apart = itemApart
	}
	return text.String(), apart
}

// itemPiece is what an item's last piece was, which sets the line breaks
// before its next one.
type itemPiece int

const (
	itemStart itemPiece = iota
	itemWords
	itemParagraph
	itemBox
	itemQuote
	itemList
	itemCode
)

// itemLines is an item's lines after its mark (lead), as Leafen's HTML
// import writes them (web/src/lib/htmlImportCellLines.ts itemLines): its
// words and paragraphs follow the mark and each other a line apart; a box
// of words (a <div>, a <section>…) stands apart — on the line after the
// mark, after a blank line under the item's own words (a line under a
// paragraph), and a blank line parts it from what follows, in the item or
// after it. A quote in the item starts on a line of its own, a blank line
// after it too; code comes after a blank line; a list under the item's
// words after a blank line, one opening the item on the next line. In a
// list holding a checkbox (boxes) every item's words stand apart: on the
// line after the mark — after the box's mark, "[ ] " or "[x] ", when a box
// opens them — and a blank line after them. A quote's own numbered item
// (plain) reads a box of words as a paragraph. It says whether the item ends
// with words standing apart.
func itemLines(item *html.Node, lead string, level int, boxes, plain bool) (string, bool) {
	text, last, apart := lead, itemStart, false
	put := func(part, before string, now itemPiece, standsApart bool) {
		if part == "" {
			return
		}
		if last == itemBox || last == itemQuote {
			before = "\n\n"
		}
		text += before + part
		last, apart = now, standsApart
	}
	var words strings.Builder
	opening := []*html.Node{}
	flush := func() {
		part := wordLines(words.String())
		opensWithBox := leadBox(opening)
		words.Reset()
		opening = opening[:0]
		before := "\n"
		if last == itemStart {
			before = ""
			if boxes && !opensWithBox {
				before = "\n"
			}
		}
		put(part, before, itemWords, boxes)
	}
	for child := item.FirstChild; child != nil; child = child.NextSibling {
		switch {
		case child.Type == html.ElementNode && left[child.DataAtom] && !isCheckbox(child):
		case child.Type != html.ElementNode || !blockish[child.DataAtom]:
			words.WriteString(inline(child))
			opening = append(opening, child)
		default:
			flush()
			switch kind := child.DataAtom; {
			case kind == atom.Ul || kind == atom.Ol:
				lines, listApart := listLines(child, level+1, false)
				if last == itemStart {
					text += "\n" + lines
				} else {
					text += "\n\n" + lines
				}
				last, apart = itemList, listApart
			case kind == atom.Pre:
				put(codeLines(textContent(child)), "\n\n", itemCode, false)
			case kind == atom.Blockquote:
				put(joinedPieces(cellPieces(child)), "\n", itemQuote, true)
			case wordBoxes[kind] && !plain && !holdsBlocks(child):
				before := "\n"
				if last == itemWords || last == itemList {
					before = "\n\n"
				}
				put(wordLines(inlines(child)), before, itemBox, true)
			default:
				part := wordLines(inlines(child))
				if headingLevels[kind] > 0 {
					part = wrapped(part, "**")
				}
				before := "\n"
				if last == itemStart && !boxes {
					before = ""
				}
				put(part, before, itemParagraph, boxes)
			}
		}
	}
	flush()
	return text, apart
}

// quoteOpeningList reads the list a quote opens with when it reads apart
// from markdown's — a box of words stands in one of its items, or a
// checkbox in it — as Leafen's HTML import reads it
// (web/src/lib/htmlImportCellLines.ts quoteOpeningList): the quote's words
// are its lines, the quote's own numbered items their words alone, and what
// follows it in the quote starts at the node it gives.
func quoteOpeningList(quote *html.Node) (string, *html.Node, bool) {
	first := quote.FirstChild
	for first != nil && (first.Type == html.CommentNode || first.Type == html.TextNode && strings.TrimSpace(first.Data) == "") {
		first = first.NextSibling
	}
	if first == nil || first.Type != html.ElementNode || first.DataAtom != atom.Ul && first.DataAtom != atom.Ol || !readsApart(first) {
		return "", nil, false
	}
	cellBoxes = true
	defer func() { cellBoxes = false }()
	lines, _ := listLines(first, 0, true)
	return strings.ReplaceAll(lines, "\n", lineBreak), first.NextSibling, true
}

// readsApart says whether a list holds a checkbox or an item holding a box
// of words.
func readsApart(list *html.Node) bool {
	if holdsCheckbox(list) {
		return true
	}
	var boxed func(*html.Node) bool
	boxed = func(node *html.Node) bool {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode && (node.DataAtom == atom.Li && wordBoxes[child.DataAtom] || boxed(child)) {
				return true
			}
		}
		return false
	}
	return boxed(list)
}

// holdsCheckbox says whether a checkbox stands anywhere in a node.
func holdsCheckbox(node *html.Node) bool {
	if isCheckbox(node) {
		return true
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if holdsCheckbox(child) {
			return true
		}
	}
	return false
}

// leadBox says whether words open with a checkbox, nothing but spaces before
// it (web/src/lib/htmlImportCheckboxes.ts leadBox).
func leadBox(nodes []*html.Node) bool {
	for _, node := range nodes {
		switch {
		case isCheckbox(node):
			return true
		case node.Type == html.TextNode:
			if strings.TrimSpace(node.Data) != "" {
				return false
			}
		case node.Type == html.ElementNode:
			if node.DataAtom == atom.Br || node.DataAtom == atom.Img {
				return false
			}
			if holdsCheckbox(node) {
				children := []*html.Node{}
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					children = append(children, child)
				}
				return leadBox(children)
			}
			if strings.TrimSpace(textContent(node)) != "" || findElement(node, atom.Br) != nil || findElement(node, atom.Img) != nil {
				return false
			}
		}
	}
	return false
}
