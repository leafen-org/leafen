package canvasdoc

import (
	"cmp"
	"strings"

	"github.com/reearth/ygo/crdt"
)

// Change is one edit of a canvas, as the Web API's canvases.edit names them:
// insert_after, insert_before, replace and delete take a section's ID (a
// replace of none, everything but the title), insert_at_start and insert_at_end
// none, and rename a title's line. A rewrite, which that method has no name
// for, makes every one of its stretches at once (rewrite.go).
type Change struct {
	Operation string
	Section   string
	Blocks    []Node
	Stretches []Stretch
	// Markdown says the blocks were read from Markdown, which has code as words
	// alone (WithNames).
	Markdown bool
	// Cover is a rename's cover picture, the one the title had when none.
	Cover string
}

// Apply makes a change in a shared document within a transaction of it, so
// nobody else's edit comes between finding the section and changing it.
func Apply(fragment *crdt.YXmlFragment, txn *crdt.Transaction, change Change) error {
	blocks := change.Blocks
	switch change.Operation {
	case "rename":
		for i, child := range fragment.Children() {
			if block, ok := child.(*crdt.YXmlElement); ok && block.NodeName == Title {
				cover, _ := block.GetAttributeValue("cover")
				kept, _ := cover.(string)
				kept = cmp.Or(change.Cover, kept)
				fragment.Delete(txn, i, 1)
				fragment.InsertElement(txn, i, element(txn, titleNode(Canvas{Title: blocks, Cover: kept})))
				return nil
			}
		}
		fragment.InsertElement(txn, 0, element(txn, titleNode(Canvas{Title: blocks, Cover: change.Cover})))
		return nil
	case "rewrite":
		return rewrite(fragment, txn, change.Stretches)
	case "insert_at_start":
		insert(txn, fragment, first(fragment), blocks)
		return nil
	case "insert_at_end":
		at := fragment.Len()
		// The empty line a canvas ends with gives way to what is written there —
		// one whose words were deleted stays after it, for whoever deleted them to
		// have them back in it.
		if children := fragment.Children(); at > first(fragment) {
			if last, ok := children[at-1].(*crdt.YXmlElement); ok && last.NodeName == Paragraph && isEmpty(last) {
				at--
				if len(last.Children()) == 0 {
					fragment.Delete(txn, at, 1)
				}
			}
		}
		insert(txn, fragment, at, blocks)
		return nil
	case "replace":
		if change.Section == "" {
			from := first(fragment)
			if fragment.Len() > from {
				fragment.Delete(txn, from, fragment.Len()-from)
			}
			insert(txn, fragment, from, orLine(blocks))
			return nil
		}
	}
	place, ok := find(fragment, change.Section)
	if !ok {
		return ErrNoSection
	}
	return place.change(txn, change.Operation, blocks)
}

// first is where a canvas's blocks begin: after its title.
func first(fragment *crdt.YXmlFragment) int { return firstOf(fragment.Children()) }

// firstOf is first, of a canvas's children as they were read already.
func firstOf[Child any](children []Child) int {
	if len(children) > 0 {
		if block, ok := any(children[0]).(*crdt.YXmlElement); ok && block.NodeName == Title {
			return 1
		}
	}
	return 0
}

func isEmpty(block *crdt.YXmlElement) bool {
	for _, child := range block.Children() {
		words, ok := child.(*crdt.YXmlText)
		if !ok || words.Len() > 0 {
			return false
		}
	}
	return true
}

// place is where a section stands: its parent, its place there, and the
// parent's own place, nil for the canvas itself.
type place struct {
	parent *crdt.YXmlFragment
	name   string
	at     int
	above  *place
}

// find looks for a section by its ID, at any depth.
func find(fragment *crdt.YXmlFragment, id string) (place, bool) {
	var look func(parent *crdt.YXmlFragment, name string, above *place) (place, bool)
	look = func(parent *crdt.YXmlFragment, name string, above *place) (place, bool) {
		for i, child := range parent.Children() {
			block, ok := child.(*crdt.YXmlElement)
			if !ok {
				continue
			}
			here := place{parent: parent, name: name, at: i, above: above}
			if kept, _ := block.GetAttributeValue("id"); kept == id && id != "" {
				return here, true
			}
			if found, ok := look(&block.YXmlFragment, block.NodeName, &here); ok {
				return found, true
			}
		}
		return place{}, false
	}
	return look(fragment, "", nil)
}

