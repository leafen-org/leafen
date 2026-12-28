package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A move of a block to another page may carry the change of that page it
// lands with (`arrivalChange`): where the block stands there, and, for a
// line made a page elsewhere ("페이지 위치:") and taken back by ⌘Z, the line
// again in the page's place and the link to the page gone; for that line
// sent there, the line made a page there, with the change of the page it
// leaves (`departureChange`, block_move_departure.go): the link to that page
// where the line stood. The move makes them as its last step, once its
// blocks are there, before it is answered done: one job on the server, which
// leaving the page, reloading or closing the tab, or another session, cannot
// cut in half, its line's words the text that went and came back with its
// block. Before, the editor made them before or after the move, a request of
// its own each: left, reloaded or closed a few seconds after ⌘Z, the page
// and its link stayed where the line had been (2026-11-30, NAS-class server:
// three of four reloads 1.5 s after ⌘Z), and left between the line made a
// page and its move, the page and its link stayed there too.

// maxBlockMoveArrivalOperations bounds an arrival change: a block's place,
// its line and its links.
const maxBlockMoveArrivalOperations = 8

// blockMoveLanding is a move's arrival change and departure change, read and
// checked at its press: the blocks it moves (roots, in their order), and those
// the arrival makes pages there (made).
type blockMoveLanding struct {
	arrival, departure []graphOperation
	roots, made        []string
	carried            []string
	blockID            string
	// rows, for a move into a database's rows (block_move_rows.go).
	rows *blockMoveRows
}

// blockMoveArrival reads a move's landing: for a move to another page only,
// its arrival naming the blocks it moves alone — where each lands, the line it
// turns back into or the page it becomes — and blocks it takes away (links
// to them, checked as it lands); its departure only with pages made.
func blockMoveArrival(input blockMoveInput, sourcePageID, blockID string) (blockMoveLanding, error) {
	landing := blockMoveLanding{blockID: blockID, roots: append([]string{blockID}, input.FollowingBlockIDs...), carried: input.CarriedBlockIDs}
	if input.DataSourceID != "" {
		return blockMoveRowsLanding(input, sourcePageID, blockID)
	}
	if input.ArrivalChange == "" && input.DepartureChange == "" {
		return landing, nil
	}
	// On their own page, only where each goes back to (moveBlockToOwnPageEnd).
	ownPage := sourcePageID == input.DestinationPageID
	if operation, ok := normalizeBlockMoveOperation(input.Operation); !ok || operation != blockMoveOperationMove ||
		ownPage && input.DepartureChange != "" || input.ArrivalChange == "" {
		return landing, blockMoveRefused("%s", firstNonempty(blockMoveOperationProblem(input),
			"departureChange goes with arrivalChange, in a move to another page"))
	}
	if err := json.Unmarshal([]byte(input.ArrivalChange), &landing.arrival); err != nil ||
		len(landing.arrival) == 0 || len(landing.arrival) > maxBlockMoveArrivalOperations*len(landing.roots) {
		return landing, blockMoveRefused("%s, at most %d", blockMoveArrivalShape, maxBlockMoveArrivalOperations*len(landing.roots))
	}
	roots, made := blockMoveIDSet(landing.roots), map[string]bool{}
	moving := func(id string) bool { return roots[nativeIDWithDashes(id)] }
	for _, operation := range landing.arrival {
		valid := false
		switch operation.Kind {
		case graphOperationKindMoveBlock:
			valid = operation.Move != nil && moving(operation.Move.BlockID)
		case graphOperationKindUpsertBlock:
			valid = !ownPage && operation.Block != nil && moving(operation.Block.ID)
			if valid && operation.Block.Type == graphBlockTypeChildPage && !made[nativeIDWithDashes(operation.Block.ID)] {
				made[nativeIDWithDashes(operation.Block.ID)] = true
				landing.made = append(landing.made, nativeIDWithDashes(operation.Block.ID))
			}
		case graphOperationKindDeleteBlock:
			valid = !ownPage && operation.Deletion != nil && operation.Deletion.BlockID != "" && !moving(operation.Deletion.BlockID)
		}
		if !valid {
			return landing, blockMoveRefused("%s; blocks placed on their own page take moveBlock alone", blockMoveArrivalShape)
		}
	}
	departure, err := blockMoveDeparture(input.DepartureChange, landing.roots, landing.made)
	landing.departure = departure
	return landing, err
}

