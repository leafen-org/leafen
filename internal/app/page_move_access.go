package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Moving a page, or blocks out of a page to another page, takes the page's
// full access, a guest's or a member's alike: its page "⋯" and every
// block's and database row's ⋮⋮ "옮기기" are dimmed
// without it, with the same reason (the web's movesFromPage). Within its page
// a block moves by any edit, and a copy anywhere takes only reading it.

// mayMoveFromPage reports whether the actor has the full access a move of the
// page, or of blocks out of it, asks: the one rule a page's own move, the
// sub-pages that go with their blocks and a block's move to another page
// keep. It is the full access to the page's body, the one its menus read to
// dim "옮기기" (readPageActionAccess): a database page's by the row page's
// own role — what the page holding its database gives, or its own shares —
// as its share window reads it, a template page's by its database's page,
// any other page's by its page access. A page's access alone gives a
// database page no more than reading, which would keep its blocks there.
func mayMoveFromPage(app core.App, actorID, pageID string) (bool, error) {
	if _, err := authorizePageBody(app, actorID, pageID, permissionWorkspaceOwner); err != nil {
		if isPermissionDenied(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// A page leaves the page it is in — moved under another page or to another
// place, or put in the trash — only for one who may edit that page too, a
// member's, an owner's and a guest's alike: a workspace
// owner given full access to a page under another member's private page has
// "옮기기" and "휴지통으로 이동" dimmed in its "⋯", the tip saying the page
// above must be theirs to edit, while that member has both. So a page under someone's private
// page can't be taken out of it by one it was shared with, and no one's page
// goes from under them unseen. A database item's page is its database's to
// keep, as before. A page at the top of a teamspace has the teamspace above
// it: it leaves only for one who may edit there, so one outside the
// teamspace, or who only reads it, doesn't take a page out of it or put it in
// the trash by being given that page alone, in full or to edit. A page at the
// top of private pages has nothing above: a member's leaves it by the move's
// own asks. A guest's page at the top of either tops what is shared with
// them, under no page they edit, so it stays, as their trash of it does
// (page_metadata_guest.go), the sidebar dimming a guest's "옮기기" there. Its
// menus read the same rule (readPageActionAccess's aboveClosed), and so does a
// copy at the top of a teamspace (pageDuplicationTopPlaced); its order among the pages
// beside it is an edit, as before.

// pageAboveClosedTo reports whether the actor may not edit where the page
// `page` is — the page it is in, or the teamspace it tops — or, a guest, has
// no page above it at all, so it can't leave there: moved elsewhere or sent
// to the trash.
func pageAboveClosedTo(app core.App, actorID string, page *core.Record) (bool, error) {
	parentID := page.GetString("parent_id")
	if page.GetString("data_source_id") != "" {
		return false, nil
	}
	if parentID == "" {
		if guest, err := workspaceGuest(app, actorID, page.GetString("workspace")); err != nil || guest {
			return guest, err
		}
		return teamspaceTopClosedTo(app, actorID, page.GetString("workspace"), page.GetString("teamspace_id"))
	}
	if _, err := authorizePageBody(app, actorID, parentID, permissionWorkspaceWrite); err != nil {
		if isPermissionDenied(err) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

// teamspaceTopClosedTo reports whether the actor may not edit at the top of
// the teamspace; no teamspace, private pages, closes none.
func teamspaceTopClosedTo(app core.App, actorID, workspaceID, teamspaceID string) (bool, error) {
	if teamspaceID == "" {
		return false, nil
	}
	role, err := effectiveTeamspaceTopRole(app, actorID, workspaceID, teamspaceID)
	return err == nil && role < pageAccessRoleEdit, err
}

// pageAboveClosedReason is why a page's move or trash was refused for want of
// leave to edit the page it is in; teamspaceTopClosedReason, the teamspace it
// tops; pageTopClosedReason, a guest's move of a page at the top of what is
// shared with them, said as their trash of it is.
const (
	pageAboveClosedReason    = "moving a page elsewhere or to the trash takes leave to edit the page it is in"
	teamspaceTopClosedReason = "moving a page elsewhere or to the trash from the top of a teamspace takes leave to edit in that teamspace"
	pageTopClosedReason      = "a guest moves a page elsewhere only from under a page they may edit"
)

// pageLeavingAboveRefusal refuses a page change that takes the page out of
// where it is (`leaving`) — to the trash, under another page or to another
// place — to one who may not edit there (pageAboveClosedTo); a restore its
// trash puts at the top is no move.
func pageLeavingAboveRefusal(app core.App, actorID string, page *core.Record, leaving bool) (*pageParentRefusal, error) {
	if !leaving {
		return nil, nil
	}
	closed, err := pageAboveClosedTo(app, actorID, page)
	if err != nil || !closed {
		return nil, err
	}
	if page.GetString("parent_id") != "" {
		return refusedPlace(true, pageAboveClosedReason, false, true), nil
	}
	if guest, err := workspaceGuest(app, actorID, page.GetString("workspace")); err != nil || guest {
		return refusedPlace(guest, pageTopClosedReason, false, true), err
	}
	return refusedPlace(true, teamspaceTopClosedReason, false, true), nil
}

// refuseBlocksToReadOnlyPage is errBlockMoveToReadOnlyPage for blocks moved
// or copied to a page the person may read, or comment on, but not edit,
// said as every way that sends something there says it
// (destination_read_only_refusal.go). A page they can't read, or one held by
// an operation under way, is the admission's to answer, as before.
func refuseBlocksToReadOnlyPage(app core.App, actorID, destinationPageID string) error {
	viewOnly, err := pageViewOnlyFor(app, actorID, destinationPageID)
	if err != nil {
		return err
	}
	if viewOnly {
		return errBlockMoveToReadOnlyPage
	}
	return nil
}

// refuseBlockLeavingPage is errBlockMoveNeedsFullAccess for a block a person
// moves to another page without the full access to the page it leaves
// (mayMoveFromPage) — the editor's "옮기기" and blocks dropped on a page in
// the sidebar, an agent's or a connection's move alike. Without it a move
// still goes where it keeps the block among the same pages, or takes back a
// move of the person's own, as the editor's other ways of moving blocks
// across pages do: into a page inside the one it leaves, or the page that
// one is inside (a database turned into a page of its own and back, a block
// brought back from the row it went in as); back to the page their own move
// took it from (its ⌘Z); or between a synced copy and its original (lines
// moved across the copy's edge); or a page they turned out of it
// (pageTurnedOutBy). A copy, or a move within its page, isn't asked. One who
// can't edit the page it leaves is refused as before.
func refuseBlockLeavingPage(app core.App, actorID, blockID, sourcePageID, destinationPageID, operation string) error {
	return refuseBlocksLeavingPage(app, actorID, []string{blockID}, sourcePageID, destinationPageID, operation)
}

// refuseBlocksLeavingPage is refuseBlockLeavingPage for the blocks one move
// takes: what the pages allow asked once, then what each block does. Asked
// all of it for each block, a move of 5,000 lines waited 17 seconds for the
// server to take it in, 3 so (2026-12-01, NAS-class server).
func refuseBlocksLeavingPage(app core.App, actorID string, blockIDs []string, sourcePageID, destinationPageID, operation string) error {
	if operation, ok := normalizeBlockMoveOperation(operation); !ok || operation != blockMoveOperationMove ||
		sourcePageID == destinationPageID || len(blockIDs) == 0 {
		return nil
	}
	// Asked of its pages as they stand: one another move holds, it waits its turn (block_move_turns.go).
	app, err := blockMovePagesAsTheyStand(app, actorID, sourcePageID, destinationPageID)
	if err != nil {
		return err
	}
	if _, err := authorizePageBody(app, actorID, sourcePageID, permissionWorkspaceWrite); err != nil {
		return err
	}
	for _, allowed := range []func() (bool, error){
		func() (bool, error) { return mayMoveFromPage(app, actorID, sourcePageID) },
		func() (bool, error) { return pageAncestryIncludes(app, destinationPageID, sourcePageID) },
		func() (bool, error) { return pageAncestryIncludes(app, sourcePageID, destinationPageID) },
		func() (bool, error) { return syncedCopyJoinsPages(app, sourcePageID, destinationPageID) },
	} {
		if ok, err := allowed(); err != nil || ok {
			return err
		}
	}
	for _, blockID := range blockIDs {
		allowed, err := blockMovedHereBy(app, actorID, blockID, destinationPageID, sourcePageID)
		if err == nil && !allowed {
			allowed, err = pageTurnedOutBy(app, actorID, blockID, sourcePageID)
		}
		if err != nil {
			return err
		}
		if !allowed {
			return errBlockMoveNeedsFullAccess
		}
	}
	return nil
}

// blockMovedHereBy reports whether the actor's own finished move took the
// block from `from` to `to`: the block it named, or one taken with it.
func blockMovedHereBy(app core.App, actorID, blockID, from, to string) (bool, error) {
	var found int
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_block_move_jobs}}
		WHERE [[source_page_id]] = {:from} AND [[phase]] = {:completed} AND [[destination_page_id]] = {:to}
			AND [[actor_id]] = {:actor} AND [[operation]] = {:move}
			AND ({:block} IN ([[root_block_id]], [[target_root_block_id]]) OR EXISTS(
				SELECT 1 FROM {{leafen_block_move_items}} [[item]]
				WHERE [[item]].[[job_id]]={{leafen_block_move_jobs}}.[[job_id]] AND [[item]].[[block_id]]={:block} AND [[item]].[[depth]]=0))
	`).Bind(dbx.Params{
		"from": from, "to": to, "actor": actorID, "block": blockID,
		"completed": blockMovePhaseCompleted, "move": blockMoveOperationMove,
	}).Row(&found)
	return found > 0, err
}

// syncedCopyJoinsPages reports whether a synced copy on one of the pages
// shows an original on the other.
func syncedCopyJoinsPages(app core.App, pageA, pageB string) (bool, error) {
	var found int
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_blocks}} AS [[copy]]
		CROSS JOIN {{leafen_blocks}} AS [[original]]
			ON [[original]].[[id]] = json_extract([[copy]].[[content]], '$.syncedBlockId')
		WHERE [[copy]].[[page_id]] IN ({:a}, {:b}) AND [[copy]].[[type]] = 'synced_block' AND json_valid([[copy]].[[content]])
			AND [[original]].[[owner]] = [[copy]].[[owner]]
			AND [[original]].[[page_id]] = CASE [[copy]].[[page_id]] WHEN {:a} THEN {:b} ELSE {:a} END
	`).Bind(dbx.Params{"a": pageA, "b": pageB}).Row(&found)
	return found > 0, err
}

// Lines turned into a page in another page ("전환 › 페이지 위치:") make a
// page there for anyone who edits both pages — a guest given edit too,
// though their "옮기기" is dimmed and a page they make is theirs only to
// edit (a page they make with "/페이지" gives them "편집 허용" in its share
// window and dims "옮기기" in both its menus, while "전환 › 페이지 위치:"
// takes a line to another page they edit as a page, leaving its link). The
// editor turns the
// lines into pages where they are, leaves the pages' links and moves the
// pages (turnBlocksIntoPageIn), so such a page goes without the full access a
// move asks, and its ⌘Z brings it back by the person's own move.

// pageTurnedOutBy reports whether the page is one the actor turned out of the
// page it leaves: made by them there, its link left there, and holding
// nothing of anyone else's — no share of its own or cut from the page above,
// and no page someone else made, it or one below it.
func pageTurnedOutBy(app core.App, actorID, pageID, sourcePageID string) (bool, error) {
	var turned int
	err := app.DB().NewQuery(`
		WITH RECURSIVE [[tree]]([[id]]) AS (
			SELECT [[id]] FROM {{leafen_pages}}
			WHERE [[id]] = {:page} AND [[parent_id]] = {:source} AND [[created_by]] = {:actor}
			UNION
			SELECT [[below]].[[id]] FROM [[tree]]
			CROSS JOIN {{leafen_pages}} AS [[below]] ON [[below]].[[parent_id]] = [[tree]].[[id]]
		)
		SELECT EXISTS(SELECT 1 FROM [[tree]])
			AND NOT EXISTS(SELECT 1 FROM [[tree]] CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[tree]].[[id]]
				WHERE [[page]].[[created_by]] != {:actor})
			AND NOT EXISTS(SELECT 1 FROM [[tree]] CROSS JOIN {{leafen_page_permissions}} AS [[share]] ON [[share]].[[page_id]] = [[tree]].[[id]])
			AND NOT EXISTS(SELECT 1 FROM [[tree]] CROSS JOIN {{leafen_page_share_unlinks}} AS [[unlink]] ON [[unlink]].[[page_id]] = [[tree]].[[id]])
			AND EXISTS(SELECT 1 FROM {{leafen_blocks}}
				WHERE [[page_id]] = {:source} AND [[type]] = 'link_to_page' AND json_valid([[content]])
					AND json_extract([[content]], '$.childPageId') = {:page})
	`).Bind(dbx.Params{"page": pageID, "source": sourcePageID, "actor": actorID}).Row(&turned)
	return turned != 0, err
}

// pageMayFollowBlocks reports whether a sub-page may go with its blocks from
// one page to another: by the full access a move asks, as a page the actor
// turned out of the page it leaves, or back where the actor's own move took
// it from.
func pageMayFollowBlocks(app core.App, actorID, pageID, sourcePageID, destinationPageID string) (bool, error) {
	for _, allowed := range []func() (bool, error){
		func() (bool, error) { return mayMoveFromPage(app, actorID, pageID) },
		func() (bool, error) { return pageTurnedOutBy(app, actorID, pageID, sourcePageID) },
		func() (bool, error) { return blockMovedHereBy(app, actorID, pageID, destinationPageID, sourcePageID) },
	} {
		if ok, err := allowed(); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}
