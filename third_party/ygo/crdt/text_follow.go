package crdt

import (
	"cmp"
	"maps"
	"slices"
	"sort"
)

// The characters of a text copied into another document, told apart from those
// that come into the text after: each by its ID, which a deletion leaves in its
// place. An application that moves a text to another document — copying its
// characters there and deleting them here — finds with these what a peer that
// hadn't heard of the move typed meanwhile, where it belongs in the copy, and
// what of the copied characters it deleted. (Leafen fork.)

// TextSpan is a run of a text's characters with IDs in a row, in UTF-16 units.
type TextSpan struct {
	ID  ID
	Len int
}

// TextSpans is the IDs of the characters a text shows, in its order.
func TextSpans(txt *YText) []TextSpan {
	defer txt.readLocked()()
	spans := []TextSpan{}
	for item := txt.start; item != nil; item = item.Right {
		if item.Deleted || !item.Content.IsCountable() {
			continue
		}
		if last := len(spans) - 1; last >= 0 && spans[last].ID.Client == item.ID.Client &&
			spans[last].ID.Clock+uint64(spans[last].Len) == item.ID.Clock {
			spans[last].Len += item.Content.Len()
			continue
		}
		spans = append(spans, TextSpan{ID: item.ID, Len: item.Content.Len()})
	}
	return spans
}

// TextPiece is a string or an embed a text shows: its characters' IDs, the
// formatting it has there, and the character of those asked about that stands
// nearest before it, shown or deleted since; nil where none does.
type TextPiece struct {
	Span       TextSpan
	Insert     any
	Attributes Attributes
	After      *ID
}

// TextPiecesBut is what a text shows but the characters known names, each piece
// of one item, in the text's order.
func TextPiecesBut(txt *YText, known *IDSet) []TextPiece {
	defer txt.readLocked()()
	pieces, attributes := []TextPiece{}, Attributes{}
	var after *ID
	for item := txt.start; item != nil; item = item.Right {
		if !item.Content.IsCountable() {
			if format, ok := item.Content.(*ContentFormat); ok && !item.Deleted {
				updateAttr(attributes, format)
			}
			// What GC left of a deleted string is not countable, and keeps its IDs.
			if last, held := lastOf(known, item); held {
				after = &last
			}
			continue
		}
		last, held := lastOf(known, item)
		if held {
			after = &last
		}
		if item.Deleted || held {
			continue
		}
		piece := TextPiece{Span: TextSpan{ID: item.ID, Len: item.Content.Len()}, After: after}
		if len(attributes) > 0 {
			piece.Attributes = maps.Clone(attributes)
		}
		switch content := item.Content.(type) {
		case *ContentString:
			piece.Insert = content.Str
		case *ContentEmbed:
			piece.Insert = content.Val
		default:
			continue
		}
		pieces = append(pieces, piece)
	}
	return pieces
}

// lastOf is the last of the item's IDs that set names.
func lastOf(set *IDSet, item *Item) (ID, bool) {
	begins, ends := item.ID.Clock, item.ID.Clock+uint64(item.Content.Len())
	ranges := set.rangesOf(item.ID.Client)
	// The last range that begins before the item ends.
	at := sort.Search(len(ranges), func(index int) bool { return ranges[index].Clock >= ends }) - 1
	if at < 0 || ranges[at].Clock+ranges[at].Len <= begins {
		return ID{}, false
	}
	return ID{Client: item.ID.Client, Clock: min(ranges[at].Clock+ranges[at].Len, ends) - 1}, true
}

// rangesOf is the set's ranges of a client in order, its own and not a copy.
func (s *IDSet) rangesOf(client ClientID) []IDRange {
	if ranges, ok := s.clients[client]; ok {
		return ranges.getIDs()
	}
	return nil
}

// TextIndexesAfter is, for each character of ids, the index right after it in a
// text, or where it stood once it is deleted; -1 where the text doesn't hold it.
func TextIndexesAfter(txt *YText, ids []ID) []int {
	indexes, order := make([]int, len(ids)), make([]int, len(ids))
	for at := range ids {
		indexes[at], order[at] = -1, at
	}
	compare := func(one, other ID) int {
		return cmp.Or(cmp.Compare(one.Client, other.Client), cmp.Compare(one.Clock, other.Clock))
	}
	slices.SortFunc(order, func(one, other int) int { return compare(ids[one], ids[other]) })
	defer txt.readLocked()()
	index := 0
	for item := txt.start; item != nil; item = item.Right {
		shown, ends := !item.Deleted && item.Content.IsCountable(), item.ID.Clock+uint64(item.Content.Len())
		from := sort.Search(len(order), func(at int) bool { return compare(ids[order[at]], item.ID) >= 0 })
		for ; from < len(order) && ids[order[from]].Client == item.ID.Client && ids[order[from]].Clock < ends; from++ {
			indexes[order[from]] = index
			if shown {
				indexes[order[from]] += int(ids[order[from]].Clock-item.ID.Clock) + 1
			}
		}
		if shown {
			index += item.Content.Len()
		}
	}
	return indexes
}

// DeleteTextIDs deletes the characters ids names of those the text shows, and
// says how many went. Must be called from inside a Transact callback.
func DeleteTextIDs(txn *Transaction, txt *YText, ids *IDSet) int {
	type stretch struct{ index, length int }
	stretches, index := []stretch{}, 0
	for item := txt.start; item != nil; item = item.Right {
		if item.Deleted || !item.Content.IsCountable() {
			continue
		}
		begins, length := item.ID.Clock, item.Content.Len()
		ranges := ids.rangesOf(item.ID.Client)
		first := sort.Search(len(ranges), func(at int) bool { return ranges[at].Clock+ranges[at].Len > begins })
		for _, held := range ranges[first:] {
			from, to := max(held.Clock, begins), min(held.Clock+held.Len, begins+uint64(length))
			if from >= to {
				break
			}
			at := index + int(from-begins)
			if last := len(stretches) - 1; last >= 0 && stretches[last].index+stretches[last].length == at {
				stretches[last].length += int(to - from)
			} else {
				stretches = append(stretches, stretch{index: at, length: int(to - from)})
			}
		}
		index += length
	}
	deleted := 0
	for at := len(stretches) - 1; at >= 0; at-- {
		txt.Delete(txn, stretches[at].index, stretches[at].length)
		deleted += stretches[at].length
	}
	return deleted
}

// readLocked holds the text's document for reading and gives what lets it go.
func (txt *YText) readLocked() func() {
	doc := txt.doc
	if doc == nil {
		return func() {}
	}
	doc.mu.RLock()
	return doc.mu.RUnlock
}
