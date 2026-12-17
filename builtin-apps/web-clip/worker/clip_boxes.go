package main

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A checkbox in a clip reads as the to-do its page meant, as Leafen's HTML
// import reads one (web/src/lib/htmlImportCheckboxes.ts). In a list item its
// first checkbox outside the lists inside it and outside formatting — right
// in the item, or in a label, a paragraph or another element right in it —
// splits the item there (boxedItem): the words before it are the item's,
// and the item is a to-do, done as its box is, when there are none; what
// follows the box is under the item, its words a paragraph up to each <br>
// or other box. Outside a list the block holding the words sets what a box
// makes (boxModeOf): the page's body, and a quote after its first block,
// split their words at each box — a paragraph of the words before it, an
// empty to-do, a paragraph of those after it, boxes with only spaces
// between them one to-do; a <div> or another block whose words open with a
// box is a to-do of them; in a quote's own words, a block right in a quote
// and words no box opens, a box is its mark on a line of its own, "[ ] " or
// "[x] "; in a toggle, a list item's formatting, a heading or a table of
// one column it is left out.

// boxMode is what a checkbox makes of the words it stands in.
type boxMode int

const (
	boxNone boxMode = iota
	boxSplit
	boxTodo
	boxLine
)

// lineBoxes says words being read show a checkbox as its mark on a line of
// its own (inline).
var lineBoxes bool

// todoSpaces marks a to-do's empty words as its words, as a box alone would
// otherwise be the words "[ ]".
const todoSpaces = "[](leafen-spaces:)"

// formatting are the elements a checkbox in a list item's words stays in.
var formatting = map[atom.Atom]bool{atom.B: true, atom.Strong: true, atom.I: true, atom.Em: true, atom.U: true, atom.Ins: true,
	atom.S: true, atom.Del: true, atom.Strike: true, atom.A: true}

// boxModeOf is what a checkbox makes of words a block holds, a paragraph
// standing for the block around it.
func boxModeOf(holder *html.Node) boxMode {
	for holder != nil && holder.Type == html.ElementNode && holder.DataAtom == atom.P {
		holder = holder.Parent
	}
	switch {
	case holder == nil || holder.Type != html.ElementNode:
		return boxSplit
	case holder.DataAtom == atom.Body || holder.DataAtom == atom.Html || holder.DataAtom == atom.Blockquote:
		return boxSplit
	case holder.DataAtom == atom.Details || holder.DataAtom == atom.Summary || holder.DataAtom == atom.Li ||
		holder.DataAtom == atom.Td || holder.DataAtom == atom.Th:
		return boxNone
	case holder.Parent != nil && holder.Parent.Type == html.ElementNode && holder.Parent.DataAtom == atom.Blockquote:
		return boxLine
	}
	return boxTodo
}

func checkedBox(box *html.Node) bool {
	for _, attr := range box.Attr {
		if attr.Namespace == "" && attr.Key == "checked" {
			return true
		}
	}
	return false
}

// todoLine is a to-do's line, done as its box is, its words or the spaces
// mark for none.
func todoLine(checked bool, words string) string {
	mark := "- [ ] "
	if checked {
		mark = "- [x] "
	}
	if words = strings.TrimSpace(words); words == "" {
		words = todoSpaces
	}
	return mark + words
}

// worded says whether nodes hold words or a checkbox.
func worded(nodes []*html.Node) bool {
	for _, node := range nodes {
		if holdsCheckbox(node) {
			return true
		}
	}
	return strings.TrimSpace(inlineOf(nodes)) != ""
}

// inlineOf is nodes' words as one paragraph's markdown.
func inlineOf(nodes []*html.Node) string {
	var text strings.Builder
	for _, node := range nodes {
		text.WriteString(inline(node))
	}
	return text.String()
}

