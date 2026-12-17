package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A line sent to another page as a page there ("페이지 위치:", its ⌘⇧Z)
// leaves a link to that page where it stood: the move's
// departure change, made with its arrival (block_move_arrival.go) once the
// line has gone and become that page there. Before, the editor turned the
// line into a page and its link here first, a change of its own, and moved
// the page after: left between the two (1 to 3 s on a NAS-class server,
// "Leave site?" answered "leave"), the page and its link stayed here.

// maxBlockMoveDepartureOperations bounds a departure change: a link for each
// page made.
const maxBlockMoveDepartureOperations = 1

// blockMoveDeparture reads a move's departure change: a new link to each of
// the blocks made pages there (made), none of the blocks it moves, and
// nothing else.
func blockMoveDeparture(raw string, roots, made []string) ([]graphOperation, error) {
	if raw == "" {
		return nil, nil
	}
	operations := []graphOperation{}
	if len(made) == 0 || json.Unmarshal([]byte(raw), &operations) != nil ||
		len(operations) == 0 || len(operations) > maxBlockMoveDepartureOperations*len(made) {
		return nil, blockMoveRefused("%s", blockMoveDepartureShape)
	}
	moving, pages, linked := blockMoveIDSet(roots), blockMoveIDSet(made), map[string]bool{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil ||
			operation.Block.Type != graphBlockTypeLinkToPage || moving[nativeIDWithDashes(operation.Block.ID)] {
			return nil, blockMoveRefused("%s", blockMoveDepartureShape)
		}
		target := blockMoveLinkTarget(*operation.Block)
		if !pages[target] || linked[target] {
			return nil, blockMoveRefused("%s", blockMoveDepartureShape)
		}
		linked[target] = true
	}
	return operations, nil
}

// blockMoveLinkTarget is the page a link names.
func blockMoveLinkTarget(link graphBlock) string {
	content := map[string]any{}
	_ = json.Unmarshal(link.Content, &content)
	target, _ := content["childPageId"].(string)
	return nativeIDWithDashes(target)
}

// applyBlockMoveDeparture makes a move's departure change on the page it
// left, as its arrival is made (applyBlockMoveArrival): each link, where its
// line stood, while its page stands where the line went — the arrival made
// it, or it was one already.
func (p *pocketBaseYgoPersistence) applyBlockMoveDeparture(ctx context.Context, job storedBlockMoveJob, placement blockMovePlacement) error {
	if len(placement.Departure) == 0 {
		return nil
	}
	return p.applyBlockMoveLandingChange(ctx, job, job.SourcePageID, "departure",
		func(app core.App, doc *crdt.Doc) ([]graphOperation, error) {
			return blockMoveDepartureStanding(app, doc, job, placement)
		})
}

// blockMoveDepartureStanding is what of a departure change the page left
// still takes: each link, new there, after the block its line followed when
// it left — the link of a line that went with it, when that one stood
// between — inside the block that held it while that is still there (at the
// body's end otherwise), its page standing under the page the line went to.
func blockMoveDepartureStanding(app core.App, doc *crdt.Doc, job storedBlockMoveJob, placement blockMovePlacement) ([]graphOperation, error) {
	view := newStructuralMetadataView(doc)
	standing, departed := []graphOperation{}, map[string]string{}
	var end *string
	for _, operation := range blockMoveDepartureInOrder(placement) {
		link := *operation.Block
		link.ID = nativeIDWithDashes(link.ID)
		lineID := blockMoveLinkTarget(link)
		page, err := app.FindRecordById(pagesCollection, lineID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if page.GetString("parent_id") != job.DestinationPageID || page.GetBool("in_trash") {
			continue
		}
		if _, there, err := view.get(lineID); err != nil || there {
			if err != nil {
				return nil, err
			}
			continue
		}
		if _, there, err := view.get(link.ID); err != nil || there {
			if err != nil {
				return nil, err
			}
			continue
		}
		spot, err := blockMoveDepartureSpot(app, doc, view, job, placement, lineID, departed)
		if err != nil {
			return nil, err
		}
		if spot.end {
			if end != nil {
				spot.afterID = end
			}
			end = &link.ID
		}
		// First among its blocks when it follows none ("a0", content_graph_position_place.go).
		link.ParentID, link.AfterID, link.Position = spot.parentID, spot.afterID, ""
		if spot.afterID == nil {
			link.Position = "a0"
		}
		standing = append(standing, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &link})
		departed[lineID] = link.ID
	}
	return standing, nil
}

