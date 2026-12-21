package canvasdoc

import "github.com/reearth/ygo/crdt"

// Stretch is a part of a canvas written anew, between two of its sections
// that stay: after the section After ("" for the canvas's beginning), the
// sections Gone go and the blocks come in their place.
type Stretch struct {
	After  string
	Gone   []string
	Blocks []Node
}

// rewrite makes many stretches of a canvas, in the order they stand in it,
// one change (Apply): the canvas is gone through once to find them all,
// however many sections go, and changed a run at a time from its end, so the
// places found stay where they were. Sections nobody named — put in by
// someone else meanwhile — stay; ErrNoSection, and nothing changed, where a
// named one isn't there in its order.
func rewrite(fragment *crdt.YXmlFragment, txn *crdt.Transaction, stretches []Stretch) error {
	type run struct {
		at, gone int
		blocks   []Node
	}
	children := fragment.Children()
	at, runs := firstOf(children), []run{}
	left := len(children) - at
	// next is the place of the section of an ID from here on, -1 for none.
	next := func(id string) int {
		for i := at; i < len(children) && id != ""; i++ {
			if block, ok := children[i].(*crdt.YXmlElement); ok {
				if kept, _ := block.GetAttributeValue("id"); kept == id {
					return i
				}
			}
		}
		return -1
	}
	for _, stretch := range stretches {
		if depthOfBlocks(stretch.Blocks) > Deepest {
			return &BadContent{Detail: "'content' error: the blocks stand too deep in one another"}
		}
		if stretch.After != "" {
			if at = next(stretch.After); at < 0 {
				return ErrNoSection
			}
			at++
		}
		here := run{at: at, blocks: stretch.Blocks}
		for _, id := range stretch.Gone {
			found := next(id)
			if found < 0 {
				return ErrNoSection
			}
			if found != here.at+here.gone {
				runs = append(runs, here)
				here = run{at: found}
			}
			here.gone, at = here.gone+1, found+1
		}
		runs = append(runs, here)
	}
	for i := len(runs) - 1; i >= 0; i-- {
		if one := runs[i]; one.gone > 0 {
			fragment.Delete(txn, one.at, one.gone)
		}
		insert(txn, fragment, runs[i].at, runs[i].blocks)
		left += len(runs[i].blocks) - runs[i].gone
	}
	// A canvas keeps a line to write on.
	if left == 0 {
		insert(txn, fragment, fragment.Len(), orLine(nil))
	}
	return nil
}

// insert puts blocks in a parent at a place, together: its children are gone
// through once, however many blocks come.
func insert(txn *crdt.Transaction, parent *crdt.YXmlFragment, at int, blocks []Node) {
	made := make([]any, 0, len(blocks))
	for _, block := range blocks {
		made = append(made, element(txn, block))
	}
	insertMade(parent.Insert, txn, at, made)
}

// insertMade puts elements and words made for a parent (its Insert) there
// together, as the nodes it takes, whose type the shared document keeps to
// itself.
func insertMade[Child any](put func(*crdt.Transaction, int, ...Child), txn *crdt.Transaction, at int, made []any) {
	if len(made) == 0 {
		return
	}
	children := make([]Child, len(made))
	for i, one := range made {
		children[i] = one.(Child)
	}
	put(txn, at, children...)
}