// admit checks a landing against the pages a move goes between as it is
// admitted, and keeps it with the move: a line made a page there may go
// where a sub-page of the page it leaves may (childPagesMayMoveTo), as
// when it was made a page here first and then moved — the page it was made
// before and turned back from too (blockMovePageAgain).
func (landing blockMoveLanding) admit(app core.App, actorID, sourcePageID, destinationPageID string, payload map[string]any) error {
	if landing.rows != nil {
		return landing.rows.admit(app, actorID, sourcePageID, destinationPageID, payload)
	}
	if len(landing.made) > 0 {
		pages := []string{}
		for _, made := range landing.made {
			if _, err := app.FindRecordById(pagesCollection, made); err == nil {
				pages = append(pages, made)
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		allowed, err := childPagesMayMoveTo(app, actorID, pages, sourcePageID, destinationPageID)
		if err != nil {
			return err
		}
		if !allowed {
			return errBlockMoveConflict
		}
	}
	if len(landing.arrival) > 0 {
		if err := refuseMoveTurnsThatLose(app, sourcePageID, landing.arrival); err != nil {
			return err
		}
		payload["arrival"] = landing.arrival
	}
	if len(landing.departure) > 0 {
		payload["departure"] = landing.departure
	}
	// Several blocks land in their order (nextBlockMoveForwardWindow), each with its own change, and their links
	// go where each stood (blockMoveDepartureSpot).
	if len(landing.carried) > 0 {
		payload["carried"] = landing.carried
	}
	if len(landing.roots) > 1 {
		payload["roots"] = landing.roots
		if len(landing.departure) > 0 {
			before, err := blockMoveRootsBefore(app, sourcePageID, landing.roots)
			if err != nil {
				return err
			}
			payload["before"] = before
		}
	}
	return nil
}

// blockMoveLandsWithChange says whether a move has an arrival change still
// to make.
func blockMoveLandsWithChange(app core.App, job storedBlockMoveJob) (bool, error) {
	placement, err := loadBlockMovePlacement(app, job.ID)
	return (len(placement.Arrival) > 0 || placement.Rows != nil) && !placement.Arrived, err
}

// arriveBlockMove makes a move's arrival change once its every block is
// where it goes (completeBlockMove), its pages held still till then
// (blockMoveLandingSQL) and its own changes let through that hold
// (landBlockMoveWithinItsHold) — refused by it, the page of a line turned
// back couldn't go to the trash under the page it held — and then answers it
// done. Moves asked after it on those pages wait for it till then
// (blockMoveWaitsItsTurn).
// Refused — the page changed meanwhile so that none of it stands — it is
// done without it, as the block came; a storage failure is tried again with
// the move's next turn.
func arriveBlockMove(ctx context.Context, app core.App, jobID string) error {
	job, err := loadBlockMoveJobByID(app, jobID, "")
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || job.Status != durableJobStatusQueued || job.Phase != blockMovePhaseCompleted ||
		job.Operation != blockMoveOperationMove {
		return err
	}
	placement, err := loadBlockMovePlacement(app, jobID)
	if err != nil {
		return err
	}
	if (len(placement.Arrival) > 0 || placement.Rows != nil) && !placement.Arrived {
		if persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence); ok {
			// Blocks going into a database go in as its rows, each in its turn (block_move_rows.go).
			if placement.Rows != nil {
				land := persistence.landBlockMoveRows
				if placement.Rows.Back {
					land = persistence.landBlockMoveRowsBack
				}
				if waits, err := land(ctx, job, placement); err != nil || waits {
					if err != nil {
						return err
					}
					return rescheduleBlockMoveAfter(app, job, blockMoveTurnLook)
				}
			} else if err := persistence.applyBlockMoveArrival(ctx, job, placement); err != nil {
				if storageFailure(err) || ctx.Err() != nil {
					return err
				}
				app.Logger().Warn("leafen block move arrival not made", "job", job.ID, "error", err)
			}
		}
		if err := updateNativeCopyPayload(app, jobID, func(value map[string]any) error {
			value["arrived"] = true
			return nil
		}); err != nil {
			return err
		}
	}
	return app.RunInTransaction(func(txApp core.App) error {
		job, err := loadBlockMoveJobByID(txApp, jobID, "")
		if err != nil || job.Status != durableJobStatusQueued || job.Phase != blockMovePhaseCompleted {
			return err
		}
		return finishBlockMoveJob(txApp, job)
	})
}

// applyBlockMoveArrival makes the arrival change of the page the move went
// to as the person who moved it, by the pages as they stand (the move holds
// them still), with what of it still stands: the block where it is, a line
// made a page still that page and a line to be made one still a line, links
// still there and still to the block. Its place goes first, as a change of
// its own, then the rest: one change can't save a block twice; then the
// departure change of the page it left (applyBlockMoveDeparture). Each is
// made once, under the move's own name.
func (p *pocketBaseYgoPersistence) applyBlockMoveArrival(ctx context.Context, job storedBlockMoveJob, placement blockMovePlacement) error {
	for _, step := range []struct {
		name  string
		place bool
	}{{"place", true}, {"line", false}} {
		part := []graphOperation{}
		for _, operation := range placement.Arrival {
			if (operation.Kind == graphOperationKindMoveBlock) == step.place {
				part = append(part, operation)
			}
		}
		if len(part) == 0 {
			continue
		}
		if err := p.applyBlockMoveLandingChange(ctx, job, job.DestinationPageID, step.name,
			func(txApp core.App, doc *crdt.Doc) ([]graphOperation, error) {
				// Each block's own, its links' deletions each kept for the block they link to.
				standing := []graphOperation{}
				landings, err := blockMoveLandingsOf(doc, part)
				if err != nil {
					return nil, err
				}
				for _, root := range placement.rootsOf(job) {
					kept, err := blockMoveArrivalStanding(doc, root, landings[root])
					if err != nil {
						return nil, err
					}
					standing = append(standing, kept...)
				}
				return standing, blockMovePageAgain(txApp, job, standing)
			}); err != nil {
			return err
		}
	}
	return p.applyBlockMoveDeparture(ctx, job, placement)
}

// applyBlockMoveLandingChange makes a change a move lands with on one of its
// pages, named by the move and the step (`name`), as the person who moved
// it, by the pages as they stand — the move's own hold on them let go for
// it (landBlockMoveWithinItsHold): what `standing` finds still to make, if
// anything.
func (p *pocketBaseYgoPersistence) applyBlockMoveLandingChange(ctx context.Context, job storedBlockMoveJob, pageID, name string,
	standing func(core.App, *crdt.Doc) ([]graphOperation, error)) error {
	mutationID := "block-move-arrival:" + job.ID + ":" + name
	digest := sha256.Sum256([]byte("block-move-arrival\x00" + pageID + "\x00" + mutationID))
	_, err := p.applyContentGraphMutationContext(ctx, job.ActorID, pageID, graphMutationInput{MutationID: mutationID},
		// The person's own change, as their editor's (content_graph.go): a line made a page turned back sends
		// that page to the trash, and the page's open room hears it.
		contentGraphMutationHooks{
			EnforcePageLock: true, PersonChange: true, SearchFromNamedBlocks: true, TellRoom: true,
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				landBlockMoveWithinItsHold(txApp, job.ID)
				scope, err := blockMovePagesAsTheyStand(txApp, job.ActorID, pageID)
				if err != nil {
					return pageAuthorization{}, err
				}
				return authorizePageBody(scope, job.ActorID, pageID, permissionWorkspaceWrite)
			},
			ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
				return hex.EncodeToString(digest[:]), nil
			},
			Prepare: func(txApp core.App, _ pageAuthorization, doc *crdt.Doc) (contentGraphMutationPreparation, error) {
				operations, err := standing(txApp, doc)
				if err != nil || len(operations) == 0 {
					return contentGraphMutationPreparation{Deferred: true}, err
				}
				return contentGraphMutationPreparation{Operations: operations}, nil
			},
		})
	return err
}

