package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
	"github.com/reearth/ygo/crdt"
)

// A move may take several blocks of a page at once, the lines chosen
// together: the block its address names and, after it in their
// order, the blocks `followingBlockIds` names. They go as one move — one job
// on the server, all of them or, refused, none — where the editor sent a
// move for each in turn: leaving the page before the last was taken in left
// only the first there (2026-11-30, NAS-class server: two lines moved, the
// tab closed 0.3 s later, three of three). As many go as are chosen, a move
// too large for one request sent in parts (block_move_parts.go).

// normalizeBlockMoveFollowing reads the blocks that go with the move's own,
// by the IDs an address names, and the database a move into one's rows
// names (block_move_rows.go); whether they can be read so.
func normalizeBlockMoveFollowing(input *blockMoveInput) bool {
	input.DataSourceID = strings.TrimSpace(input.DataSourceID)
	input.CheckedPropertyID = strings.TrimSpace(input.CheckedPropertyID)
	if len(input.DataSourceID) > maxGraphIdentifierLength || len(input.CheckedPropertyID) > maxGraphIdentifierLength {
		return false
	}
	for index, id := range input.FollowingBlockIDs {
		id = nativeIDWithDashes(strings.TrimSpace(id))
		if id == "" || len(id) > maxGraphBlockIdentifierLength {
			return false
		}
		input.FollowingBlockIDs[index] = id
	}
	for index, id := range input.CarriedBlockIDs {
		input.CarriedBlockIDs[index] = nativeIDWithDashes(strings.TrimSpace(id))
	}
	return len(input.CarriedBlockIDs) <= 1+len(input.FollowingBlockIDs)
}

