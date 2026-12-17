package main

import (
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A clip sent as HTML — a web page, or the part of one a webhook or an
// automation tool hands on — becomes markdown, as a clipper's own clips
// are: its headings, paragraphs, lists, quotes, code, links and emphasis
// kept, scripts, styles and the page's head left out (2026-12-09: taken as
// markdown, an HTML clip's title and text were its tags as written).

// htmlClip is an HTML clip's title — its <title>; else its text names it
// (titleFromMarkdown) — and its text as markdown.
func htmlClip(source string) (title, markdown string) {
	document, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "", source
	}
	if head := findElement(document, atom.Title); head != nil {
		title = oneLine(textContent(head))
	}
	body := findElement(document, atom.Body)
	if body == nil {
		body = document
	}
	writer := &markdownWriter{}
	writer.blocks(body, "")
	return title, strings.TrimSpace(writer.out.String())
}

func findElement(node *html.Node, kind atom.Atom) *html.Node {
	if node.Type == html.ElementNode && node.DataAtom == kind {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findElement(child, kind); found != nil {
			return found
		}
	}
	return nil
}

func textContent(node *html.Node) string {
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(at *html.Node) {
		if at.Type == html.TextNode {
			text.WriteString(at.Data)
		}
		for child := at.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return text.String()
}

// left are the elements whose content is no part of the clip's text.
var left = map[atom.Atom]bool{atom.Head: true, atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true,
	atom.Svg: true, atom.Math: true, atom.Iframe: true, atom.Object: true, atom.Embed: true, atom.Canvas: true, atom.Select: true,
	atom.Button: true, atom.Input: true, atom.Textarea: true}

// blockish are the elements that stand on lines of their own.
var blockish = map[atom.Atom]bool{atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.Main: true, atom.Header: true,
	atom.Footer: true, atom.Aside: true, atom.Nav: true, atom.Figure: true, atom.Figcaption: true, atom.Address: true, atom.Details: true,
	atom.Summary: true, atom.Form: true, atom.Fieldset: true, atom.Dl: true, atom.Dt: true, atom.Dd: true, atom.Center: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Ul: true, atom.Ol: true, atom.Li: true,
	atom.Blockquote: true, atom.Pre: true, atom.Hr: true, atom.Table: true, atom.Thead: true, atom.Tbody: true, atom.Tfoot: true,
	atom.Tr: true, atom.Caption: true}

var headingLevels = map[atom.Atom]int{atom.H1: 1, atom.H2: 2, atom.H3: 3, atom.H4: 4, atom.H5: 5, atom.H6: 6}

// blockKind is what a block written is, as far as the line before the next
// one goes.
type blockKind int

const (
	wordsBlock blockKind = iota
	headingBlock
	listBlock
	codeBlock
	ruleBlock
	tableBlock
	// quoteBlock is a quote that has closed.
	quoteBlock
)

// markdownWriter writes an HTML tree's blocks as markdown, one blank line
// between blocks; prefix starts each line of the block being written (the
// "> " of each quote it stands in). The blank line between two blocks is a
// line of the quotes both stand in: open holds the quotes still open around
// the last block, so a block after a list, a paragraph or a quote that has
// closed starts on its own instead of going on the last one's words (a ">"
// line right under a list item's words is a line of them).
type markdownWriter struct {
	out  strings.Builder
	open string
	last blockKind
	// item is set for a list item's blocks (listItem): they follow each
	// other with no blank line — a list or code under the item's words —
	// except where markdown would read the next block as part of the last
	// (follows).
	item bool
}

func (writer *markdownWriter) block(prefix string, kind blockKind, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	lines := strings.Split(text, "\n")
	if kind == wordsBlock {
		// Line breaks side by side are one: a blank line would end the
		// words there (a <br> right inside a <p> does end it, paragraph).
		lines = slices.DeleteFunc(lines, func(line string) bool { return strings.TrimSpace(line) == "" })
	}
	if kind == wordsBlock {
		for index := range lines {
			lines[index] = escapeLineStart(lines[index])
		}
	}
	if writer.out.Len() > 0 {
		shared := writer.open
		if len(prefix) < len(shared) {
			shared = prefix
		}
		if writer.item && shared == "" && follows(writer.last, kind, prefix != "") {
			writer.out.WriteString("\n")
		} else {
			writer.out.WriteString("\n" + strings.TrimRight(shared, " ") + "\n")
		}
	}
	for index, line := range lines {
		if index > 0 {
			writer.out.WriteString("\n")
		}
		if line == "" {
			writer.out.WriteString(strings.TrimRight(prefix, " "))
			continue
		}
		writer.out.WriteString(prefix + line)
	}
	writer.open, writer.last = prefix, kind
}

// follows says whether a list item's next block may stand right under its
// last, with no blank line: not a quote, a heading, a rule or a table, which
// a line right under words would join or make a heading of, nor words under
// words — a paragraph after the item's words is a paragraph under the item,
// as Leafen's HTML import reads one — and nothing right under a quote, a
// list or a table, whose words or rows would take it in.
func follows(last, next blockKind, quoted bool) bool {
	switch {
	case quoted, next == headingBlock, next == ruleBlock, next == tableBlock:
		return false
	case last == quoteBlock, last == listBlock, last == tableBlock:
		return false
	case last == wordsBlock && next == wordsBlock:
		return false
	}
	return true
}

// blocks writes node's children: runs of inline content as paragraphs,
// block elements each as their kind.
func (writer *markdownWriter) blocks(node *html.Node, prefix string) {
	child := node.FirstChild
	if writer.item && node.DataAtom == atom.Li {
		if words, next, opened := boxOpening(node); opened {
			writer.block(prefix, wordsBlock, words)
			child = next
		}
	}
	writer.blocksFrom(child, prefix, node.DataAtom == atom.Blockquote)
}

// blocksFrom writes the nodes from child on as blocks writes them; quoted
// says they open a quote, whose own words show a checkbox as its mark
// (clip_boxes.go).
func (writer *markdownWriter) blocksFrom(child *html.Node, prefix string, quoted bool) {
	run := []*html.Node{}
	var holder *html.Node
	if child != nil {
		holder = child.Parent
	}
	flush := func() {
		if worded(run) {
			writer.boxedWords(holder, prefix, run, quoted)
			quoted = false
		}
		run = run[:0]
	}
	for ; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && left[child.DataAtom] && !isCheckbox(child) {
			continue
		}
		if child.Type != html.ElementNode || !blockish[child.DataAtom] {
			run = append(run, child)
			continue
		}
		flush()
		if child.DataAtom == atom.P {
			writer.paragraph(child, prefix, quoted)
		} else {
			writer.element(child, prefix)
		}
		quoted = false
	}
	flush()
}

