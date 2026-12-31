package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page under an operation that holds it for a while — its blocks being
// moved, a deletion job removing it, a wiki's change, its copy — takes no edits
// until it is done. That isn't a matter of permission: the page says why
// and that it will take edits again, rather than that the person may no
// longer edit (2026-10-16: an owner's page being copied read as read-only
// for them, with "request edit access").
const (
	pageBusyMoving   = "moving"
	pageBusyDeleting = "deleting"
	pageBusyWiki     = "wiki"
	pageBusyCopying  = "copying"
	// The page's workspace moved to another server (workspace_move_fence.go).
	pageBusyWorkspaceMoved = "workspaceMoved"
	// The page's workspace is being moved: it takes edits again if the move
	// stops, so it isn't said to have moved (2026-11-07: "옮겨져" while the
	// move was still bundling it).
	pageBusyWorkspaceSending = "workspaceSending"
	// The page is moving to another workspace on this server
	// (page_workspace_move.go): it takes edits again there once it arrives,
	// or here if the move goes back.
	pageBusyWorkspaceMoving = "workspaceMoving"
	// The page's content is being replaced from Markdown, which leaves it
	// open to read (page_replacing_refusal.go).
	pageBusyReplacing = "replacing"
	// Files are coming into the page or one under it: it takes edits, and
	// only a move of it to another workspace waits (page_workspace_move_imports.go).
	pageBusyImporting = "importing"
)

// pageBusyReason says which operation holds the page, or the page above it,
// or "" when none does.
func pageBusyReason(app core.App, pageID string) (string, error) {
	return pageBusyReasonOf(app, pageID, true)
}

// pageBusyReasonOf is pageBusyReason, its databases being copied into the
// page counted when copies is set (database_row_page_database_copies.go).
func pageBusyReasonOf(app core.App, pageID string, copies bool) (string, error) {
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if err != nil {
		return "", err
	}
	if _, moved := workspaceMovedTo(app, page.GetString("workspace")); moved {
		if readWorkspaceMoveOut(app, page.GetString("workspace")).State == workspaceMoveSending {
			return pageBusyWorkspaceSending, nil
		}
		return pageBusyWorkspaceMoved, nil
	}
	underWay, err := pageDuplicationTargetUnderWay(app, page)
	if err != nil {
		return "", err
	}
	if underWay {
		return pageBusyCopying, nil
	}
	// Its databases being copied into it, by their copies' moves too.
	if copies {
		if copying, err := rowPageDatabasesCopying(app, pageID); err != nil || copying {
			return pageBusyCopyingDatabases, err
		}
	}
	fences, err := workspacePageFences(app, page.GetString("workspace"))
	if err != nil {
		return "", err
	}
	checks := []struct {
		on     bool
		reason string
		active func(core.App, string) (bool, error)
	}{
		{fences.Moving, pageBusyMoving, blockMovePageFenceActive},
		// A deletion job under way; a page in its 30 days is gone, not busy
		// (page_deletion_running.go).
		{fences.Deleting, pageBusyDeleting, pagePermanentDeleteRunning},
		{fences.Wiki, pageBusyWiki, wikiMutationFenceActive},
		{fences.Duplicating, pageBusyCopying, pageDuplicationHeldFenceActive},
		{fences.WorkspaceMoving, pageBusyWorkspaceMoving, pageWorkspaceMoveHeldPage},
	}
	for _, check := range checks {
		if !check.on {
			continue
		}
		active, err := check.active(app, pageID)
		if err != nil {
			return check.reason, err
		}
		if !active {
			continue
		}
		// A move whose way back is held leaves the page open to read (undo_hold_reading.go).
		switch check.reason {
		case pageBusyMoving:
			return blockMoveHoldOn(app, pageID)
		case pageBusyWorkspaceMoving:
			return pageWorkspaceMoveHoldOn(app, pageID)
		}
		return check.reason, nil
	}
	return heldAbove(app, page)
}