// blockMoveDepartureInOrder is a departure change's links as their lines
// stood, each after the links of the lines right before it, however the
// change names them: links that go first stand in the order they are made.
func blockMoveDepartureInOrder(placement blockMovePlacement) []graphOperation {
	links := make(map[string]graphOperation, len(placement.Departure))
	for _, operation := range placement.Departure {
		links[blockMoveLinkTarget(*operation.Block)] = operation
	}
	ordered, passed := make([]graphOperation, 0, len(links)), map[string]bool{}
	for _, operation := range placement.Departure {
		run := []graphOperation{}
		for lineID := blockMoveLinkTarget(*operation.Block); lineID != "" && !passed[lineID]; lineID = placement.Before[lineID] {
			passed[lineID] = true
			if link, left := links[lineID]; left {
				run = append(run, link)
			}
		}
		slices.Reverse(run)
		ordered = append(ordered, run...)
	}
	return ordered
}

// blockMoveSpot is where a departed line's link goes: inside parentID, after
// afterID; at the body's end (end), its parent gone.
type blockMoveSpot struct {
	parentID, afterID *string
	end               bool
}

// blockMoveDepartureSpot is where a line that left stood: after the block
// before it among the blocks of the one that held it — as the move noted it
// at its press when it took several (Before), or by the place it noted as it
// took it (its item, found again as it began) — after the link of a line that
// left with it from just before it (`departed`), or first there; that block
// gone, at the body's end. A move of several lines notes the block before
// each: the places the page numbers its blocks by are numbered again once
// they leave, and the second of two lines read the one after it as before it.
func blockMoveDepartureSpot(
	app core.App, doc *crdt.Doc, view *structuralMetadataView, job storedBlockMoveJob, placement blockMovePlacement,
	lineID string, departed map[string]string,
) (blockMoveSpot, error) {
	item := storedBlockMoveItem{}
	if err := app.DB().NewQuery(`
		SELECT [[parent_id]],[[position]] FROM {{leafen_block_move_items}}
		WHERE [[job_id]]={:jobId} AND [[block_id]]={:blockId} AND [[depth]]=0
	`).Bind(dbx.Params{"jobId": job.ID, "blockId": lineID}).One(&item); err != nil {
		return blockMoveSpot{}, err
	}
	spot := blockMoveSpot{}
	if item.ParentID != "" {
		if _, there, err := view.get(item.ParentID); err != nil || !there {
			spot.end = true
			if err == nil {
				spot.afterID, err = blockMoveLastStructuralID(doc, "")
			}
			return spot, err
		}
		spot.parentID = &item.ParentID
	}
	if before, noted := placement.Before[lineID]; noted {
		// Each block the move takes has the block before it noted (blockMoveRootsBefore).
		for _, moved := placement.Before[before]; moved; _, moved = placement.Before[before] {
			if link, linked := departed[before]; linked {
				spot.afterID = &link
				return spot, nil
			}
			before = placement.Before[before]
		}
		if before == "" {
			return spot, nil
		}
		if entry, there, err := view.get(before); err != nil || there && entry.ParentID == item.ParentID {
			spot.afterID = &before
			return spot, err
		}
	}
	before := ""
	err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_blocks}}
		WHERE [[owner]]={:ownerId} AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId}
			AND [[parent_id]]={:parentId} AND [[position]]<{:position} AND [[id]]!={:blockId}
		ORDER BY [[position]] DESC,[[id]] DESC LIMIT 1
	`).Bind(dbx.Params{
		"ownerId": job.sourceOwner(), "workspaceId": job.sourceWorkspace(), "pageId": job.SourcePageID,
		"parentId": item.ParentID, "position": item.Position, "blockId": lineID,
	}).Row(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return spot, err
	}
	if before != "" {
		if _, there, err := view.get(before); err != nil || there {
			spot.afterID = &before
			return spot, err
		}
	}
	return spot, nil
}

// blockMovePageAgain puts the page a line was made before and turned back
// from — its ⌘Z sent it to the trash under the page the line came back to —
// under the page the line goes to now, as an arrival change makes the line a
// page there again (its ⌘⇧Z): there it comes out of the trash as that page
// (prepareChildPageBlocks), its body with it. Left under the page it came
// from, it was refused as another page's, and the line stayed a line there.
func blockMovePageAgain(app core.App, job storedBlockMoveJob, operations []graphOperation) error {
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block.Type != graphBlockTypeChildPage {
			continue
		}
		page, err := app.FindRecordById(pagesCollection, nativeIDWithDashes(operation.Block.ID))
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if !page.GetBool("in_trash") || page.GetString("parent_id") != job.SourcePageID {
			continue
		}
		if err := reparentChildPage(app, job.OwnerID, job.WorkspaceID, job.ActorID, page.Id, job.DestinationPageID); err != nil {
			return err
		}
	}
	return nil
}