// wordBoxes are the elements that hold words as a box.
var wordBoxes = map[atom.Atom]bool{atom.Div: true, atom.Section: true, atom.Article: true, atom.Main: true, atom.Header: true,
	atom.Footer: true}

// boxOpening reads a list item opening with a box of words that words
// follow, as Leafen's HTML import reads one: the item's words are the box's,
// an empty line and the words after it, up to the node it gives.
func boxOpening(item *html.Node) (string, *html.Node, bool) {
	first := item.FirstChild
	for first != nil && first.Type == html.TextNode && strings.TrimSpace(first.Data) == "" {
		first = first.NextSibling
	}
	if first == nil || first.Type != html.ElementNode || !wordBoxes[first.DataAtom] || holdsBlocks(first) {
		return "", nil, false
	}
	var after strings.Builder
	next := first.NextSibling
	for ; next != nil && (next.Type != html.ElementNode || left[next.DataAtom] || !blockish[next.DataAtom]); next = next.NextSibling {
		if next.Type != html.ElementNode || !left[next.DataAtom] {
			after.WriteString(inline(next))
		}
	}
	box, words := strings.TrimSpace(inlines(first)), strings.TrimSpace(after.String())
	if box == "" || words == "" {
		return "", nil, false
	}
	return box + "&#10;&#10;" + words, next, true
}

func (writer *markdownWriter) element(node *html.Node, prefix string) {
	switch kind := node.DataAtom; {
	case headingLevels[kind] > 0:
		gapBoxes = true
		text := withoutBoxGaps(markedLines(inlines(node)))
		gapBoxes = false
		if text != "" {
			writer.block(prefix, headingBlock, strings.Repeat("#", headingLevels[kind])+" "+text)
		}
	case kind == atom.P:
		writer.paragraph(node, prefix, false)
	case kind == atom.Ul || kind == atom.Ol:
		items, number := []string{}, 1
		for item := node.FirstChild; item != nil; item = item.NextSibling {
			if item.Type != html.ElementNode || item.DataAtom != atom.Li {
				continue
			}
			mark := "- "
			if kind == atom.Ol {
				mark = strconv.Itoa(number) + ". "
				number++
			}
			if text := listItem(item, mark); text != "" {
				items = append(items, text)
			}
		}
		writer.block(prefix, listBlock, strings.Join(items, "\n"))
	case kind == atom.Li:
		writer.block(prefix, listBlock, listItem(node, "- "))
	case kind == atom.Blockquote:
		if words, next, opened := quoteOpeningList(node); opened {
			writer.block(prefix+"> ", wordsBlock, words)
			writer.blocksFrom(next, prefix+"> ", false)
		} else {
			writer.blocks(node, prefix+"> ")
		}
		if len(writer.open) > len(prefix) {
			writer.open, writer.last = prefix, quoteBlock
		}
	case kind == atom.Pre:
		writer.block(prefix, codeBlock, fenced(textContent(node)))
	case kind == atom.Hr:
		writer.block(prefix, ruleBlock, "---")
	case kind == atom.Table:
		writer.table(node, prefix)
	default:
		writer.blocks(node, prefix)
	}
}

