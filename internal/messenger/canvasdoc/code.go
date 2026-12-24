package canvasdoc

import (
	"html"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/reearth/ygo/crdt"
)

// Code is one block here, whatever it holds. In the shared document one that
// names anyone or has a link is a paragraph said to be code, its lines parted
// by breaks: a screen from before code held names takes a code block with
// anything but words in it out of the canvas, and has such a paragraph as a
// paragraph, whole (canvas/codeNames.ts).

const (
	// codeAttr says a paragraph is code; heardAttr is the screens' own, how far
	// each writer's letters went in the block it was made of.
	codeAttr  = "code"
	heardAttr = "heard"
)

// asCode is a block as it was read: code, where it is said to be.
func asCode(node Node) Node {
	if said, _ := node.Attrs[codeAttr].(bool); node.Type != Paragraph || !said {
		return node
	}
	node.Type, node.Attrs = Code, maps.Clone(node.Attrs)
	delete(node.Attrs, codeAttr)
	delete(node.Attrs, heardAttr)
	return node
}

// asKept is a block as the shared document has it: code of words alone a code
// block of one text, any other a paragraph.
func asKept(node Node) Node {
	if node.Type != Code {
		return node
	}
	words, alone := "", true
	for _, part := range node.Content {
		switch {
		case part.Type == Text && len(part.Marks) == 0:
			words += part.Text
		case part.Type == Break:
			words += "\n"
		default:
			alone = false
		}
	}
	if alone {
		node.Content = plainText(words)
		return node
	}
	node.Type, node.Attrs = Paragraph, maps.Clone(node.Attrs)
	if node.Attrs == nil {
		node.Attrs = map[string]any{}
	}
	node.Attrs[codeAttr] = true
	content := make([]Node, 0, len(node.Content))
	for _, part := range node.Content {
		if part.Type != Text {
			content = append(content, part)
			continue
		}
		for i, line := range strings.Split(part.Text, "\n") {
			if i > 0 {
				content = append(content, Node{Type: Break})
			}
			if line != "" {
				content = append(content, Node{Type: Text, Text: line, Marks: part.Marks})
			}
		}
	}
	node.Content = content
	return node
}

// codeText is code as Markdown's fence has it, and as it reads: a link by its
// words, whom it names by their IDs.
func codeText(content []Node) string {
	var words strings.Builder
	for _, part := range content {
		words.WriteString(codeWord(part))
	}
	return words.String()
}

// codeWord is one part of code as it is written.
func codeWord(part Node) string {
	switch part.Type {
	case Text:
		return part.Text
	case Break:
		return "\n"
	}
	return lineText([]Node{part})
}

// Signs of nobody's writing, between which a link in code stands in the
// Markdown a page is made of: a fence holds no links.
const linkFrom, linkWords, linkEnd = "\ue000", "\ue001", "\ue002"

var linkedWords = regexp.MustCompile(linkFrom + `(\d+)` + linkWords + `([^` + linkFrom + linkEnd + `]*)` + linkEnd)

// HTML is a canvas's blocks as a page, by what makes one of Markdown: the
// links in its code in their places.
func HTML(blocks []Node, page func(markdown string) (string, error)) (string, error) {
	hrefs := []string{}
	var signed func(blocks []Node) []Node
	signed = func(blocks []Node) []Node {
		marked := make([]Node, 0, len(blocks))
		for _, block := range blocks {
			if block.Type != Code {
				block.Content = signed(block.Content)
				marked = append(marked, block)
				continue
			}
			block.Content = slices.Clone(block.Content)
			for i, part := range block.Content {
				if href, _ := part.Marks[Link]["href"].(string); part.Type == Text && opens(href) {
					block.Content[i] = Node{Type: Text, Text: linkFrom + strconv.Itoa(len(hrefs)) + linkWords + part.Text + linkEnd}
					hrefs = append(hrefs, href)
				}
			}
			marked = append(marked, block)
		}
		return marked
	}
	written, err := page(Markdown(signed(blocks)))
	if err != nil || len(hrefs) == 0 {
		return written, err
	}
	return linkedWords.ReplaceAllStringFunc(written, func(found string) string {
		part := linkedWords.FindStringSubmatch(found)
		at, err := strconv.Atoi(part[1])
		if err != nil || at >= len(hrefs) {
			return part[2]
		}
		return `<a href="` + html.EscapeString(hrefs[at]) + `">` + part[2] + `</a>`
	}), nil
}

