package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's visits — the recent pages, Home's, the search window's, the
// library's rows — ask who has a page, not what the person may do on it this
// moment (page_access_hold.go): a page an operation holds a while, its blocks
// being moved most of all, stays the visitor's, as pageVisitPlace counts a
// page (pageAccessDespiteHold), and so do a database its body holds and a
// database row's page under it. Asked while a move ran, those went missing:
// two databases moved onto a page from the library and put back by the
// notice's "실행 취소" left the library's rows without them until it was
// opened again, as the read of their rows answered without them meanwhile —
// the one left on its page as well as the one moved (2026-12-08).

// databaseVisitReadable is whether the reader has a database a page's body
// holds, for their visits to it: its page's reader, or one it alone is shared
// with (authorizeInlineDatabase), its page held a while or not.
func databaseVisitReadable(app core.App, userID, holderID, containerID string) error {
	_, err := pageAccessDespiteHold(authorizePageAccessRole(app, userID, holderID, pageAccessRoleView))
	if err == nil || !isPermissionDenied(err) {
		return err
	}
	_, err = pageAccessDespiteHold(authorizeInlineDatabase(app, userID, holderID, containerID, pageAccessRoleView))
	return err
}

// rowPageVisitDespiteHold is a database row's page as a read of it found it
// (authority, err), with a row refused only because an operation holds its
// database's page a while counted the reader's, read as it stands, as
// pageAccessDespiteHold counts a page.
func rowPageVisitDespiteHold(app core.App, userID, rowID string, authority databaseRowPageAuthority, err error) (databaseRowPageAuthority, error) {
	if !errors.Is(err, errDatabaseRowPageNotFound) {
		return authority, err
	}
	stored, readErr := loadDatabaseRowPageAuthority(app, rowID)
	if errors.Is(readErr, errDatabaseRowPageNotFound) {
		return authority, err
	}
	if readErr != nil {
		return authority, readErr
	}
	// Asked again: refused only as held, or admitted now that the hold ended.
	decided, decideErr := pageAccessDespiteHold(authorizeDatabaseRowPageRecord(app, userID, stored, pageAccessRoleView))
	if decideErr != nil {
		if isPermissionDenied(decideErr) {
			return authority, err
		}
		return authority, decideErr
	}
	if decided.Workspace.OwnerID != stored.OwnerID || decided.Workspace.WorkspaceID != stored.WorkspaceID {
		return authority, err
	}
	return stored, nil
}