// blockMoveRootsOf is where the blocks a move takes stand on the page they
// leave, the block it names first and then those that follow it: each there,
// none taken by a move still under way (refuseBlockOnItsWay), named once and
// none inside another of them, which goes with it already.
func blockMoveRootsOf(app core.App, source workspaceAuthorization, pageID, blockID string, following []string) ([]storedBlockMoveRoot, error) {
	ids := append([]string{blockID}, following...)
	roots, named := make([]storedBlockMoveRoot, 0, len(ids)), make(map[string]bool, len(ids))
	for _, id := range ids {
		if named[id] {
			return nil, blockMoveRefused("%s", blockMoveFollowingShape)
		}
		named[id] = true
		root := storedBlockMoveRoot{}
		if err := app.DB().NewQuery(`
			SELECT [[id]],[[parent_id]],[[position]] FROM {{leafen_blocks}}
			WHERE [[owner]]={:ownerId} AND [[workspace_id]]={:workspaceId}
				AND [[page_id]]={:pageId} AND [[id]]={:blockId}
		`).Bind(dbx.Params{
			"ownerId": source.OwnerID, "workspaceId": source.WorkspaceID, "pageId": pageID, "blockId": id,
		}).One(&root); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, errBlockMoveNotFound
			}
			return nil, err
		}
		if err := refuseBlockOnItsWay(app, pageID, id); err != nil {
			return nil, err
		}
		roots = append(roots, root)
	}
	if len(roots) < 2 {
		return roots, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	var nested int
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[above]]([[id]]) AS (
			SELECT [[parent_id]] FROM {{leafen_blocks}}
			WHERE [[owner]]={:ownerId} AND [[page_id]]={:pageId} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
				AND [[parent_id]]!=''
			UNION
			SELECT [[block]].[[parent_id]] FROM [[above]]
			CROSS JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]]=[[above]].[[id]]
			WHERE [[block]].[[owner]]={:ownerId} AND [[block]].[[page_id]]={:pageId} AND [[block]].[[parent_id]]!=''
		)
		SELECT EXISTS(SELECT 1 FROM [[above]] WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})))
	`).Bind(dbx.Params{"ownerId": source.OwnerID, "pageId": pageID, "ids": string(encoded)}).Row(&nested); err != nil {
		return nil, err
	}
	if nested != 0 {
		return nil, blockMoveRefused("%s", blockMoveFollowingShape)
	}
	return roots, nil
}

// blockMoveRootTarget is the block one of a move's blocks lands as: a
// moved block itself, and a copied one a new block, the first the one the
// copy answers with. Each block a copy takes is a block of its own, as the
// blocks inside them are (discoverBlockTransferChildren): the blocks after
// the first, landing as themselves, made every copy of several lines fail,
// another page refusing a block already there and their own page a second
// block of the same ID.
func blockMoveRootTarget(operation, rootID, blockID, targetRootBlockID string) string {
	switch {
	case rootID == blockID:
		return targetRootBlockID
	case operation == blockMoveOperationCopy:
		return uuid.NewString()
	}
	return rootID
}

// blockMoveRootsHoldWiki says whether one of the blocks a move takes holds a
// wiki's database, which stays on its page (wikiBlocksWithin).
func blockMoveRootsHoldWiki(app core.App, ownerID, pageID string, roots []storedBlockMoveRoot) (bool, error) {
	for _, root := range roots {
		if wiki, err := wikiBlocksWithin(app, ownerID, pageID, root.ID); err != nil || wiki {
			return wiki, err
		}
	}
	return false, nil
}

// blockMoveRootsChildPages are the sub-pages that go with the blocks a move
// takes (blockSubtreeChildPages).
func blockMoveRootsChildPages(app core.App, ownerID, pageID string, roots []storedBlockMoveRoot) ([]string, error) {
	pages := []string{}
	for _, root := range roots {
		found, err := blockSubtreeChildPages(app, ownerID, pageID, root.ID)
		if err != nil {
			return nil, err
		}
		pages = append(pages, found...)
	}
	return pages, nil
}

// blockMoveRequestParts are what names a move's request besides its pages,
// its block and what it does: a copy without its database's rows, the blocks
// that go with it, and the database whose rows they become.
func blockMoveRequestParts(input blockMoveInput) []string {
	parts := []string{}
	if input.WithoutContent {
		parts = append(parts, "without-content")
	}
	if len(input.FollowingBlockIDs) > 0 {
		parts = append(parts, "following\x01"+strings.Join(input.FollowingBlockIDs, "\x01"))
	}
	if len(input.CarriedBlockIDs) > 0 {
		parts = append(parts, "carried\x01"+strings.Join(input.CarriedBlockIDs, "\x01"))
	}
	if input.DataSourceID != "" {
		parts = append(parts, "rows\x01"+input.DataSourceID+"\x01"+input.CheckedPropertyID)
	}
	return parts
}

// rootsOf are the blocks a move takes, in their order: those its landing
// names, or the one its address names.
func (placement blockMovePlacement) rootsOf(job storedBlockMoveJob) []string {
	if len(placement.Roots) > 0 {
		return placement.Roots
	}
	return []string{job.RootBlockID}
}

// blockMoveLandingsOf is what of a landing change concerns each of the
// blocks a move takes, by the page as it stands: its place, its line or
// page, and the deletions of links to it, which alone of the deletions it
// keeps (blockMoveArrivalStanding). Sorted once for the thousands of blocks a
// move may take, where each block's had been looked for in the whole change.
func blockMoveLandingsOf(doc *crdt.Doc, operations []graphOperation) (map[string][]graphOperation, error) {
	view, own := newStructuralMetadataView(doc), map[string][]graphOperation{}
	for _, operation := range operations {
		id := ""
		switch operation.Kind {
		case graphOperationKindMoveBlock:
			id = nativeIDWithDashes(operation.Move.BlockID)
		case graphOperationKindUpsertBlock:
			id = nativeIDWithDashes(operation.Block.ID)
		case graphOperationKindDeleteBlock:
			entry, exists, err := view.get(nativeIDWithDashes(operation.Deletion.BlockID))
			if err != nil {
				return nil, err
			}
			target, _ := entry.Content["childPageId"].(string)
			if !exists || entry.Type != graphBlockTypeLinkToPage || target == "" {
				continue
			}
			id = nativeIDWithDashes(target)
		}
		own[id] = append(own[id], operation)
	}
	return own, nil
}

// blockMoveIDSet is a set of IDs, asked of each of thousands of blocks a move may take.
func blockMoveIDSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// blockMoveRootsBefore is, for each block a move takes, the block before it
// among the blocks of the one that holds it on the page it leaves, "" for
// none: where its link goes once it has gone (blockMoveDepartureSpot).
func blockMoveRootsBefore(app core.App, pageID string, roots []string) (map[string]string, error) {
	before := map[string]string{}
	for _, root := range roots {
		block := storedBlockMoveRoot{}
		if err := app.DB().NewQuery(`SELECT [[id]],[[parent_id]],[[position]] FROM {{leafen_blocks}} WHERE [[id]]={:id} AND [[page_id]]={:pageId}`).
			Bind(dbx.Params{"id": root, "pageId": pageID}).One(&block); err != nil {
			return nil, refusedUnlessStorage(errBlockMoveNotFound, err)
		}
		previous := ""
		if err := app.DB().NewQuery(`
			SELECT [[id]] FROM {{leafen_blocks}}
			WHERE [[page_id]]={:pageId} AND [[parent_id]]={:parentId} AND [[position]]<{:position} AND [[id]]!={:id}
			ORDER BY [[position]] DESC,[[id]] DESC LIMIT 1
		`).Bind(dbx.Params{"pageId": pageID, "parentId": block.ParentID, "position": block.Position, "id": root}).Row(&previous); err != nil &&
			!errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		before[root] = previous
	}
	return before, nil
}
