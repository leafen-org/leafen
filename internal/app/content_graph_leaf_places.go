package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block that takes no blocks under it (graphLeafBlockTypes: a divider, a
// picture, a file, code, a breadcrumb, a link to a page, a sub-page's or a
// database's block, a table's row…) gets none added by a content change sent
// to its page (POST /pages/{id}/content-graph/mutations, the editor's and an
// agent's) either, as the public API's append refuses one
// (notionLeafBlockRefusal) and the editor offers none: a block a change
// makes or moves under one that holds none is refused, saying to put it
// after that block instead. A block made in the same change comes with what
// the change puts in it — a copy keeps what its original holds, a
// duplicate, a paste or a page's copy alike — and one that holds blocks
// already, from before this rule or turned into such a type, holding them,
// goes on taking them as it shows them, under it (a line added after one of
// them, one pasted or dropped there); a block comes back under one where
// its page's history had it (an undo of its move or its deletion).

// refuseBlocksUnderLeafBlocks refuses the first block a content change sent
// to the page makes or moves under a block there before it that takes none.
// It is the change's own, as it comes in: what the server writes itself — a
// page's copy, an import, a version brought back — keeps the blocks as they
// stood.
func refuseBlocksUnderLeafBlocks(app core.App, pageID string, input graphMutationInput) error {
	type placed struct {
		index             int
		field, id, parent string
	}
	under, written, asked := []placed{}, map[string]string{}, map[string]struct{}{}
	for index, operation := range input.Operations {
		place := placed{index: index, field: "block"}
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
			place.id, place.parent = operation.Block.ID, graphOptionalID(operation.Block.ParentID)
			written[operation.Block.ID] = operation.Block.Type
		case operation.Kind == graphOperationKindMoveBlock && operation.Move != nil:
			place.field, place.id, place.parent = "move", operation.Move.BlockID, graphOptionalID(operation.Move.ParentID)
		default:
			continue
		}
		if place.parent != "" {
			under = append(under, place)
			asked[place.id], asked[place.parent] = struct{}{}, struct{}{}
		}
	}
	if len(under) == 0 {
		return nil
	}
	// The blocks as they stood before the change.
	stored, err := loadGraphReferences(app, "leafen_blocks", asked)
	if err != nil {
		return err
	}
	for _, place := range under {
		kind, own := written[place.parent]
		if !own {
			kind = stored[place.parent].Type
		}
		refusal := notionLeafBlockRefusal(kind)
		if refusal == "" || stored[place.id].ID != "" && stored[place.id].ParentID == place.parent || stored[place.parent].ID == "" {
			continue
		}
		holding, err := loadGraphBlockChildrenOf(app, stored[place.parent].Owner, pageID, []string{place.parent})
		if err != nil {
			return err
		}
		if len(holding) > 0 {
			continue
		}
		back, err := graphBlockStoodUnder(app, pageID, place.id, place.parent)
		if err != nil {
			return err
		}
		if back {
			continue
		}
		return graphRefused(errorCodeGraphReferenceInvalid, refusal,
			"operations[%d].%s.parentId %q is a block of type %s, which holds no blocks: put the block after it instead",
			place.index, place.field, place.parent, kind)
	}
	return nil
}

// graphBlockStoodUnder tells whether the page's history has the block under
// the parent at some time.
func graphBlockStoodUnder(app core.App, pageID, blockID, parentID string) (bool, error) {
	var found []struct {
		BlockID string `db:"block_id"`
	}
	err := app.DB().NewQuery(`
		SELECT [[block_id]] FROM {{leafen_page_history_block_spans}}
		WHERE [[page_id]] = {:pageId} AND [[block_id]] = {:blockId} AND [[parent_id]] = {:parentId}
		LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "blockId": blockID, "parentId": parentID}).All(&found)
	return len(found) > 0, err
}