// listItem is a list item as markdown: its first line after the mark, the
// rest (a list within it, another paragraph, a quote) indented under it,
// with a blank line only where one must part two of its blocks (follows), so
// the items of a list follow each other.
func listItem(node *html.Node, mark string) string {
	nested := &markdownWriter{item: true}
	todo := ""
	if box, holder := splittingBox(node); box != nil {
		if boxed, read := nested.boxedItem(node, box, holder); !read {
			nested.blocks(node, "")
		} else if boxed {
			mark = "- "
		}
	} else {
		todo = formattedBox(node)
		gapBoxes = true
		nested.blocks(node, "")
		gapBoxes = false
	}
	if nested.out.Len() == 0 {
		return ""
	}
	lines := strings.Split(nested.out.String(), "\n")
	for index := range lines {
		lines[index] = withoutBoxGaps(lines[index])
	}
	if todo != "" {
		mark = "- "
		lines[0] = todo + lines[0]
	}
	indent := strings.Repeat(" ", len(mark))
	for index := range lines {
		if index == 0 {
			lines[index] = mark + lines[index]
		} else if lines[index] != "" {
			lines[index] = indent + lines[index]
		}
	}
	return strings.Join(lines, "\n")
}

// fenced is code as a fenced code block, its fence longer than any run of
// backticks in it; none for code of no words.
func fenced(code string) string {
	code = strings.Trim(code, "\n")
	if strings.TrimSpace(code) == "" {
		return ""
	}
	fence := "```"
	for strings.Contains(code, fence) {
		fence += "`"
	}
	return fence + "\n" + code + "\n" + fence
}

// inlines is an element's content as one paragraph's markdown.
func inlines(node *html.Node) string {
	var text strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		text.WriteString(inline(child))
	}
	return text.String()
}

// inline is a node within a paragraph as markdown: its text with the
// characters markdown reads escaped, white space as one space, a line
// break kept, emphasis, code and links as markdown writes them.
func inline(node *html.Node) string {
	switch node.Type {
	case html.TextNode:
		return escapeMarkdown(collapseSpace(node.Data))
	case html.ElementNode:
	default:
		return ""
	}
	if box, read := cellBox(node); read {
		return box
	}
	if left[node.DataAtom] {
		return ""
	}
	inner := func() string { return inlines(node) }
	switch node.DataAtom {
	case atom.Br:
		return "\n"
	case atom.Strong, atom.B:
		return wrapped(inner(), "**")
	case atom.Em, atom.I:
		return wrapped(inner(), "*")
	case atom.S, atom.Del, atom.Strike:
		return wrapped(inner(), "~~")
	case atom.Code, atom.Kbd, atom.Samp:
		code := collapseSpace(textContent(node))
		if strings.TrimSpace(code) == "" {
			return code
		}
		fence := "`"
		for strings.Contains(code, fence) {
			fence += "`"
		}
		return fence + code + fence
	case atom.A:
		text := inner()
		address := linkAddress(attribute(node, "href"))
		if address == "" || strings.TrimSpace(text) == "" {
			return text
		}
		return "[" + strings.TrimSpace(text) + "](" + address + ")"
	case atom.Img:
		address := linkAddress(attribute(node, "src"))
		if address == "" {
			return ""
		}
		return "![" + escapeMarkdown(oneLine(attribute(node, "alt"))) + "](" + address + ")"
	}
	return inner()
}

// wrapped puts a mark around text, outside its spaces, as markdown reads
// emphasis only against the text.
func wrapped(text, mark string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return text
	}
	start := text[:strings.Index(text, trimmed)]
	end := text[len(start)+len(trimmed):]
	return start + mark + trimmed + mark + end
}

// linkAddress is an address a link may keep: http, https or mailto, written
// so markdown reads it whole; anything else (javascript:, a relative path
// with no page to be relative to) is none.
func linkAddress(given string) string {
	parsed, err := url.Parse(strings.TrimSpace(given))
	if err != nil || !(parsed.Scheme == "http" || parsed.Scheme == "https" || parsed.Scheme == "mailto") {
		return ""
	}
	return strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29", "<", "%3C", ">", "%3E").Replace(parsed.String())
}

func attribute(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Namespace == "" && attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func collapseSpace(text string) string {
	var out strings.Builder
	space := false
	for _, r := range text {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
			if !space {
				out.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		out.WriteRune(r)
	}
	return out.String()
}
