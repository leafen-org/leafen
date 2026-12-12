package app

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block move's or copy's start sent again under a request ID the server
// already took answers as that move, before anything else of the request is
// looked at: its parts (let go of once it was taken), its pages' holds (the
// move's own while it runs) and its blocks' places (gone from the page once
// it has moved them) have all changed with the move itself. The start sent
// again is one whose answer never came — its connection gone, or given up
// on: a long page's start under load was taken in 35.6 s after it went
// (2026-12-10, NAS-class server), past the 30 s the app waits for a write's
// answer — and asked through all of those it was refused for its own move's
// hold, or found its parts gone. Only the same request answers so: sent
// whole, the same request as taken (its request hash); named alone, its
// parts holding the rest, a move of that block, from that page, the same
// way. Any other comes to the usual way, which says its request ID was used
// before. Taken, the maker is asked again as a read of the move asks
// (authorizeBlockMoveActor).

// answerBlockMoveTakenBefore answers a start sent again as the move taken, if
// it is one: whether it answered, and how.
func answerBlockMoveTakenBefore(event *core.RequestEvent, actorID, sourcePageID, blockID string, input blockMoveInput) (bool, error) {
	response, taken, err := blockMoveTakenBefore(event.App, actorID, sourcePageID, blockID, input)
	if err != nil {
		return true, blockMoveError(event, err, "taken-before")
	}
	if !taken {
		return false, nil
	}
	status := blockMoveStartStatus(response)
	return true, event.JSON(status, response)
}

func blockMoveTakenBefore(app core.App, actorID, sourcePageID, blockID string, input blockMoveInput) (blockMoveResponse, bool, error) {
	operation, ok := normalizeBlockMoveOperation(input.Operation)
	if input.RequestID == "" || !ok {
		return blockMoveResponse{}, false, nil
	}
	stored, err := loadStoredJobByRequest(app, actorID, input.RequestID)
	if errors.Is(err, sql.ErrNoRows) {
		return blockMoveResponse{}, false, nil
	}
	if err != nil {
		return blockMoveResponse{}, false, err
	}
	if stored.Kind != blockMoveJobKind {
		return blockMoveResponse{}, false, nil
	}
	job, err := loadBlockMoveJobByID(app, stored.ID, actorID)
	if errors.Is(err, sql.ErrNoRows) {
		return blockMoveResponse{}, false, nil
	}
	if err != nil {
		return blockMoveResponse{}, false, err
	}
	if job.SourcePageID != sourcePageID || job.RootBlockID != blockID || job.Operation != operation {
		return blockMoveResponse{}, false, nil
	}
	// Sent whole, the request as taken: as a move's admission hashes it, or a way back into rows' (block_move_rows_back.go).
	if input.Parts == 0 {
		hashed := input
		hashed.Operation = operation
		if !slices.Contains([]string{blockMoveRequestHash(sourcePageID, blockID, hashed),
			blockMoveRequestHash(sourcePageID, blockID+"\x00rows-back", input)}, job.RequestHash) {
			return blockMoveResponse{}, false, nil
		}
	}
	if err := authorizeBlockMoveActor(app, job); err != nil {
		return blockMoveResponse{}, false, refusedUnlessStorage(errBlockMoveNotFound, err)
	}
	response, err := blockMoveResponseForJob(app, job, true)
	return response, err == nil, err
}
