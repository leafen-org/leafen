package app

import (
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who deletes a page in the trash for good. It takes the page's full access
// and, as its move elsewhere and to the trash do (page_move_access.go), leave
// to edit where the page is — the page it is in, or the teamspace it tops: a
// page only its place's people may put in the trash isn't lost for good by
// one it was shared with alone, in full, someone outside the teamspace, a
// restricted member and a guest alike. Its place is asked as it stands, in
// the trash or not: a page deleted for good on its own after the page it is
// in went there, or a database's item whose page holds it, goes by the same
// rule. Bringing it back takes editing the page alone, as before
// (page_trash_restore_access.go).
//
// One judgement for every road a person's deletion takes: the app's trash and
// a trashed page's band, which are told before the press (deleteClosed), a
// key's or an agent's call, refused before its person is asked, and emptying
// the trash, which leaves such a page there. The system's own work — the
// trash's 30 days ending — asks no one's place, and the workspace's content
// console keeps its own judgement (administrator_workspace_content_actions.go).

// errPageDeletionForGoodClosed is a deletion for good refused to one with the
// page's full access who may not edit where it is, with why (refuse).
var errPageDeletionForGoodClosed = fmt.Errorf("the page's place refuses its deletion for good: %w", permissionDenied())

const (
	pageDeletionForGoodAboveReason     = "deleting a page for good takes leave to edit the page it is in"
	pageDeletionForGoodTeamspaceReason = "deleting a page for good from the top of a teamspace takes leave to edit in that teamspace"
	pageDeletionForGoodGuestReason     = "a guest deletes a page for good only from under a page they may edit"
)

// authorizePageDeletionForGood authorizes the subject to delete the page for
// good: its full access and, a person's, its place's.
func authorizePageDeletionForGood(app core.App, subject pageAccessSubject, pageID string) (pageAuthorization, error) {
	authorization, err := subject.authorizePage(app, pageID, permissionWorkspaceOwner)
	if err != nil {
		return pageAuthorization{}, err
	}
	person, asked := subject.(personAccessSubject)
	if !asked {
		return authorization, nil
	}
	page, actorID := authorization.Page, person.actorID()
	closed, err := pageAboveInTrashClosedTo(app, actorID, page)
	if err != nil || !closed {
		return authorization, err
	}
	reason := pageDeletionForGoodTeamspaceReason
	if page.GetString("parent_id") != "" {
		reason = pageDeletionForGoodAboveReason
	} else if guest, err := workspaceGuest(app, actorID, page.GetString("workspace")); err != nil {
		return pageAuthorization{}, err
	} else if guest {
		reason = pageDeletionForGoodGuestReason
	}
	return pageAuthorization{}, refuse(errPageDeletionForGoodClosed, "%s", reason)
}

// pageAboveInTrashClosedTo is pageAboveClosedTo for a page whose page above
// may be in the trash too. A page there still answers who may edit it; a
// database's item and a template there take no change from anyone, so the
// role the person has on it answers instead.
func pageAboveInTrashClosedTo(app core.App, actorID string, page *core.Record) (bool, error) {
	closed, err := pageAboveClosedTo(app, actorID, page)
	parentID := page.GetString("parent_id")
	if err != nil || !closed || parentID == "" {
		return closed, err
	}
	above, err := authorizePage(app, actorID, parentID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return true, nil
	}
	return err == nil && above.AccessRole < pageAccessRoleEdit, err
}

// What keeps a reader from deleting a page in the trash for good, on its
// read (deleteClosed): their own access to it, short of full, which the pages
// under it have from it too; or, theirs in full, where it is, which keeps none
// of those under it.
const (
	pageDeletionForGoodClosedByAccess = "access"
	pageDeletionForGoodClosedByPlace  = "place"
)

// pageDeletionForGoodClosedTo tells what keeps the reader from deleting the
// page in the trash for good, for its button to be dim before the press; ""
// for one they may.
func pageDeletionForGoodClosedTo(app core.App, readerID, pageID string) (string, error) {
	_, err := authorizePageDeletionForGood(app, personAccessSubject(readerID), pageID)
	switch {
	case errors.Is(err, errPageDeletionForGoodClosed):
		return pageDeletionForGoodClosedByPlace, nil
	case isPermissionDenied(err):
		return pageDeletionForGoodClosedByAccess, nil
	}
	return "", err
}