// WithNames are changes to a canvas's document, not made yet, of which those
// in Markdown keep the names and links the code they write over holds (renamed). It is asked before
// the transaction they are made in: the document is read here.
func WithNames(doc *crdt.Doc, changes []Change) []Change {
	if !slices.ContainsFunc(changes, func(change Change) bool {
		return change.Markdown && (change.Operation == "replace" && hasCode(change.Blocks) ||
			slices.ContainsFunc(change.Stretches, func(stretch Stretch) bool { return len(stretch.Gone) > 0 && hasCode(stretch.Blocks) }))
	}) {
		return changes
	}
	canvas, err := Read(crdt.EncodeStateAsUpdateV1(doc, nil))
	if err != nil {
		return changes
	}
	named := make([]Change, 0, len(changes))
	for _, change := range changes {
		if !change.Markdown {
			named = append(named, change)
			continue
		}
		if change.Operation == "replace" {
			gone := canvas.Blocks
			if change.Section != "" {
				gone = sectionsOf(canvas.Blocks, change.Section)
			}
			change.Blocks = renamed(change.Blocks, gone)
		}
		change.Stretches = slices.Clone(change.Stretches)
		for i, stretch := range change.Stretches {
			change.Stretches[i].Blocks = renamed(stretch.Blocks, sectionsOf(canvas.Blocks, stretch.Gone...))
		}
		named = append(named, change)
	}
	return named
}

func hasCode(blocks []Node) bool {
	return slices.ContainsFunc(blocks, func(block Node) bool { return block.Type == Code || hasCode(block.Content) })
}

// sectionsOf are the blocks of some IDs, as they stand.
func sectionsOf(blocks []Node, ids ...string) []Node {
	found := []Node{}
	for _, block := range blocks {
		if id := block.Attr("id"); id != "" && slices.Contains(ids, id) {
			found = append(found, block)
		} else {
			found = append(found, sectionsOf(block.Content, ids...)...)
		}
	}
	return found
}

// renamed is Markdown written over a canvas's blocks with the names and links
// their code held: Markdown has code as words alone, so what its writer left
// as it was would go. Whom the code named is found again by its ID, a link by
// its words, where they stand once in both.
func renamed(blocks, gone []Node) []Node {
	names, was := []Node{}, ""
	var gather func(blocks []Node)
	gather = func(blocks []Node) {
		for _, block := range blocks {
			if block.Type != Code {
				gather(block.Content)
				continue
			}
			was += codeText(block.Content) + "\n"
			for _, part := range block.Content {
				if part.Type != Break && (part.Type != Text || len(part.Marks) > 0) {
					names = append(names, part)
				}
			}
		}
	}
	gather(gone)
	if len(names) == 0 {
		return blocks
	}
	now := ""
	var read func(blocks []Node)
	read = func(blocks []Node) {
		for _, block := range blocks {
			if block.Type == Code {
				now += codeText(block.Content) + "\n"
			} else {
				read(block.Content)
			}
		}
	}
	read(blocks)
	var give func(blocks []Node) []Node
	give = func(blocks []Node) []Node {
		given := make([]Node, 0, len(blocks))
		for _, block := range blocks {
			if block.Type != Code {
				block.Content = give(block.Content)
				given = append(given, block)
				continue
			}
			rest, content, left := codeText(block.Content), []Node{}, []Node{}
			for _, name := range names {
				word := codeWord(name)
				at := strings.Index(rest, word)
				if at < 0 || !strings.HasPrefix(word, "<") && (strings.Count(was, word) != 1 || strings.Count(now, word) != 1) {
					left = append(left, name)
					continue
				}
				content = append(append(content, plainText(rest[:at])...), name)
				rest = rest[at+len(word):]
			}
			block.Content, names = append(content, plainText(rest)...), left
			given = append(given, block)
		}
		return given
	}
	return give(blocks)
}
