package app

import "github.com/reearth/ygo/crdt"

// structuralOrderView keeps the block order of each parent a change works
// in: read from the document and checked once, then kept as the change
// inserts and deletes there (2026-10-15: read and checked again for every
// block an agent's 500-block batch added, each batch slower as the page
// grew, holding the one write connection). A parent whose order changes
// any other way is read again.
type structuralOrderView struct {
	doc    *crdt.Doc
	orders map[string]*structuralOrderEntry
}

type structuralOrderEntry struct {
	ids  []string
	seen map[string]struct{}
	// last is where the last block asked for stood.
	last int
}

func newStructuralOrderView(doc *crdt.Doc) *structuralOrderView {
	return &structuralOrderView{doc: doc, orders: map[string]*structuralOrderEntry{}}
}

func (view *structuralOrderView) entry(parentID string) (*structuralOrderEntry, error) {
	if entry := view.orders[parentID]; entry != nil {
		return entry, nil
	}
	ids, err := structuralOrder(view.doc, parentID)
	if err != nil {
		return nil, err
	}
	entry := &structuralOrderEntry{ids: ids, seen: make(map[string]struct{}, len(ids))}
	for _, id := range ids {
		entry.seen[id] = struct{}{}
	}
	view.orders[parentID] = entry
	return entry, nil
}

// indexOf is where a block stands in its parent's order; -1 when it isn't
// there. Blocks taken out one after another stand beside each other, so it
// is looked for there first; an anchor is most often near the end (blocks
// appended), so the order is searched from there.
func (view *structuralOrderView) indexOf(parentID, blockID string) (int, error) {
	entry, err := view.entry(parentID)
	if err != nil {
		return -1, err
	}
	if _, found := entry.seen[blockID]; !found {
		return -1, nil
	}
	for index := entry.last; index >= 0 && index >= entry.last-1; index-- {
		if index < len(entry.ids) && entry.ids[index] == blockID {
			entry.last = index
			return index, nil
		}
	}
	for index := len(entry.ids) - 1; index >= 0; index-- {
		if entry.ids[index] == blockID {
			entry.last = index
			return index, nil
		}
	}
	return -1, nil
}

// insert puts a new block into its parent's order after another, or first.
func (view *structuralOrderView) insert(blockID, parentID string, afterID *string) error {
	entry, err := view.entry(parentID)
	if err != nil {
		return err
	}
	if _, duplicate := entry.seen[blockID]; duplicate {
		return graphStructureAuthorityError()
	}
	insertAt := 0
	if afterID != nil {
		after, err := view.indexOf(parentID, *afterID)
		if err != nil {
			return err
		}
		if after < 0 {
			return graphInputError(errorCodeGraphReferenceInvalid, "Block order anchor not found.")
		}
		insertAt = after + 1
	}
	view.doc.Transact(func(txn *crdt.Transaction) {
		txn.GetArray(blockOrderRoot(parentID)).Insert(txn, insertAt, []any{blockID})
	})
	entry.ids = append(entry.ids, "")
	copy(entry.ids[insertAt+1:], entry.ids[insertAt:])
	entry.ids[insertAt] = blockID
	entry.seen[blockID] = struct{}{}
	return nil
}

// removed says the block at an index left its parent's order.
func (view *structuralOrderView) removed(parentID string, index int) {
	entry := view.orders[parentID]
	if entry == nil || index < 0 || index >= len(entry.ids) {
		delete(view.orders, parentID)
		return
	}
	delete(entry.seen, entry.ids[index])
	entry.ids = append(entry.ids[:index], entry.ids[index+1:]...)
}

// forget has the parents' orders read again when next asked.
func (view *structuralOrderView) forget(parentIDs ...string) {
	for _, parentID := range parentIDs {
		delete(view.orders, parentID)
	}
}