// boxedWords writes words a block holds as its box mode reads them; a
// quote's own words (quoted) show a box as its mark.
func (writer *markdownWriter) boxedWords(holder *html.Node, prefix string, nodes []*html.Node, quoted bool) {
	held := false
	for _, node := range nodes {
		held = held || holdsCheckbox(node)
	}
	mode := boxModeOf(holder)
	if quoted {
		mode = boxLine
	}
	switch {
	case !held || mode == boxNone:
		writer.block(prefix, wordsBlock, inlineOf(nodes))
	case mode == boxTodo && leadBox(nodes):
		checked := false
		for _, node := range nodes {
			if box := firstCheckbox(node); box != nil {
				checked = checkedBox(box)
				break
			}
		}
		writer.block(prefix, listBlock, todoLine(checked, todoWords(nodes)))
	case mode != boxSplit:
		lineBoxes = true
		writer.block(prefix, wordsBlock, inlineOf(nodes))
		lineBoxes = false
	default:
		boxed := false
		for _, part := range splitBoxes(nodes) {
			if part.box == nil {
				writer.block(prefix, wordsBlock, inlineOf(part.words))
				boxed = boxed && strings.TrimSpace(inlineOf(part.words)) == ""
			} else if !boxed {
				writer.block(prefix, listBlock, todoLine(checkedBox(part.box), ""))
				boxed = true
			}
		}
	}
}

// boxPart is a part of words a box splits: a box, or the words between.
type boxPart struct {
	box   *html.Node
	words []*html.Node
}

// splitBoxes is words split at their boxes, an element holding a box split
// too, each of its parts of words in a copy of it standing apart from the
// words around it.
func splitBoxes(nodes []*html.Node) []boxPart {
	parts := []boxPart{}
	words := []*html.Node{}
	end := func() {
		if len(words) > 0 {
			parts = append(parts, boxPart{words: words})
		}
		words = []*html.Node{}
	}
	for _, node := range nodes {
		switch {
		case isCheckbox(node):
			end()
			parts = append(parts, boxPart{box: node})
		case node.Type == html.ElementNode && holdsCheckbox(node):
			end()
			children := []*html.Node{}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				children = append(children, child)
			}
			for _, part := range splitBoxes(children) {
				if part.box != nil {
					parts = append(parts, part)
				} else {
					parts = append(parts, boxPart{words: []*html.Node{copyHolding(node, part.words)}})
				}
			}
		default:
			words = append(words, node)
		}
	}
	end()
	return parts
}

// copyHolding is a copy of an element holding copies of nodes.
func copyHolding(element *html.Node, nodes []*html.Node) *html.Node {
	held := &html.Node{Type: element.Type, DataAtom: element.DataAtom, Data: element.Data, Namespace: element.Namespace, Attr: element.Attr}
	for _, node := range nodes {
		children := []*html.Node{}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			children = append(children, child)
		}
		held.AppendChild(copyHolding(node, children))
	}
	return held
}

// todoBoxes says words being read are a to-do's (todoWords), a box in them
// the place it leaves.
var todoBoxes bool

// todoBox is the place a box leaves in a to-do's words.
const todoBox = "\x03"