// blockMoveArrivalStanding is what of an arrival change the page, as it is
// now, still takes: the block's place where the parent and the block it
// follows are there, its line while it is still a page's block, and the
// links to it that are still links to it.
func blockMoveArrivalStanding(doc *crdt.Doc, blockID string, operations []graphOperation) ([]graphOperation, error) {
	view := newStructuralMetadataView(doc)
	block, exists, err := view.get(blockID)
	if err != nil || !exists {
		return nil, err
	}
	present := func(id *string) (bool, error) {
		if id == nil || *id == "" {
			return true, nil
		}
		_, exists, err := view.get(nativeIDWithDashes(*id))
		return exists, err
	}
	// The block's line stays where the change leaves it: its place, or where it came.
	parentID := block.ParentID
	standing := []graphOperation{}
	for _, operation := range operations {
		keep := false
		switch operation.Kind {
		case graphOperationKindMoveBlock:
			parent, err := present(operation.Move.ParentID)
			if err != nil {
				return nil, err
			}
			after, err := present(operation.Move.AfterID)
			if err != nil {
				return nil, err
			}
			if keep = parent && after; keep && operation.Move.ParentID != nil {
				parentID = nativeIDWithDashes(*operation.Move.ParentID)
			} else if keep {
				parentID = ""
			}
		case graphOperationKindUpsertBlock:
			// A page turned back into its line while it is one; a line made a page while it is a line.
			if keep = isChildPageBlock(blockID, block) != (operation.Block.Type == graphBlockTypeChildPage); keep {
				line := *operation.Block
				line.ParentID, line.AfterID = nil, nil
				if parentID != "" {
					line.ParentID = &parentID
				}
				operation.Block = &line
			}
		case graphOperationKindDeleteBlock:
			entry, exists, err := view.get(nativeIDWithDashes(operation.Deletion.BlockID))
			if err != nil {
				return nil, err
			}
			target, _ := entry.Content["childPageId"].(string)
			keep = exists && entry.Type == graphBlockTypeLinkToPage && nativeIDWithDashes(target) == blockID
		}
		if keep {
			standing = append(standing, operation)
		}
	}
	return standing, nil
}
