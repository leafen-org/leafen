package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who may bring something back from the trash is who may change it: a
// restore is a change to the page (page_metadata.go) or to the database's
// item (database_row_trash_actions.go), which takes edit access. Someone who
// may only read or comment on it is told before the press — a page's
// restoreClosed, which dims the band's "페이지 복원" with why, and the trash
// window and its list leave out what they can't bring back, a page or an
// item of a database — rather than refused after it. An inline database
// alone in the trash comes back as a change to the page it is on
// (deleted_databases.go): its band reads that page's own edit access, and
// the trash's list of databases leaves out one whose page refuses it
// (deleted_database_list.go).

// pageRestoreClosedTo tells whether the reader may not bring the page back
// from the trash: it, or the page it went there with, refuses them a change.
func pageRestoreClosedTo(app core.App, readerID, pageID string) (bool, error) {
	_, err := authorizePage(app, readerID, pageID, permissionWorkspaceWrite)
	if isPermissionDenied(err) {
		return true, nil
	}
	return false, err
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
	if page.RestoreClosed = closed; closed {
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
