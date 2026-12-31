package app

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move or copy of blocks holds the pages it goes between while it runs
// (blockMoveActiveFenceSQL), so no one's change comes between. One asked
// while another holds one of its pages takes its turn after it, in the
// order they were asked, rather than being refused: a person's tabs or
// devices moving lines into the same page at once, or their own ⌘Z of a
// move while another of theirs was still under way, each came back "not
// found" — the hold read as a page they may not write — and the line made a
// page stayed in the page it went to, its link where it stood (2026-11-30,
// three tabs of one person, NAS-class server, CPU ×4: some one in six). It is
// judged at its press by the pages as they stand (blockMovePagesAsTheyStand),
// waits while an earlier one holds one of its pages (takeBlockMoveTurn), and
// at its turn finds its blocks where they are then (blockMoveTurnBegins).
//
// It waits its turn as well behind a Markdown replacement of a page it goes to
// (blockMoveReplacedSQL): blocks put in while the replacement takes the page's
// old blocks away went with them, and were then on neither page.

// blockMoveTurnLook is how often a move waiting its turn looks again.
const blockMoveTurnLook = 40 * time.Millisecond

// blockMoveReplacedSQL is a move or copy whose page a Markdown replacement
// holds (page_replacing_refusal.go): the page it goes to, or the page a
// move's blocks leave, which it was asked to leave before the replacement.
func blockMoveReplacedSQL(source, destination, operation string) string {
	return `EXISTS(SELECT 1 FROM {{leafen_workspace_import_replace_leases}} [[replaced]]
		WHERE ([[replaced]].[[page_id]]=` + destination + ` OR (` + operation + `='move' AND [[replaced]].[[page_id]]=` + source + `))
			AND ` + workspaceMarkdownReplaceLeaseHeldSQL("[[replaced]]") + `)`
}

// blockMoveActiveFenceSQL holds a move's or copy's pages while it runs; the
// parent copy stays fenced until its child page copies finish as well, and a
// move with a change to land with until it has made it (blockMoveLandingSQL).
// One waiting its turn behind another holds nothing yet (blockMoveWaitingSQL):
// it finds its blocks again as it begins (blockMoveTurnBegins). Held while it
// waited, its pages took no one's change meanwhile — the page a line put in
// another page becomes there not even from the move before it, which makes it
// as it lands (block_move_arrival.go): with three tabs putting lines into one
// page at once, some one in three stayed a line there (2026-11-30, NAS-class
// server).
func blockMoveActiveFenceSQL(alias string) string {
	return `((` + alias + `.[[phase]] NOT IN ('completed','failed') AND NOT ` + blockMoveWaitingSQL(alias) + `) OR (` +
		alias + `.[[phase]]='completed' AND (` + blockMoveLandingSQL(alias) + ` OR ` + blockCopySubPagesUnderWaySQL(alias) + `)))`
}

// blockMoveLandingSQL is a move whose blocks are all there, still to make the
// change it lands with (arriveBlockMove): its lines gone from the page they
// left and not yet pages in the one they went to, nor their links where they
// stood. Let go before it, a read of either page then showed neither the
// lines nor their links, a long page's empty for most of a minute, and the
// lines still text in the other (2026-12-10, NAS-class server: 1,001 lines
// put in another page, 53 s of 200s of the page with no blocks); held, its
// pages are read again once it has landed, as they are while it moves. Its own
// writes then — what it starts as its blocks land (holdBlockMoveLanding), the
// change it lands with — pass the hold (landBlockMoveWithinItsHold). A move
// into a database's rows, which puts its blocks in one by one as it lands,
// each a line or a row all along, holds nothing then (blockMoveRowsLandingSQL).
func blockMoveLandingSQL(alias string) string {
	return `EXISTS(SELECT 1 FROM {{leafen_jobs}} [[landingJob]] WHERE [[landingJob]].[[id]]=` + alias + `.[[job_id]]
		AND [[landingJob]].[[status]]='queued' AND NOT ` + blockMoveRowsLandingSQL(alias, "[[landingJob]]") + `)`
}

