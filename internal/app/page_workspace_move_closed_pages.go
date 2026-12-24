package app

import (
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move to another workspace takes only a tree its mover opens whole. With
// a page under it closed to them — a sub-page or a database's item whose
// sharing was set apart from them, and what is under it — the move is
// refused, its plan counting those pages (closedPages): a move to another
// workspace never takes a page its mover can't open, and a copy of what
// they open stands instead. Taken along, such a page went to a workspace of the
// mover's, the old workspace's shares cut: the mover opened what had been
// kept from them and those who kept it lost it. A copy takes only the pages
// its maker opens (page_duplication_guest.go), so the refusal and the
// screen's card point to that. Admitted, the move holds its pages, so no
// share of them changes before it ends. The pages closed to the mover are
// the ones a move within the workspace leaves their own access
// (page_place_move_closed.go).

// errorCodePageWorkspaceMoveClosedPages refuses a move with pages under it
// its mover may not open.
const errorCodePageWorkspaceMoveClosedPages = "LEAFEN_PAGE_WORKSPACE_MOVE_CLOSED_PAGES"

// pageWorkspaceMoveClosedPages counts the move's pages under its page that
// its mover may not open — each with the pages under it — judged as they
// stand and despite the hold the move itself puts on them.
func pageWorkspaceMoveClosedPages(app core.App, move storedPageWorkspaceMove) (int, error) {
	closed, err := pagesClosedToMover(app, move.ActorID, move.SourceOwnerID, move.SourceWorkspaceID, move.RootPageID)
	if err != nil || len(closed) == 0 {
		return 0, err
	}
	params, err := pageTreeParams(move.SourceOwnerID, move.SourceWorkspaceID, closed, nil)
	if err != nil {
		return 0, err
	}
	count := 0
	err = app.DB().NewQuery(pageTreeSQL + `
		SELECT COUNT(*) FROM [[tree]]
		CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[tree]].[[id]] AND [[page]].[[workspace]] = {:workspaceId}
	`).Bind(params).Row(&count)
	return count, err
}

// pageWorkspaceMoveClosedPagesRefused is a move's refusal for the pages
// under its page its mover may not open, with the way that remains.
func pageWorkspaceMoveClosedPagesRefused(closed int) error {
	pages, are := "pages", "are"
	if closed == 1 {
		pages, are = "page", "is"
	}
	return refusedFor(http.StatusConflict, errorCodePageWorkspaceMoveClosedPages, fmt.Sprintf(
		"%d %s under this page %s closed to you, and a move to another workspace takes every page under it, so it can't move. "+
			"Duplicate it there instead (POST /pages/{pageId}/duplicate with destinationWorkspaceId): a copy takes only the pages you can open.",
		closed, pages, are), apiErrorField{Name: "pageId", Problem: "pages under it are closed to you"})
}
