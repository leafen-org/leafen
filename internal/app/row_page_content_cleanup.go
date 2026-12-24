package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database page can hold databases of its own. When its row goes, the page
// content kept under the row's ID (its databases, their rows and views, its
// documents and history) goes too, as a permanently deleted page's does: the
// row's deletion queues the page, and the trash retention runner clears it
// with the permanent deletion lanes. The rows of the databases it held queue
// their own pages in turn.

const (
	rowPageContentCleanupTable = "leafen_row_page_content_cleanup"
	// rowPageContentCleanupTurn bounds the lane runs of one runner turn.
	rowPageContentCleanupTurn = 90
)

// wakeRowPageContentCleanup wakes the trash retention runner once the
// change it is part of commits, while the queue holds a page: every deletion
// that can queue one — a row's or a template's, by its trigger — calls it, so
// the page's content goes at once rather than within
// rowPageContentCleanupWait.
func wakeRowPageContentCleanup(app core.App) error {
	var queued bool
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_row_page_content_cleanup}})`).Row(&queued); err != nil {
		return err
	}
	if queued {
		notifyRecoverableBlockTrashRetentionAfterCommit(app)
	}
	return nil
}

// cleanRowPageContentSlice clears a bounded part of one queued database
// page's content and reports whether more is queued. A page that fails rests,
// the others going on (block_trash_purge.go).
func cleanRowPageContentSlice(app core.App) (bool, error) {
	params := dbx.Params{}
	leftOut := ` WHERE 1` + trashRetentionLeftOut(app, trashRetentionRowContent, "[[page_id]]", params)
	pageID := ""
	err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_row_page_content_cleanup}}` + leftOut + `
		ORDER BY [[queued_at]], [[page_id]] LIMIT 1`).Bind(params).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := retireTrashItem(app, trashRetentionRowContent, pageID, func(txApp core.App) error {
		return cleanRowPageContentOf(txApp, pageID)
	}); err != nil {
		return false, err
	}
	params = dbx.Params{}
	leftOut = ` WHERE 1` + trashRetentionLeftOut(app, trashRetentionRowContent, "[[page_id]]", params)
	var more bool
	err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_row_page_content_cleanup}}` + leftOut + `)`).Bind(params).Row(&more)
	return more, err
}

// cleanRowPageContentSliceIn is cleanRowPageContentSlice for one workspace's
// queue: a workspace being deleted clears its own before its queue goes
// (workspace_deletion_cleanup.go), and stops at a page that fails.
func cleanRowPageContentSliceIn(app core.App, workspaceID string) (bool, error) {
	// The workspace's first by its own order
	// (idx_leafen_row_page_content_cleanup_workspace_queue), not a walk of the
	// whole queue past other workspaces' entries; and whether any is left.
	pageID := ""
	err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_row_page_content_cleanup}} WHERE [[workspace_id]] = {:workspace}
		ORDER BY [[queued_at]], [[page_id]] LIMIT 1`).Bind(dbx.Params{"workspace": workspaceID}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := cleanRowPageContentOf(app, pageID); err != nil {
		return false, err
	}
	var more bool
	err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_row_page_content_cleanup}} WHERE [[workspace_id]] = {:workspace})`).
		Bind(dbx.Params{"workspace": workspaceID}).Row(&more)
	return more, err
}

// cleanRowPageContentOf clears a bounded part of a queued database page's
// content, and takes the page off the queue once it is all gone.
func cleanRowPageContentOf(app core.App, pageID string) error {
	lane := 0
	if err := app.DB().NewQuery(`SELECT [[lane]] FROM {{leafen_row_page_content_cleanup}} WHERE [[page_id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&lane); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	// The row page is gone; a page of the same ID again would not be its.
	var page int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&page); err != nil {
		return err
	}
	for runs := 0; page == 0 && lane < pagePermanentDeleteCleanupLaneCount && runs < rowPageContentCleanupTurn; runs++ {
		more, err := cleanPagePermanentDeleteResidueLane(app, pageID, lane)
		if err != nil {
			return err
		}
		if !more {
			lane++
		}
	}
	if page != 0 || lane >= pagePermanentDeleteCleanupLaneCount {
		// What its versions held waits for its cleanup now.
		notifyProductFileReferenceCleanupAfterCommit(app)
		_, err := app.DB().NewQuery(`DELETE FROM {{leafen_row_page_content_cleanup}} WHERE [[page_id]] = {:id}`).
			Bind(dbx.Params{"id": pageID}).Execute()
		return err
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_row_page_content_cleanup}} SET [[lane]] = {:lane} WHERE [[page_id]] = {:id}`).
		Bind(dbx.Params{"id": pageID, "lane": lane}).Execute()
	return err
}