// pageBusyForMember is the operation holding the page, told only to someone
// for whom a refusal there is about the operation; to anyone else it stays
// "not found". Blocks being moved, a wiki's change or a copy are told to
// whoever may open the page apart from them — a member it opens to, or a
// guest it is shared with (page_access_hold.go; 2026-11-23: a member a
// private page wasn't shared with heard it held, and a guest it was shared
// with heard it not found); its workspace moving to another server to a member
// of it and to whoever reads the page; a deletion job removing it, or its
// databases being copied into it, which the page's decision doesn't tell
// apart, to a member of its workspace. A page in its 30 days after a
// deletion for good is held by none: it is not found (page_deletion_running.go).
func pageBusyForMember(app core.App, principalID, pageID string) string {
	return pageBusyForMemberOf(app, principalID, pageID, true)
}

// pageBusyForMemberOf is pageBusyForMember, its databases being copied into
// the page counted when copies is set (pageBusyReasonOf).
func pageBusyForMemberOf(app core.App, principalID, pageID string, copies bool) string {
	busy, err := pageBusyReasonOf(app, pageID, copies)
	// dropped read: words only; unread, the page isn't said to be busy
	if err != nil || busy == "" {
		return ""
	}
	switch busy {
	case pageBusyMoving, pageBusyWiki, pageBusyCopying, pageBusyWorkspaceMoving, pageBusyMovingBack, pageBusyDatabaseMovingBack,
		pageBusyWorkspaceMovingBack:
		if _, err := pageAccessDespiteHold(authorizePageAccessRole(app, principalID, pageID, pageAccessRoleView)); err != nil && !heldBackToldTo(app, principalID, pageID, busy) {
			return ""
		}
		return busy
	case pageBusyWorkspaceMoved, pageBusyWorkspaceSending:
		if pageReadBesideMove(app, principalID, pageID) {
			return busy
		}
	}
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	// dropped read: words only; unread, the page isn't said to be busy
	if err != nil {
		return ""
	}
	// dropped read: words only; unread, the page isn't said to be busy
	if _, err := authorizeWorkspace(app, principalID, page.GetString("workspace"), permissionWorkspaceRead); err != nil {
		return ""
	}
	return busy
}

// pageReadBesideMove is whether someone reads the page, or a database of it
// shared with them alone, in a workspace that takes no changes for its move to
// another server: it is told to its guests too, as a refusal of the workspace
// is (workspaceMoveTold). A guest who edits the page, and their agent, heard
// that it was gone or theirs only to view.
func pageReadBesideMove(app core.App, principalID, pageID string) bool {
	if _, err := authorizePageAccessRole(app, principalID, pageID, pageAccessRoleView); err == nil {
		return true
	}
	// dropped read: words only; unread, the page isn't said to be busy
	_, only, err := authorizePageDatabasesAlone(app, principalID, pageID)
	return err == nil && len(only) > 0
}

// pageSetBusyRefusal is a read of pages refused as busy when an operation
// holds one of them, told only to a member of its workspace, as a page's own
// read is (content_graph.go): its databases being copied into a row page
// fence it off for a while, and a visit to it, or a look at its room's
// storage, would otherwise read as a page not found (2026-11-14). nil when
// none is held, the refusal staying "not found".
func pageSetBusyRefusal(app core.App, principalID string, pageIDs []string) error {
	for _, pageID := range pageIDs {
		if busy := pageBusyForMember(app, principalID, pageID); busy != "" {
			return pageBusyError(busy)
		}
	}
	return nil
}

// pageHeldForMember is the operation holding a page for a while, told only
// to a member of its workspace (pageBusyForMemberOf): one that ends with the
// page back, so a road that says a page is held says to try again. A
// deletion job ends with the page gone, as it is gone already in its 30 days
// (page_deletion_running.go), so such a road tells it as gone; databases
// being copied into a row page refuse no one, so they don't count. "" for
// any other page.
func pageHeldForMember(app core.App, principalID, pageID string) string {
	if busy := pageBusyForMemberOf(app, principalID, pageID, false); busy != pageBusyDeleting {
		return busy
	}
	return ""
}

