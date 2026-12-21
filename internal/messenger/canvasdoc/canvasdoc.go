// Package canvasdoc is a canvas's document: a title and blocks, kept as the
// shared (Yjs) document its screens edit together, and written as the
// Markdown Slack's Web API gives and takes.
//
// The shared document is one XML fragment (Fragment) whose elements are the
// editor's blocks by their names (Title, Paragraph …), their settings its
// attributes and their words its formatted texts — the shape the editor's
// own Yjs binding writes, so a canvas written here and one written on the
// screen are the same document.
package canvasdoc

import (
	"crypto/rand"
	"slices"
	"strings"

	"github.com/reearth/ygo/crdt"
)

// Fragment is the shared document's XML fragment the editor binds to.
const Fragment = "canvas"

// The blocks of a canvas, by the editor's names.
const (
	Title       = "title"
	Paragraph   = "paragraph"
	Heading     = "heading"
	BulletList  = "bulletList"
	OrderedList = "orderedList"
	ListItem    = "listItem"
	TaskList    = "taskList"
	TaskItem    = "taskItem"
	Quote       = "blockquote"
	Callout     = "callout"
	Code        = "codeBlock"
	Rule        = "horizontalRule"
	Table       = "table"
	TableRow    = "tableRow"
	TableHeader = "tableHeader"
	TableCell   = "tableCell"
	Columns     = "columns"
	Column      = "column"
	Image       = "image"
	// File is a file or another canvas standing as a card, by its ID;
	// UserCard a person's and Message a message's; Bookmark a web page's.
	File     = "file"
	UserCard = "userCard"
	Message  = "message"
	Bookmark = "bookmark"
)

// What a line of words holds, by the editor's names.
const (
	Text    = "text"
	Break   = "hardBreak"
	User    = "mention"
	Channel = "channel"
	Emoji   = "emoji"
	Date    = "date"
)

// The formats words take, by the editor's names.
const (
	Bold      = "bold"
	Italic    = "italic"
	Underline = "underline"
	Strike    = "strike"
	Span      = "code"
	Link      = "link"
)

// Node is a block or a part of a line of a canvas: its name, its settings
// (a block's own ID among them), what it holds, and — for text — the words
// and their formats, a link's with its address.
type Node struct {
	Type    string
	Attrs   map[string]any
	Content []Node
	Text    string
	Marks   map[string]map[string]any
}

// Attr is a setting as text, "" when the node has none of it.
func (node Node) Attr(name string) string {
	value, _ := node.Attrs[name].(string)
	return value
}

// Canvas is a whole document: its title's line, the file over it (its
// cover's ID, "" for none) and its blocks.
type Canvas struct {
	Title  []Node
	Cover  string
	Blocks []Node
}

// Files are the IDs of the files a canvas's blocks show: its pictures, its
// cards and its cover.
func Files(canvas Canvas) []string {
	found := []string{}
	if canvas.Cover != "" {
		found = append(found, canvas.Cover)
	}
	var gather func(blocks []Node)
	gather = func(blocks []Node) {
		for _, block := range blocks {
			if id := block.Attr("file"); id != "" {
				found = append(found, id)
			}
			gather(block.Content)
		}
	}
	gather(canvas.Blocks)
	return found
}

// sectionBlocks are the blocks that are sections — that have an ID of their
// own, by which the Web API changes them and a link leads to them.
var sectionBlocks = map[string]bool{Paragraph: true, Heading: true, BulletList: true, OrderedList: true, TaskList: true, ListItem: true, TaskItem: true,
	Quote: true, Callout: true, Code: true, Rule: true, Table: true, Columns: true, Image: true, File: true, UserCard: true, Message: true, Bookmark: true}

// Sections are the IDs of a canvas's sections, those within others too.
func Sections(blocks []Node) map[string]bool {
	found := map[string]bool{}
	var gather func(blocks []Node)
	gather = func(blocks []Node) {
		for _, block := range blocks {
			if id := block.Attr("id"); id != "" {
				found[id] = true
			}
			gather(block.Content)
		}
	}
	gather(blocks)
	return found
}

// newID makes a section's ID, the letters the editor makes its own of.
func newID() string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	bytes := make([]byte, 20)
	_, _ = rand.Read(bytes)
	for i := range bytes {
		bytes[i] = letters[int(bytes[i])%len(letters)]
	}
	return string(bytes)
}

// NewID is a fresh section's ID, for a block put in by an edit that later
// edits follow.
func NewID() string { return newID() }

// New writes a canvas as a shared document's first state. A canvas always
// has a title line and a line to write on, so that no two screens opening an
// empty one each write them.
func New(canvas Canvas) ([]byte, error) {
	doc := crdt.New()
	fragment := doc.GetXmlFragment(Fragment)
	blocks := canvas.Blocks
	if len(blocks) == 0 {
		blocks = []Node{{Type: Paragraph}}
	}
	doc.Transact(func(txn *crdt.Transaction) {
		insert(txn, fragment, 0, append([]Node{titleNode(canvas)}, blocks...))
	})
	return crdt.EncodeStateAsUpdateV1(doc, nil), nil
}