// change edits beside or at the section in a place. A list's item changes
// within its list when what comes is a list of the same kind, its items
// taking the place; other blocks go beside the whole list.
func (p place) change(txn *crdt.Transaction, operation string, blocks []Node) error {
	inList := p.name == BulletList || p.name == OrderedList || p.name == TaskList
	if inList && operation != "delete" {
		if len(blocks) == 1 && blocks[0].Type == p.name {
			blocks = blocks[0].Content
		} else if operation == "replace" {
			return &BadContent{Detail: "'content' error: a list's item can only be replaced by items of the same kind of list"}
		} else {
			return p.above.change(txn, operation, blocks)
		}
	}
	if !inList && p.above != nil && operation != "delete" {
		for _, block := range blocks {
			within := map[string]string{Quote: "block quote", ListItem: "list item", TaskItem: "list item"}[p.name]
			if !holds(within, block.Type) {
				return &BadContent{Detail: "'content' error: Unsupported block type (" + slackName(block.Type) + ") within " + within}
			}
		}
	}
	// One edit after another, each within what the last put in, goes no
	// deeper than a canvas may.
	deep := depthOfBlocks(blocks)
	for above := p.above; above != nil; above = above.above {
		deep++
	}
	if operation != "delete" && deep > Deepest {
		return &BadContent{Detail: "'content' error: the blocks stand too deep in one another"}
	}
	switch operation {
	case "insert_before":
		insert(txn, p.parent, p.at, blocks)
	case "insert_after":
		insert(txn, p.parent, p.at+1, blocks)
	case "replace":
		p.parent.Delete(txn, p.at, 1)
		insert(txn, p.parent, p.at, blocks)
		p.emptied(txn)
	case "delete":
		p.parent.Delete(txn, p.at, 1)
		p.emptied(txn)
	default:
		return &BadContent{Detail: "unknown operation: " + operation}
	}
	return nil
}

// emptied keeps what a section left whole: a list without items goes, and
// anything else that must hold a block gets an empty line.
func (p place) emptied(txn *crdt.Transaction) {
	if p.parent.Len() > first(p.parent) {
		return
	}
	if p.name == BulletList || p.name == OrderedList || p.name == TaskList {
		p.above.parent.Delete(txn, p.above.at, 1)
		p.above.emptied(txn)
		return
	}
	insert(txn, p.parent, p.parent.Len(), []Node{{Type: Paragraph}})
}

// Criteria pick sections, as canvases.sections.lookup's.
type Criteria struct {
	Types    []string
	Contains string
}

// Section is one found: its ID, its block and its words.
type Section struct {
	ID    string
	Block Node
}

// SectionTypes are the types sections may be looked for by.
var SectionTypes = map[string]func(Node) bool{
	"any_header":      func(node Node) bool { return node.Type == Heading },
	"h1":              func(node Node) bool { return node.Type == Heading && level(node) == 1 },
	"h2":              func(node Node) bool { return node.Type == Heading && level(node) == 2 },
	"h3":              func(node Node) bool { return node.Type == Heading && level(node) == 3 },
	"code_block":      func(node Node) bool { return node.Type == Code },
	"horizontal_line": func(node Node) bool { return node.Type == Rule },
	"file_unfurl":     func(node Node) bool { return node.Type == File || node.Type == Image && node.Attr("file") != "" },
	"canvas_unfurl":   func(node Node) bool { return node.Type == File },
	"message_unfurl":  func(node Node) bool { return node.Type == Message },
	"user_unfurl":     func(node Node) bool { return node.Type == UserCard },
	"user_mention": func(node Node) bool {
		for _, part := range node.Content {
			if part.Type == User {
				return true
			}
		}
		return false
	},
}

// Lookup finds the sections the criteria fit — the smallest ones: a list's
// items rather than the list.
func Lookup(blocks []Node, criteria Criteria) []Section {
	found := []Section{}
	var look func(blocks []Node)
	look = func(blocks []Node) {
		for _, block := range blocks {
			switch block.Type {
			case BulletList, OrderedList, TaskList, Callout, Columns, Column, Table, TableRow, TableCell, TableHeader:
				look(block.Content)
				continue
			}
			words := block
			if block.Type == ListItem || block.Type == TaskItem {
				// An item's own line; the lists in it have items of their own.
				words = Node{Type: block.Type, Attrs: block.Attrs, Content: block.Content[:min(1, len(block.Content))]}
			}
			fits := len(criteria.Types) == 0
			for _, kind := range criteria.Types {
				fits = fits || SectionTypes[kind](block)
				if item := block.Type == ListItem || block.Type == TaskItem; item && len(words.Content) > 0 {
					fits = fits || SectionTypes[kind](words.Content[0])
				}
			}
			if fits && criteria.Contains != "" {
				fits = strings.Contains(strings.ToLower(Words([]Node{words})), strings.ToLower(criteria.Contains))
			}
			if id := block.Attr("id"); fits && id != "" {
				found = append(found, Section{ID: id, Block: block})
			}
			if block.Type == ListItem || block.Type == TaskItem {
				look(block.Content[min(1, len(block.Content)):])
			}
		}
	}
	look(blocks)
	return found
}