// blockCopySubPagesUnderWaySQL is a finished copy whose sub-pages' copies
// are still being made.
func blockCopySubPagesUnderWaySQL(alias string) string {
	return `EXISTS(SELECT 1 FROM {{leafen_page_duplication_jobs}} [[child]] WHERE ` +
		partialIndexKey(`[[child]].[[parent_block_copy_job_id]]`, `=`+alias+`.[[job_id]]`) +
		` AND [[child]].[[phase]] NOT IN ('completed','failed'))`
}

// blockMoveWaitingSQL is a move or copy not yet begun while one asked before
// it shares one of its pages and holds it still: alive, or a finished copy
// whose sub-pages are still being copied — or while a replacement holds one
// (blockMoveReplacedSQL) — the turn it waits (blockMoveWaitsItsTurn) and so
// holds nothing meanwhile.
func blockMoveWaitingSQL(alias string) string {
	return `(` + alias + `.[[phase]]='discovering' AND ` + alias + `.[[revision]]=1 AND (` +
		blockMoveReplacedSQL(alias+".[[source_page_id]]", alias+".[[destination_page_id]]", alias+".[[operation]]") + ` OR EXISTS(
		SELECT 1 FROM {{leafen_block_move_jobs}} [[ahead]] JOIN {{leafen_jobs}} [[aheadBase]] ON [[aheadBase]].[[id]]=[[ahead]].[[job_id]]
		WHERE ([[ahead]].[[source_page_id]] IN (` + alias + `.[[source_page_id]],` + alias + `.[[destination_page_id]])
				OR [[ahead]].[[destination_page_id]] IN (` + alias + `.[[source_page_id]],` + alias + `.[[destination_page_id]]))
			AND [[ahead]].[[job_id]]!=` + alias + `.[[job_id]]
			AND ([[ahead]].[[created_at]]<` + alias + `.[[created_at]]
				OR ([[ahead]].[[created_at]]=` + alias + `.[[created_at]] AND [[ahead]].[[job_id]]<` + alias + `.[[job_id]]))
			AND (([[aheadBase]].[[status]]='queued' AND [[ahead]].[[phase]]!='failed'
					AND NOT ` + blockMoveRowsLandingSQL("[[ahead]]", "[[aheadBase]]") + `)
				OR ([[ahead]].[[phase]]='completed' AND ` + blockCopySubPagesUnderWaySQL("[[ahead]]") + `)))))`
}

// blockMoveRowsLandingSQL is a move into a database's rows putting its blocks
// in as it lands (block_move_rows.go), which holds no move after it, nor its
// pages: a line it makes a page takes in the blocks inside it by a move of its
// own, which the move waits for.
func blockMoveRowsLandingSQL(move, base string) string {
	return `(` + move + `.[[phase]]='completed' AND json_extract(` + base + `.[[payload_json]],'$.rows') IS NOT NULL)`
}

// blockMovePagesAsTheyStand is a read scope that judges the pages named
// without the hold block moves and copies put on their pages, in whichever
// workspace each is (pagesAsTheyStand, for one workspace): what the person
// may do there apart from the move under way.
func blockMovePagesAsTheyStand(app core.App, principalID string, pageIDs ...string) (*accessMemoApp, error) {
	scope := &accessMemoApp{App: app, memo: map[any]accessMemoEntry{}}
	for _, pageID := range pageIDs {
		page, err := app.FindRecordById(pagesCollection, pageID)
		if errors.Is(err, sql.ErrNoRows) {
			// A page not there is refused as before.
			continue
		}
		if err != nil {
			return nil, err
		}
		key := pageFencesMemoKey{workspaceID: page.GetString("workspace")}
		if _, done := scope.memo[key]; !done {
			fences, err := workspacePageFences(scope, key.workspaceID)
			if err != nil {
				return nil, err
			}
			fences.Moving = false
			scope.memo[key] = accessMemoEntry{value: fences}
		}
		scope.memo[blockMoveFenceMemoKey{principalID: principalID, pageID: pageID}] = accessMemoEntry{value: false}
	}
	return scope, nil
}