// pageBusyRefusal is a write refused while an operation holds the page,
// naming the operation (pageBusyReasonOf); it answers as its graph refusal.
type pageBusyRefusal struct {
	*graphRequestError
	reason string
}

func (refusal *pageBusyRefusal) Unwrap() error { return refusal.graphRequestError }

// pageBusyError is a write refused while an operation holds the page.
func pageBusyError(reason string) error {
	return &pageBusyRefusal{
		graphRequestError: &graphRequestError{status: http.StatusLocked, code: errorCodePageBusy, message: pageBusyMessage(reason)},
		reason:            reason,
	}
}

// pageBusyMessage says which operation holds the page and when it takes
// changes again, as every road that tells a held page says it.
func pageBusyMessage(reason string) string {
	switch reason {
	case pageBusyCopying, pageBusyCopyingDatabases:
		return "This page is being copied; it takes edits again once the copy is done."
	case pageBusyMoving:
		return "Blocks of this page are being moved; it takes edits again once that's done."
	case pageBusyWiki:
		return "This page is turning into a wiki or back; it takes edits again once that's done."
	case pageBusyDeleting:
		return "This page is being deleted permanently."
	case pageBusyWorkspaceMoved:
		return "This page's workspace moved to another server; it takes no changes here."
	case pageBusyWorkspaceSending:
		return "This page's workspace is moving to another server; it takes no changes here meanwhile."
	case pageBusyWorkspaceMoving:
		return "This page is being moved to another workspace; it opens again once it's there."
	case pageBusyReplacing:
		return "This page's content is being replaced from Markdown; it takes edits again once that's done."
	case pageBusyAdding:
		return "Markdown is still being added to this page, a part at a time: what takes the page whole, a copy, an export or a template's use, " +
			"waits until all of it is in. Ask again once that's done."
	case pageBusyImporting:
		return "Files are being imported into this page or one under it; it can be moved to another workspace once they're in."
	case pageBusyMovingBack:
		return "This page can be read but not changed for now. Blocks of it, or the database it belongs to, were being moved between two pages; " +
			"that move couldn't be finished, and moving them back is stuck part way. " + pageBusyMovingBackWays
	case pageBusyDatabaseMovingBack:
		return "This waits for a database. One on this page was being moved to another page; " +
			"that move couldn't be finished, and moving it back is stuck part way. In the app, the text and the other databases beside it take changes, " +
			"but not that database, nor what takes the page whole, as moving, copying, sharing, deleting or restoring it; what an agent, " +
			"an integration or an import writes on the page itself waits too. " + pageBusyMovingBackWays
	case pageBusyWorkspaceMovingBack:
		return "This page can be read but not changed for now. It was being moved to another workspace; that move couldn't be finished, " +
			"and moving it back is stuck part way. " + pageBusyMovingBackWays
	}
	return "This page is busy with another change; it takes edits again once that's done."
}

// pageBusyMovingBackWays is what is kept safe while a way back is stuck, and
// what frees its page, as a refusal of a change says it to a person and to an
// agent alike.
const pageBusyMovingBackWays = "Nothing on it is lost, though what was on its way may show on the other side meanwhile: " +
	"changes are refused so that nothing new is left behind when its data goes back together. " +
	"The server tries again every 5 minutes and takes changes by itself once that works, so the change can be made again then. " +
	"Stuck for about a day, it is told to the server's administrators, who can free the page in Server admin → Backups → Moves stuck going back: " +
	"Keep waiting leaves it to the next update to fix, and Let go split makes the page take changes at once, its data left where it stands, after showing what stays where."

// pageHeldRefusal is the operation that err, or the error it carries, says
// holds its page for a while (pageBusyError), which a road that words
// refusals its own way tells as busy rather than as a failure; "" when it
// says none, or says the page is being deleted for good (pageHeldForMember).
func pageHeldRefusal(err error) string {
	var refusal *pageBusyRefusal
	if !errors.As(err, &refusal) || refusal.reason == pageBusyDeleting {
		return ""
	}
	return refusal.reason
}
