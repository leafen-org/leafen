package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// moveBlockToOwnPageEnd moves a block, and those that follow it in the move
// (followingBlockIds), to the end of the page it is on, when its own page
// is chosen: with what they
// hold, after the page's last top block, in their order, in one change made
// at once. It is kept as a finished move, so the same request again finds
// it done rather than moving the blocks once more. Blocks already last on
// the page in that order stay. Taken back (its ⌘Z), they go where its
// arrival change names, each where it stood, as they stand: one change, as
// a move taking them back from another page is one job, where the editor
// sent their places as a change of its own — which the server refuses past
// 1,000 blocks.
func moveBlockToOwnPageEnd(
	app core.App,
	actorID, ownerID, workspaceID, pageID, blockID string,
	input blockMoveInput, requestHash string,
) (storedBlockMoveJob, error) {
	active, err := blockMovePageFenceActive(app, pageID)
	if err != nil {
		return storedBlockMoveJob{}, err
	}
	if active {
		return storedBlockMoveJob{}, errBlockMoveConflict
	}
	batch, err := loadStructuralMutationBatch(app, pageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return storedBlockMoveJob{}, err
	}
	ids, reason := append([]string{blockID}, input.FollowingBlockIDs...), "block-move-own-page:"+blockID+blockMoveOwnPageMore(input)
	operations := []graphOperation{}
	if input.ArrivalChange == "" {
		operations, err = blocksToOwnPageEnd(batch.doc, ids)
	} else {
		reason += ":back"
		operations, err = blocksToOwnPagePlaces(batch.doc, ids, input.ArrivalChange)
	}
	if err != nil {
		return storedBlockMoveJob{}, err
	}
	if len(operations) > 0 {
		history, err := beginServerPageHistoryCapture(app, pageID, batch.doc, operations)
		if err != nil {
			return storedBlockMoveJob{}, err
		}
		if _, err := applyStructuralGraphMutation(
			app, batch.doc, ownerID, workspaceID, pageID, actorID, operations, false, nil,
		); err != nil {
			return storedBlockMoveJob{}, err
		}
		if err := saveServerStructuralBatch(app, ownerID, pageID, actorID, reason, batch, history); err != nil {
			return storedBlockMoveJob{}, err
		}
		// A change to its blocks, which edits the page (block_move_page_edits.go).
		if err := notePageContentEdited(context.Background(), app, pageID, actorID); err != nil {
			return storedBlockMoveJob{}, err
		}
	}
	now := time.Now().UTC().UnixMilli()
	job := storedBlockMoveJob{
		ID: core.GenerateDefaultRandomId(), ActorID: actorID, OwnerID: ownerID, WorkspaceID: workspaceID,
		SourcePageID: pageID, DestinationPageID: pageID, RootBlockID: blockID, TargetRootBlockID: blockID,
		Operation: blockMoveOperationMove, RequestHash: requestHash, Status: durableJobStatusCompleted,
		Phase: blockMovePhaseCompleted, Revision: 1, DiscoveredCount: 1, MovedCount: 1,
		CreatedAt: now, UpdatedAt: now, CompletedAt: now,
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_jobs}}
			([[id]],[[owner]],[[workspace_id]],[[request_id]],[[request_hash]],[[kind]],[[page_id]],
			 [[status]],[[error_code]],[[diagnostic_reference]],[[not_before]],[[created]],[[updated]],
			 [[payload_json]],[[cursor]],[[processed_items]],[[total_items]],[[attempt]],[[max_attempts]],
			 [[chunk_count]],[[captured_bytes]])
		VALUES
			({:id},{:owner},{:workspaceId},{:requestId},{:requestHash},{:kind},{:pageId},
			 'completed','','',{:now},{:now},{:now},'{}','',1,1,0,{:maxAttempts},1,0)
	`).Bind(dbx.Params{
		"id": job.ID, "owner": actorID, "workspaceId": workspaceID,
		"requestId": input.RequestID, "requestHash": requestHash, "kind": blockMoveJobKind,
		"pageId": pageID, "now": now, "maxAttempts": blockMoveDefaultRetries,
	}).Execute(); err != nil {
		return storedBlockMoveJob{}, err
	}
	if _, err := app.DB().Insert(blockMoveJobsTable, dbx.Params{
		"job_id": job.ID, "actor_id": actorID, "owner_id": ownerID, "workspace_id": workspaceID,
		"source_page_id": pageID, "destination_page_id": pageID, "root_block_id": blockID,
		"target_root_block_id": blockID, "operation": job.Operation, "request_hash": requestHash,
		"phase": job.Phase, "revision": job.Revision, "discovered_count": job.DiscoveredCount,
		"moved_count": job.MovedCount, "error_code": "", "created_at": now, "updated_at": now,
		"completed_at": now,
	}).Execute(); err != nil {
		return storedBlockMoveJob{}, err
	}
	return job, nil
}

// blocksToOwnPageEnd is the change that puts blocks last on their page in
// their order: each after the one before it, the first after the page's last
// top block that isn't one of them; none when they stand so already.
func blocksToOwnPageEnd(doc *crdt.Doc, blockIDs []string) ([]graphOperation, error) {
	view := newStructuralMetadataView(doc)
	for _, id := range blockIDs {
		if _, exists, err := view.get(id); err != nil {
			return nil, err
		} else if !exists {
			return nil, errBlockMoveNotFound
		}
	}
	order, err := structuralOrder(doc, "")
	if err != nil {
		return nil, err
	}
	if len(order) >= len(blockIDs) && slices.Equal(order[len(order)-len(blockIDs):], blockIDs) {
		return nil, nil
	}
	var after *string
	moving := blockMoveIDSet(blockIDs)
	for _, id := range order {
		if !moving[id] {
			last := id
			after = &last
		}
	}
	operations := []graphOperation{}
	for _, id := range blockIDs {
		operations = append(operations, graphOperation{Kind: graphOperationKindMoveBlock, Move: &graphBlockMove{BlockID: id, AfterID: after}})
		moved := id
		after = &moved
	}
	return operations, nil
}

// blocksToOwnPagePlaces is the change that puts blocks back on their page
// where a move's arrival change names, each as it stands
// (blockMoveArrivalStanding).
func blocksToOwnPagePlaces(doc *crdt.Doc, blockIDs []string, change string) ([]graphOperation, error) {
	places := []graphOperation{}
	if err := json.Unmarshal([]byte(change), &places); err != nil {
		return nil, blockMoveRefused("%s", blockMoveArrivalShape)
	}
	landings, err := blockMoveLandingsOf(doc, places)
	if err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	for _, id := range blockIDs {
		kept, err := blockMoveArrivalStanding(doc, id, landings[id])
		if err != nil {
			return nil, err
		}
		operations = append(operations, kept...)
	}
	return operations, nil
}

// blockMoveOwnPageMore names, in a move's change, the blocks that went with its own.
func blockMoveOwnPageMore(input blockMoveInput) string {
	if len(input.FollowingBlockIDs) == 0 {
		return ""
	}
	digest := sha256.Sum256([]byte(strings.Join(input.FollowingBlockIDs, "\x00")))
	return ":" + hex.EncodeToString(digest[:8])
}