func titleNode(canvas Canvas) Node {
	title := Node{Type: Title, Content: canvas.Title}
	if canvas.Cover != "" {
		title.Attrs = map[string]any{"cover": canvas.Cover}
	}
	return title
}

// element makes a node the shared document's element, not yet in it.
func element(txn *crdt.Transaction, node Node) *crdt.YXmlElement {
	made := crdt.NewYXmlElement(node.Type)
	for name, value := range node.Attrs {
		if value != nil && name != "id" {
			made.SetAttributeValue(txn, name, value)
		}
	}
	if sectionBlocks[node.Type] {
		id := node.Attr("id")
		if id == "" {
			id = newID()
		}
		made.SetAttributeValue(txn, "id", id)
	}
	within := []any{}
	for i := 0; i < len(node.Content); {
		if child := node.Content[i]; child.Type != Text {
			within = append(within, element(txn, child))
			i++
			continue
		}
		// The texts next to one another are one shared text, each run with
		// exactly its own formats.
		runs := []crdt.Delta{}
		for ; i < len(node.Content) && node.Content[i].Type == Text; i++ {
			formats := crdt.Attributes{}
			for name, settings := range node.Content[i].Marks {
				if settings == nil {
					settings = map[string]any{}
				}
				formats[name] = settings
			}
			runs = append(runs, crdt.Delta{Op: crdt.DeltaOpInsert, Insert: node.Content[i].Text, Attributes: formats})
		}
		words := crdt.NewYXmlText()
		words.ApplyDelta(txn, runs)
		within = append(within, words)
	}
	insertMade(made.Insert, txn, 0, within)
	return made
}

// Read reads a shared document's state, as New or the editor wrote it. One
// nested deeper than they write is refused here (ErrTooDeep), so whatever
// goes through a canvas read may call itself at each block within another.
func Read(state []byte) (Canvas, error) {
	doc := crdt.New()
	if err := crdt.ApplyUpdateV1(doc, state, nil); err != nil {
		return Canvas{}, err
	}
	if Measure(doc).Deep > Deepest {
		return Canvas{}, ErrTooDeep
	}
	canvas := Canvas{}
	for _, child := range doc.GetXmlFragment(Fragment).Children() {
		block, ok := child.(*crdt.YXmlElement)
		if !ok {
			continue
		}
		node := read(block)
		if node.Type == Title {
			canvas.Title, canvas.Cover = append(canvas.Title, node.Content...), node.Attr("cover")
		} else {
			canvas.Blocks = append(canvas.Blocks, node)
		}
	}
	return canvas, nil
}

func read(block *crdt.YXmlElement) Node {
	node := Node{Type: block.NodeName, Attrs: block.GetAttributeValues()}
	for _, child := range block.Children() {
		switch part := child.(type) {
		case *crdt.YXmlElement:
			node.Content = append(node.Content, read(part))
		case *crdt.YXmlText:
			for _, run := range part.ToDelta() {
				words, ok := run.Insert.(string)
				if !ok || words == "" {
					continue
				}
				text := Node{Type: Text, Text: words}
				for name, settings := range run.Attributes {
					// The binding writes a format that may stand twice on the same
					// words with a mark of its own after its name.
					name, _, _ = strings.Cut(name, "--")
					if text.Marks == nil {
						text.Marks = map[string]map[string]any{}
					}
					kept, _ := settings.(map[string]any)
					text.Marks[name] = kept
				}
				node.Content = append(node.Content, text)
			}
		}
	}
	return node
}

// Fresh are blocks with no IDs of their own yet, for a copy of them.
func Fresh(blocks []Node) []Node {
	fresh := make([]Node, 0, len(blocks))
	for _, block := range blocks {
		attrs := map[string]any{}
		for name, value := range block.Attrs {
			if name != "id" {
				attrs[name] = value
			}
		}
		block.Attrs, block.Content = attrs, Fresh(block.Content)
		fresh = append(fresh, block)
	}
	return fresh
}

// JSON is a canvas's blocks as the editor's own JSON, for a screen to show
// them without the shared document.
func JSON(blocks []Node) []map[string]any {
	list := []map[string]any{}
	for _, block := range blocks {
		one := map[string]any{"type": block.Type}
		if block.Type == Text {
			one["text"] = block.Text
			marks := []map[string]any{}
			for name, settings := range block.Marks {
				marks = append(marks, map[string]any{"type": name, "attrs": settings})
			}
			slices.SortFunc(marks, func(a, b map[string]any) int { return strings.Compare(a["type"].(string), b["type"].(string)) })
			if len(marks) > 0 {
				one["marks"] = marks
			}
		}
		if len(block.Attrs) > 0 {
			one["attrs"] = block.Attrs
		}
		if len(block.Content) > 0 {
			one["content"] = JSON(block.Content)
		}
		list = append(list, one)
	}
	return list
}
