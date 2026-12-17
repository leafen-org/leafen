package app

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copy of several blocks at once (block_move_roots.go) lands them
// together, in the order it names them, each right after the copy of the
// one before it. The first lands where a copy of it alone would: after the
// block a paste names, at the end of another page, or, duplicated on its
// own page, after the last of them under its parent — the copies of those
// under one parent following it together, as the editor's duplicate places
// them (two lines duplicated read A, B, A copy, B copy). Each landing after
// its own block, or each after the block a paste names, they came apart or
// in reverse.

// blockCopySpot is where a copied block lands: inside the copy of its
// parent, after the copies already there; one of the blocks the copy takes
// where the copy puts them.
func blockCopySpot(
	app core.App, job storedBlockMoveJob, placement blockMovePlacement, rank map[string]int,
	source *structuralMetadataView, target *blockMoveDocument, item storedBlockMoveItem,
) (string, *string, error) {
	parentID, err := blockCopyTargetParentID(app, job.ID, item)
	if err != nil {
		return "", nil, err
	}
	after, err := target.last(parentID)
	if err != nil || item.Depth != 0 {
		return parentID, after, err
	}
	if placement.CopyChildrenParent != "" {
		return nativeBlockCopyRootSpot(app, job, target.doc, placement)
	}
	if placement.CopyPlaced {
		if parentID, after, err = pastedBlockCopySpot(target.doc, placement, parentID, after); err != nil {
			return "", nil, err
		}
	}
	duplicate := job.SourcePageID == job.DestinationPageID && !placement.CopyPlaced
	if duplicate {
		// A copy on its own page is a duplicate: it sits right after the
		// original, under the same parent.
		own, _, err := source.get(item.BlockID)
		if err != nil {
			return "", nil, err
		}
		sourceID := item.BlockID
		parentID, after = own.ParentID, &sourceID
	}
	if len(placement.Roots) > 1 {
		return blockCopyRootSpot(app, job.ID, placement.Roots, rank, source, target, item, parentID, after, duplicate)
	}
	return parentID, after, nil
}

// blockCopyRootsInOrder is the next window of a copy of several, in the
// order it names its blocks, while any of them is left to copy: by their
// places alone, two under different parents could come in another order.
func blockCopyRootsInOrder(app core.App, job storedBlockMoveJob, items []storedBlockMoveItem) ([]storedBlockMoveItem, error) {
	if len(items) == 0 || items[0].Depth != 0 {
		return items, nil
	}
	placement, err := loadBlockMovePlacement(app, job.ID)
	if err != nil || len(placement.Roots) < 2 {
		return items, err
	}
	roots := []storedBlockMoveItem{}
	if err := app.DB().NewQuery(`
		SELECT [[job_id]],[[block_id]],[[target_block_id]],[[parent_id]],[[position]],[[depth]],
			[[discovery_cursor]],[[discovered]],[[moved]]
		FROM {{leafen_block_move_items}}
		WHERE [[job_id]]={:jobId} AND [[moved]]=0 AND [[depth]]=0
		LIMIT {:limit}
	`).Bind(dbx.Params{"jobId": job.ID, "limit": len(placement.Roots)}).All(&roots); err != nil {
		return nil, err
	}
	rank := blockCopyRootRanks(placement.Roots)
	slices.SortStableFunc(roots, func(left, right storedBlockMoveItem) int {
		return rank[left.BlockID] - rank[right.BlockID]
	})
	return roots, nil
}

// blockCopyRootRanks is each block's place in the order a copy of several
// names them.
func blockCopyRootRanks(roots []string) map[string]int {
	rank := make(map[string]int, len(roots))
	for index, root := range roots {
		rank[root] = index
	}
	return rank
}

// blockCopyRootSpot is where one of the blocks a copy of several takes
// lands, given where a copy of it alone would (parentID, after); source
// reads the page they come from, target the page they go to.
func blockCopyRootSpot(
	app core.App, jobID string, roots []string, rank map[string]int, source *structuralMetadataView, target *blockMoveDocument,
	item storedBlockMoveItem, parentID string, after *string, duplicate bool,
) (string, *string, error) {
	index, named := rank[item.BlockID]
	own, _, err := source.get(item.BlockID)
	if err != nil || !named {
		return parentID, after, err
	}
	if index > 0 {
		previous := roots[index-1]
		together := true
		if duplicate {
			// A duplicate follows the one before it under the same parent only.
			before, _, err := source.get(previous)
			if err != nil {
				return "", nil, err
			}
			together = before.ParentID == own.ParentID
		}
		if together {
			copied, err := blockCopyRootCopy(app, jobID, previous)
			if err != nil {
				return "", nil, err
			}
			if landed, stands, err := target.metadata.get(copied); err != nil || stands {
				return landed.ParentID, &copied, err
			}
		}
	}
	if !duplicate {
		return parentID, after, nil
	}
	// The first under its parent goes after the last of them there.
	for last := len(roots) - 1; last > index; last-- {
		other, _, err := source.get(roots[last])
		if err != nil {
			return "", nil, err
		}
		if other.ParentID == own.ParentID {
			lastID := roots[last]
			return own.ParentID, &lastID, nil
		}
	}
	return parentID, after, nil
}

// blockCopyRootCopy is the copy a copy of several made of one of its
// blocks, "" while it has made none.
func blockCopyRootCopy(app core.App, jobID, blockID string) (string, error) {
	copied := ""
	err := app.DB().NewQuery(`
		SELECT [[target_block_id]] FROM {{leafen_block_move_items}}
		WHERE [[job_id]]={:jobId} AND [[block_id]]={:blockId} AND [[moved]]=1
	`).Bind(dbx.Params{"jobId": jobID, "blockId": blockID}).Row(&copied)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return copied, err
}