// todoWords is a to-do's words, a block's that open with a box, on one line
// (web/src/lib/htmlImportCheckboxes.ts todoWords): a <br> is a line break,
// those side by side one; another box is one, but none right after a line
// break or a box; a line break opening the words is kept before plain words
// and one ending them is not; each line's spaces as one.
func todoWords(nodes []*html.Node) string {
	todoBoxes = true
	written := inlineOf(nodes)
	todoBoxes = false
	var text, words strings.Builder
	last := "start"
	put := func() {
		text.WriteString(words.String())
		if strings.TrimSpace(words.String()) != "" {
			last = "words"
		}
		words.Reset()
	}
	for _, r := range written {
		switch string(r) {
		case todoBox:
			put()
			if last == "words" {
				text.WriteString("\n")
				last = "box"
			}
		case "\n":
			put()
			if last != "break" {
				text.WriteString("\n")
				last = "break"
			}
		default:
			words.WriteRune(r)
		}
	}
	put()
	lines := strings.Split(text.String(), "\n")
	for index := range lines {
		lines[index] = oneLine(lines[index])
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	// The opening line break is the words' only when plain words follow it, not a formatted part or a link.
	if len(lines) > 1 && lines[0] == "" {
		for _, opening := range []string{"*", "~~", "`", "[", "!["} {
			if strings.HasPrefix(lines[1], opening) {
				lines = lines[1:]
				break
			}
		}
	}
	joined := strings.Join(lines, lineBreak)
	if len(lines) > 1 && lines[0] == "" {
		return todoSpaces + joined
	}
	return joined
}

// firstCheckbox is the first checkbox in a node, the node itself when it is
// one; none when it holds none.
func firstCheckbox(node *html.Node) *html.Node {
	if isCheckbox(node) {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if box := firstCheckbox(child); box != nil {
			return box
		}
	}
	return nil
}

// splittingBox is the checkbox that splits a list item (boxedItem) and the
// element holding it, the item when it stands right in it.
func splittingBox(item *html.Node) (*html.Node, *html.Node) {
	for child := item.FirstChild; child != nil; child = child.NextSibling {
		if isCheckbox(child) {
			return child, item
		}
		if child.Type != html.ElementNode || formatting[child.DataAtom] || child.DataAtom == atom.Ul || child.DataAtom == atom.Ol {
			continue
		}
		for inner := child.FirstChild; inner != nil; inner = inner.NextSibling {
			if isCheckbox(inner) {
				return inner, child
			}
		}
	}
	return nil, nil
}

// formattedBox is the box mark of a to-do a list item is when a box in its
// formatting opens its words ("<li><b><input> 글</b></li>" is the to-do
// "**글**"); none when no box opens them.
func formattedBox(item *html.Node) string {
	words := []*html.Node{}
	for child := item.FirstChild; child != nil && (child.Type != html.ElementNode || !blockish[child.DataAtom]); child = child.NextSibling {
		words = append(words, child)
	}
	if !leadBox(words) {
		return ""
	}
	for _, node := range words {
		if box := firstCheckbox(node); box != nil && checkedBox(box) {
			return "[x] "
		} else if box != nil {
			return "[ ] "
		}
	}
	return ""
}

// boxedItem writes a list item its checkbox splits as a list item's blocks,
// and says whether the item is a to-do; false when words before the box
// hold a block, an item it leaves as it is.
func (writer *markdownWriter) boxedItem(item, box, holder *html.Node) (todo, read bool) {
	before, after := []*html.Node{}, []*html.Node{}
	passed := false
	add := func(node *html.Node) {
		switch {
		case node == box:
			passed = true
		case passed:
			after = append(after, node)
		default:
			before = append(before, node)
		}
	}
	for child := item.FirstChild; child != nil; child = child.NextSibling {
		if child != holder || holder == item {
			add(child)
			continue
		}
		for inner := child.FirstChild; inner != nil; inner = inner.NextSibling {
			add(inner)
		}
	}
	for _, node := range before {
		if node.Type == html.ElementNode && blockish[node.DataAtom] {
			return false, false
		}
	}
	if todo = strings.TrimSpace(inlineOf(before)) == ""; todo {
		writer.out.WriteString(strings.TrimPrefix(todoLine(checkedBox(box), ""), "- "))
		writer.open, writer.last = "", wordsBlock
	} else {
		writer.block("", wordsBlock, inlineOf(before))
	}
	part := []*html.Node{}
	flush := func() {
		writer.block("", wordsBlock, inlineOf(part))
		part = part[:0]
	}
	for _, node := range after {
		switch {
		case node.Type == html.ElementNode && (node.DataAtom == atom.Br || isCheckbox(node)):
			flush()
		case node.Type == html.ElementNode && left[node.DataAtom]:
		case node.Type == html.ElementNode && blockish[node.DataAtom]:
			flush()
			writer.element(node, "")
		default:
			part = append(part, node)
		}
	}
	flush()
	return todo, true
}

// gapBoxes says words being read leave a box out with the spaces around it
// (withoutBoxGaps): a heading's, and a list item's whose box stands in its
// formatting.
var gapBoxes bool

// boxGap is the place such a box leaves.
const boxGap = "\x00"

var (
	boxGapStart = regexp.MustCompile(`^([*~_]*)[ \t]+`)
	boxGapEnd   = regexp.MustCompile(`[ \t]+([*~_]*)$`)
)

// withoutBoxGaps is words with the places boxes left taken out with the
// spaces on each side of them, past the formatting marks next to them.
func withoutBoxGaps(words string) string {
	if !strings.Contains(words, boxGap) {
		return words
	}
	parts := strings.Split(words, boxGap)
	for index := range parts {
		if index > 0 {
			parts[index] = boxGapStart.ReplaceAllString(parts[index], "$1")
		}
		if index < len(parts)-1 {
			parts[index] = boxGapEnd.ReplaceAllString(parts[index], "$1")
		}
	}
	return strings.TrimSpace(strings.Join(parts, ""))
}
