package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// One who moves a page keeps its full access where it goes: a member given
// a page in full by the page above it, who moves it
// under a page shared with them only to edit — a database row out of its
// database there too — finds "전체 허용" of their own on the moved page, its
// share window saying its sharing differs from the page above's, with
// "옮기기" still offered, and the move's "실행 취소" takes it back; a private
// page of the mover's moved so keeps it the same way. So
// the move's undo, and any later move or share of it, stays theirs. Nothing
// else of the old place's sharing goes with it: the workspace's reading of
// the page above the row stayed behind, the moved row taking the new page
// above's sharing besides. A page moved into a database on such a page, a
// row moved to a database on another page and a sub-page following its page
// block to another page keep it the same way. A move that didn't take the
// page's full access (a page turned out of its page, a block's own move
// taken back, an import's page) gives none.

// moverHoldsFullAccess reports whether the person about to move the page has
// its full access, which the move then keeps for them (keepMoverFullAccess);
// false for what isn't a move.
func moverHoldsFullAccess(app core.App, actorID, pageID string, moves bool) (bool, error) {
	if !moves {
		return false, nil
	}
	return mayMoveFromPage(app, actorID, pageID)
}

// keepMoverFullAccess gives the mover, who held the page's full access before
// the move, a share of full access of the page's own when its new place gives
// them less.
func keepMoverFullAccess(app core.App, actorID, workspaceID, pageID string, held bool, at int64) error {
	if !held {
		return nil
	}
	if keeps, err := mayMoveFromPage(app, actorID, pageID); err != nil || keeps {
		return err
	}
	return sharePageInFull(app, workspaceID, pageID, actorID, at)
}
