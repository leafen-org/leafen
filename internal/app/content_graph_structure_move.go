package app

import "github.com/reearth/ygo/crdt"

// A block already in an order moves by itself: it leaves its place and takes
// its new one, and one that already stands where it is put stays as it is.
// Within a parent the whole order was written again for each move, and the
// order read and checked again: a 10,000-block page coming in through a
// workspace move puts each block after the one before it a second time, and
// each did that (2026-12-21: 20 GB of the 54 GB a 512 MiB server took in
// for such a page, which ended it). The order is read once for the change
// and kept as its blocks move (structuralOrderView).

// move puts a block from its parent's order into its new parent's, after
// another or first.
func (view *structuralOrderView) move(blockID, oldParent, newParent string, afterID *string) error {
	from, err := view.indexOf(oldParent, blockID)
	if err != nil {
		return err
	}
	if from < 0 {
		return graphStructureAuthorityError()
	}
	to := 0
	if afterID != nil {
		after := -1
		if *afterID != blockID {
			if after, err = view.indexOf(newParent, *afterID); err != nil {
				return err
			}
		}
		if after < 0 {
			return graphInputError(errorCodeGraphReferenceInvalid, "Block order anchor not found.")
		}
		to = after + 1
		// Within its parent, its place counts without the block itself.
		if oldParent == newParent && after > from {
			to = after
		}
	}
	if oldParent == newParent && to == from {
		return nil
	}
	view.doc.Transact(func(txn *crdt.Transaction) {
		txn.GetArray(blockOrderRoot(oldParent)).Delete(txn, from, 1)
		txn.GetArray(blockOrderRoot(newParent)).Insert(txn, to, []any{blockID})
	})
	view.removed(oldParent, from)
	entry, err := view.entry(newParent)
	if err != nil {
		return err
	}
	if _, kept := entry.seen[blockID]; kept {
		// The entry was read anew after the block was put in.
		return nil
	}
	entry.ids = append(entry.ids, "")
	copy(entry.ids[to+1:], entry.ids[to:])
	entry.ids[to] = blockID
	entry.seen[blockID] = struct{}{}
	return nil
}
