package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who may bring something back from the trash is who may change it: a
// restore is a change to the page (page_metadata.go) or to the database's
// item (database_row_trash_actions.go), which takes edit access. One that
// comes back at the top of a teamspace is put there, as a page moved or made
// there is, so it takes leave to edit in the teamspace too, which one given
// that page alone hasn't (pageRestoredAtTopRefusal). Someone who
// may only read or comment on it is told before the press — a page's
// restoreClosed, which dims the band's "페이지 복원" with why, and the trash
// window and its list leave out what they can't bring back, a page or an
// item of a database — rather than refused after it. An inline database
// alone in the trash comes back as a change to the page it is on
// (deleted_databases.go): its band reads that page's own edit access, and
// the trash's list of databases leaves out one whose page refuses it
// (deleted_database_list.go).

// What keeps a reader from bringing a page back from the trash
// (restoreClosedBy), as for its deletion for good: their access to it, which
// the pages under it have from it too, or the top of the teamspace it comes
// back to, which none of those under it does.
const (
	pageRestoreClosedByAccess = pageDeletionForGoodClosedByAccess
	pageRestoreClosedByPlace  = pageDeletionForGoodClosedByPlace
)

// pageRestoreClosedTo tells what keeps the reader from bringing the page back
// from the trash, "" for nothing: it, or the page it went there with, refuses
// them a change, or the teamspace it comes back to the top of does.
func pageRestoreClosedTo(app core.App, readerID, pageID string) (string, error) {
	authorization, err := authorizePage(app, readerID, pageID, permissionWorkspaceWrite)
	if isPermissionDenied(err) {
		return pageRestoreClosedByAccess, nil
	}
	if err != nil {
		return "", err
	}
	if closed, err := pageRestoredTopClosedTo(app, readerID, authorization.Page); err != nil || !closed {
		return "", err
	}
	return pageRestoreClosedByPlace, nil
}

// pageRestoredTopClosedTo tells whether the page, in the trash itself, comes
// back to the top of a teamspace the person may not edit in. One under a page
// in the trash comes back to private pages, and one in another page there.
func pageRestoredTopClosedTo(app core.App, actorID string, page *core.Record) (bool, error) {
	if !page.GetBool("in_trash") || page.GetString("parent_id") != "" || isDatabaseRowPageRecord(page) {
		return false, nil
	}
	return teamspaceTopClosedTo(app, actorID, page.GetString("workspace"), page.GetString("teamspace_id"))
}

// pageRestoredAtTopRefusal refuses a page's return from the trash to the top
// of a teamspace to one who may not edit there.
func pageRestoredAtTopRefusal(app core.App, actorID string, page *core.Record, input pageMetadataInput) (*pageParentRefusal, error) {
	if input.InTrash || input.ParentID != "" {
		return nil, nil
	}
	closed, err := pageRestoredTopClosedTo(app, actorID, page)
	return refusedPlace(closed, "bringing a page back to the top of a teamspace takes leave to edit in that teamspace", false, true), err
}

// markTrashedPagesClosed marks, of the pages a reader is given, those in the
// trash they may not bring back, and those they may not delete for good. Only
// a page in the trash is asked: one under it goes by it (web restoreClosedFor, deleteClosedFor).
func markTrashedPagesClosed(app core.App, readerID string, pages []pageResponse) error {
	memo := withAccessMemo(app)
	for index := range pages {
		if !pages[index].InTrash {
			continue
		}
		if err := markTrashedPageClosed(memo, readerID, &pages[index]); err != nil {
			return err
		}
	}
	return nil
}

// markTrashedPageClosed marks what a page in the trash refuses its reader:
// its restore, and its deletion for good (page_permanent_delete_access.go),
// which one they may not change refuses them too.
func markTrashedPageClosed(app core.App, readerID string, page *pageResponse) error {
	closed, err := pageRestoreClosedTo(app, readerID, page.ID)
	if err != nil {
		return err
	}
	page.RestoreClosed, page.RestoreClosedBy = closed != "", closed
	if closed == pageRestoreClosedByAccess {
		page.DeleteClosed = pageDeletionForGoodClosedByAccess
		return nil
	}
	page.DeleteClosed, err = pageDeletionForGoodClosedTo(app, readerID, page.ID)
	return err
}

// databaseRowRestoreClosedTo tells whether the reader may not bring an item
// of a database back from the trash: its database refuses them a change —
// its page, and its own share where it has one. An item shared with them on
// its own to edit, the database theirs to read only, goes to the trash by
// them and comes back by the toast that says so, but its band and the trash
// offer none (database_row_trash_by_share.go).
// `pageWritable` is the database's page's answer, read once for its items.
func databaseRowRestoreClosedTo(app core.App, readerID, rowID string, pageWritable bool) (bool, error) {
	if pageWritable {
		return false, nil
	}
	// One they reach no more (a deleted template, which its page brings back
	// alone) is closed to them alike.
	authority, err := loadDatabaseRowPageAuthority(app, rowID)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	_, err = authorizeRowDatabase(app, readerID, authority, permissionWorkspaceWrite)
	if isPermissionDenied(err) {
		return true, nil
	}
	return false, err
}

// markPageReadInTrashClosed is markTrashedPageClosed for a page read alone,
// itself in the trash or under a page there; one outside it has nothing to
// bring back or delete for good.
func markPageReadInTrashClosed(app core.App, readerID string, page *pageResponse) error {
	trashed, err := pageInTrashPath(app, page.ID)
	if err != nil || !trashed {
		return err
	}
	return markTrashedPageClosed(withAccessMemo(app), readerID, page)
}