// authorizeBlockMovePages judges the person's access to the pages a move or
// copy goes between as they stand: one another move holds, it waits its turn.
// Blocks don't leave a page whose content is being replaced: the replacement
// is taking them away. One a copy under way begins (goesOn) goes into a page in
// the trash too (copy_into_trashed_page.go).
func authorizeBlockMovePages(
	app core.App, actorID, sourcePageID, destinationPageID string, sourceRequirement permissionRequirement, goesOn bool,
) (source, destination pageAuthorization, err error) {
	asTheyStand, err := blockMovePagesAsTheyStand(app, actorID, sourcePageID, destinationPageID)
	if err != nil {
		return source, destination, err
	}
	if goesOn {
		leaveTrashAside(asTheyStand)
	}
	defer func() {
		// One whose way back is held has no turn to wait for (undo_hold_reading.go).
		if err == nil || pageAccessHeld(err) != "" {
			err = cmp.Or(refuseUnderHold(app, sourcePageID, destinationPageID), err)
		}
	}()
	if source, err = authorizePageBody(asTheyStand, actorID, sourcePageID, sourceRequirement); err != nil {
		return source, destination, err
	}
	if sourceRequirement != permissionWorkspaceRead {
		if err := refuseWhileWorkspaceMarkdownReplaces(app, sourcePageID, ""); err != nil {
			return source, destination, err
		}
	}
	destination, err = authorizePageBody(asTheyStand, actorID, destinationPageID, permissionWorkspaceWrite)
	return source, destination, err
}

// refuseBlockOnItsWay is errBlockMoveConflict for a block a move still under
// way takes from its page (one of the blocks it starts from): asked to move
// or be copied again meanwhile — a second request for the same block — it is
// refused at once, as when that move held its page, rather than waiting its
// turn to find the block gone.
func refuseBlockOnItsWay(app core.App, sourcePageID, blockID string) error {
	var moving int
	if err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_block_move_jobs}} [[move]]
			JOIN {{leafen_jobs}} [[base]] ON [[base]].[[id]]=[[move]].[[job_id]]
			JOIN {{leafen_block_move_items}} [[item]] ON [[item]].[[job_id]]=[[move]].[[job_id]]
				AND [[item]].[[block_id]]={:block} AND [[item]].[[depth]]=0
			WHERE [[move]].[[source_page_id]]={:page} AND [[move]].[[operation]]='move'
				AND [[base]].[[status]]='queued' AND [[move]].[[phase]] NOT IN ('completed','failed'))
	`).Bind(dbx.Params{"page": sourcePageID, "block": blockID}).Row(&moving); err != nil {
		return err
	}
	if moving != 0 {
		return errBlockMoveConflict
	}
	return nil
}

// blockMoveWaitsItsTurn says whether a move or copy asked before this one
// still holds one of its pages: one alive (its job still queued, its
// arrival change still to make too), or a copy whose sub-pages are still
// being copied.
func blockMoveWaitsItsTurn(app core.App, job storedBlockMoveJob) (bool, error) {
	var ahead int
	err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_block_move_jobs}} [[move]]
			JOIN {{leafen_jobs}} [[base]] ON [[base]].[[id]]=[[move]].[[job_id]]
			WHERE ([[move]].[[source_page_id]] IN ({:source},{:destination})
					OR [[move]].[[destination_page_id]] IN ({:source},{:destination}))
				AND [[move]].[[job_id]]!={:jobId}
				AND ([[move]].[[created_at]]<{:createdAt}
					OR ([[move]].[[created_at]]={:createdAt} AND [[move]].[[job_id]]<{:jobId}))
				AND (([[base]].[[status]]='queued' AND [[move]].[[phase]]!='failed' AND NOT ` + blockMoveRowsLandingSQL("[[move]]", "[[base]]") + `)
					OR ([[move]].[[phase]]='completed' AND ` + blockMoveActiveFenceSQL("[[move]]") + `)))
	`).Bind(dbx.Params{
		"source": job.SourcePageID, "destination": job.DestinationPageID,
		"jobId": job.ID, "createdAt": job.CreatedAt,
	}).Row(&ahead)
	return ahead != 0, err
}

// blockMoveTurnAhead says whether a move not yet begun waits its turn behind
// an earlier move or copy holding one of its pages (blockMoveWaitsItsTurn), or
// behind a replacement of one (blockMoveReplacedSQL).
func blockMoveTurnAhead(app core.App, job storedBlockMoveJob) (bool, error) {
	if job.Status != durableJobStatusQueued || job.Phase != blockMovePhaseDiscovering || job.Revision != 1 {
		return false, nil
	}
	if waits, err := blockMoveWaitsItsTurn(app, job); err != nil || waits {
		return waits, err
	}
	return blockMoveWaitsForReplacement(app, job)
}

