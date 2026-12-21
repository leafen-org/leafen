package canvasdoc

import (
	"errors"

	"github.com/reearth/ygo/crdt"
)

// Size is how large a canvas's document is as what reads it goes through
// it: how many blocks stand one in the other at its deepest, and how many
// blocks and lines of words it has.
type Size struct {
	Deep  int
	Parts int
}

const (
	// Deepest is how many blocks may stand one in the other in a canvas:
	// far past what a person makes (a list's line within another is two),
	// and few enough that what goes through them by calling itself — every
	// reader of a canvas here — never nears the end of its stack, which
	// would end the whole server.
	Deepest = 200
	// MostParts is how many blocks and lines of words one takes from the
	// screens.
	MostParts = 500_000
)

// ErrTooDeep is a document whose blocks stand deeper in one another than
// Deepest: no editor of ours writes one.
var ErrTooDeep = errors.New("canvasdoc: the blocks stand too deep in one another")

// Added is the most a change sent may add to a document's size, read from
// its bytes without taking it: a block or line of words more for each it
// makes, and as much deeper as it makes blocks others may stand in. Words
// typed into a line make it no larger, however many.
func Added(change []byte) (Size, error) {
	types, elements, err := crdt.UpdateTypesV1(change)
	return Size{Deep: elements, Parts: types}, err
}

// Grown is the most a size may come to by a change adding at most more.
func (size Size) Grown(more Size) Size {
	return Size{Deep: size.Deep + more.Deep, Parts: size.Parts + more.Parts}
}

// Fits says whether a canvas may be so large.
func (size Size) Fits() bool { return size.Deep <= Deepest && size.Parts <= MostParts }

// Measure is the size of a document nothing else is changing meanwhile. It
// goes through it without calling itself, and no further than is too deep.
func Measure(doc *crdt.Doc) Size {
	type step struct {
		within *crdt.YXmlFragment
		deep   int
	}
	size := Size{}
	left := []step{{doc.GetXmlFragment(Fragment), 0}}
	for len(left) > 0 {
		here := left[len(left)-1]
		left = left[:len(left)-1]
		for _, child := range here.within.Children() {
			size.Parts++
			block, ok := child.(*crdt.YXmlElement)
			if !ok {
				continue
			}
			size.Deep = max(size.Deep, here.deep+1)
			if size.Deep > Deepest {
				return size
			}
			left = append(left, step{&block.YXmlFragment, here.deep + 1})
		}
	}
	return size
}

// MeasureWith is the size a document would have with a change made, tried
// on a copy of it: what of the change waits for something to stand on counts
// as if all of it stood under the deepest.
func MeasureWith(state, change []byte) (Size, error) {
	doc := crdt.New()
	if err := crdt.ApplyUpdateV1(doc, state, nil); err != nil {
		return Size{}, err
	}
	if err := crdt.ApplyUpdateV1(doc, change, nil); err != nil {
		return Size{}, err
	}
	size, waiting := Measure(doc), doc.PendingStats().Items
	return Size{Deep: size.Deep + waiting, Parts: size.Parts + waiting}, nil
}

// depthOfBlocks is how many of some blocks stand one in the other.
func depthOfBlocks(blocks []Node) int {
	deep := 0
	for _, block := range blocks {
		if block.Type != Text {
			deep = max(deep, 1+depthOfBlocks(block.Content))
		}
	}
	return deep
}
