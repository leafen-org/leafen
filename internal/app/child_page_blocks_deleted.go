package app

// childPageChangeParents is where a change has put the blocks it places, up
// to each of its operations: the parent each block it writes or moves takes,
// at the top for none, as the body applies them in order
// (applyStructuralGraphMutation). A deletion then takes only the blocks still
// inside the block it deletes, so a sub-page block the same change moved out
// of a deleted block stays with its page, as the body keeps the block (a
// page's Markdown writing a page tag out of a quote or list it leaves out,
// seen 2026-11-17: the block stayed in the body, its page went to the trash
// with no "would delete" refusal). A block moved into one later deleted goes
// with it.
type childPageChangeParents map[string]string

// note takes the parent an operation gives a block.
func (parents childPageChangeParents) note(operation graphOperation) {
	parentOf := func(parentID *string) string {
		if parentID == nil {
			return ""
		}
		return *parentID
	}
	switch {
	case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
		parents[operation.Block.ID] = parentOf(operation.Block.ParentID)
	case operation.Kind == graphOperationKindMoveBlock && operation.Move != nil:
		parents[operation.Move.BlockID] = parentOf(operation.Move.ParentID)
	}
}

// deleted is the blocks a deletion of root takes with it, each as the change
// has left it so far (under the parent it now has); those leave the body for
// the operations after it. The body is not copied for each deletion, and
// looked over whole only for a block with blocks under it.
func (parents childPageChangeParents) deleted(
	view *structuralMetadataView, root string,
) (map[string]structuralBlockMetadata, []string, error) {
	whole, err := view.all()
	if err != nil {
		return nil, nil, err
	}
	standing := func(id string, entry structuralBlockMetadata) (structuralBlockMetadata, bool) {
		parent, placed := parents[id]
		if placed && parent == childPageChangeDeleted {
			return entry, false
		}
		if placed {
			entry.ParentID = parent
		}
		return entry, true
	}
	if entry, exists := whole[root]; !exists {
		return nil, nil, nil
	} else if _, stands := standing(root, entry); !stands {
		return nil, nil, nil
	}
	// Nothing under it — none of the blocks the body holds under it left there
	// by the change, none the change moved there — is seen without looking
	// over the whole body: what the change placed is few.
	inBody, err := view.subtree(root)
	if err != nil {
		return nil, nil, err
	}
	under := false
	for _, id := range inBody[1:] {
		if entry, stands := standing(id, whole[id]); stands && entry.ParentID == root {
			under = true
			break
		}
	}
	for id, parent := range parents {
		if _, exists := whole[id]; under || exists && parent == root {
			under = true
			break
		}
	}
	ids := []string{root}
	if under {
		ids = structuralSubtreeOf(func(yield func(string, string) bool) {
			for id, entry := range whole {
				if entry, stands := standing(id, entry); stands && !yield(id, entry.ParentID) {
					return
				}
			}
		}, root)
	}
	taken := make(map[string]structuralBlockMetadata, len(ids))
	for _, id := range ids {
		taken[id], _ = standing(id, whole[id])
	}
	for _, id := range ids {
		parents[id] = childPageChangeDeleted
	}
	return taken, ids, nil
}

// childPageChangeDeleted marks a block an earlier deletion of the change
// took; no block's ID is it.
const childPageChangeDeleted = "\x00deleted"