// blockMoveWaitsForReplacement says whether a replacement holds a page of a
// move not yet begun.
func blockMoveWaitsForReplacement(app core.App, job storedBlockMoveJob) (bool, error) {
	var replaced int
	err := app.DB().NewQuery(`SELECT ` + blockMoveReplacedSQL("{:source}", "{:destination}", "{:operation}")).Bind(dbx.Params{
		"source": job.SourcePageID, "destination": job.DestinationPageID, "operation": job.Operation,
	}).Row(&replaced)
	return replaced != 0, err
}

// takeBlockMoveTurn says whether the move waits its turn still: before it
// has begun, while an earlier move or copy, or a replacement, holds one of its
// pages, it looks again a moment later, and notes that it waited
// (blockMoveTurnBegins).
func takeBlockMoveTurn(ctx context.Context, app core.App, jobID string) (bool, error) {
	job, err := loadBlockMoveJobByID(app, jobID, "")
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	waits, err := blockMoveTurnAhead(app, job)
	if err != nil || !waits {
		return false, err
	}
	next := time.Now().Add(blockMoveTurnLook).UTC().UnixMilli()
	if err := app.RunInTransaction(func(txApp core.App) error {
		if err := updateNativeCopyPayload(txApp, job.ID, func(value map[string]any) error {
			value["waited"] = true
			return nil
		}); err != nil {
			return err
		}
		_, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}} SET [[not_before]]=MAX([[not_before]],{:notBefore})
			WHERE [[id]]={:jobId} AND [[status]]='queued'
		`).Bind(dbx.Params{"notBefore": next, "jobId": job.ID}).Execute()
		return err
	}); err != nil {
		return false, err
	}
	// A caller that drives the move itself, looping till it ends, looks again no sooner.
	select {
	case <-ctx.Done():
	case <-time.After(blockMoveTurnLook / 2):
	}
	return true, nil
}

// blockMoveTurnBegins finds the blocks a move that waited its turn starts
// from where they are now: the move before it may have moved them within
// the page, or away from it. Gone from the page it leaves, the move is
// refused as one of a block not there; it says so.
func blockMoveTurnBegins(app core.App, job storedBlockMoveJob, placement blockMovePlacement) (bool, error) {
	if !placement.Waited || job.Revision != 1 {
		return true, nil
	}
	roots := []storedBlockMoveItem{}
	if err := app.DB().NewQuery(`
		SELECT [[block_id]],[[parent_id]],[[position]] FROM {{leafen_block_move_items}}
		WHERE [[job_id]]={:jobId} AND [[depth]]=0 AND [[block_id]]!={:sourcePageId}
	`).Bind(dbx.Params{"jobId": job.ID, "sourcePageId": job.SourcePageID}).All(&roots); err != nil {
		return false, err
	}
	for _, root := range roots {
		now := storedBlockMoveRoot{}
		err := app.DB().NewQuery(`
			SELECT [[id]],[[parent_id]],[[position]] FROM {{leafen_blocks}}
			WHERE [[owner]]={:ownerId} AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId} AND [[id]]={:blockId}
		`).Bind(dbx.Params{
			"ownerId": job.sourceOwner(), "workspaceId": job.sourceWorkspace(),
			"pageId": job.SourcePageID, "blockId": root.BlockID,
		}).One(&now)
		if errors.Is(err, sql.ErrNoRows) {
			job.ErrorCode = errorCodeBlockMoveNotFound
			return false, failBlockMove(app, job)
		}
		if err != nil {
			return false, err
		}
		if now.ParentID == root.ParentID && now.Position == root.Position {
			continue
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_block_move_items}} SET [[parent_id]]={:parentId},[[position]]={:position}
			WHERE [[job_id]]={:jobId} AND [[block_id]]={:blockId}
		`).Bind(dbx.Params{
			"parentId": now.ParentID, "position": now.Position, "jobId": job.ID, "blockId": root.BlockID,
		}).Execute(); err != nil {
			return false, err
		}
	}
	return true, nil
}
