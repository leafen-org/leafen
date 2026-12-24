package app

import (
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a person sends to a page they may view, or comment on, but not edit
// is refused for that, in the same words on every way in and under one code
// of the block move contract (LEAFEN_DESTINATION_READ_ONLY, 403, on
// Leafen's routes): blocks moved or copied there — the editor's "옮기기",
// its move dialog, the selection toolbar, "/페이지 위치", "전환 › 페이지
// 위치:", blocks dropped on the page in the sidebar —, blocks and pages
// moved into a database there, a database's item moved into it or under the
// page, and a page moved or copied under it, in its workspace or from
// another, by the screen, Leafen's API and notion-move-pages alike (its
// words after "the new parent can't take it").
// Before, these said only that the move failed, the general "no permission
// … ask an administrator", or an access reason naming the page that leaves.
// The pickers dim such pages, so a person meets
// the refusal only when their access changed after the picker read it; an
// agent naming the page meets it at once. A page they can't read stays one
// not found, and one they may edit but that refuses for another reason (a
// lock, an operation under way) says that reason, as before.

// destinationReadOnlyWords says why, of the page as named: what can't be
// done there and what to do instead.
func destinationReadOnlyWords(page string) string {
	return fmt.Sprintf("you can view or comment on %s but not edit it, so nothing can be moved, copied or added into it; "+
		"name one you can edit, or ask someone who edits it for edit access", page)
}

// destinationReadOnlyRefused is the refusal on Leafen's routes, field naming
// the page, or the database, in the request.
func destinationReadOnlyRefused(field, page string) error {
	return refusedFor(http.StatusForbidden, errorCodeDestinationReadOnly, "Check "+field+": "+destinationReadOnlyWords(page)+".",
		apiErrorField{Name: field, Problem: "view or comment only"})
}

// pageViewOnlyFor reports whether the actor may read the page but not edit
// it: view or comment access.
func pageViewOnlyFor(app core.App, actorID, pageID string) (bool, error) {
	authorization, err := authorizePage(app, actorID, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Held to read alone, it isn't so for their role: its hold is said instead (undo_hold_reading.go).
	return authorization.apartFromHold().AccessRole < pageAccessRoleEdit, nil
}

// destinationViewOnlyOr is the refusal of a page the actor sends to and
// reads without edit access (field and page name it as the request did);
// otherwise refused, the way's own answer.
func destinationViewOnlyOr(app core.App, actorID, pageID, field, page string, refused error) error {
	// dropped read: chooses the refusal's words only; unread, the way's own refusal is told
	if viewOnly, err := pageViewOnlyFor(app, actorID, pageID); err != nil || !viewOnly {
		return refused
	}
	return destinationReadOnlyRefused(field, page)
}

// destinationViewOnlyIfDenied is destinationViewOnlyOr for a permission
// denial; any other err, or none, as it is.
func destinationViewOnlyIfDenied(app core.App, actorID, pageID, field, page string, err error) error {
	if !isPermissionDenied(err) {
		return err
	}
	return destinationViewOnlyOr(app, actorID, pageID, field, page, err)
}

// destinationPageUnseen is the refusal of a page named where something goes
// (field) that the person can't open at all — none has that ID, or none of
// theirs — as not found, naming it, as an import's or an export's place is
// answered (workspace_import_target_missing.go); nil for one they can open,
// or one an operation holds for a while, which the way's own refusal says
// (2026-12-09: a copy given a page that wasn't there was told it couldn't
// add pages under it, and its agent asked the person for access).
func destinationPageUnseen(app core.App, actorID, pageID, field string) error {
	_, err := authorizePage(app, actorID, pageID, permissionWorkspaceRead)
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" {
		return nil
	}
	return refusedForMissing(http.StatusNotFound, errorCodePageNotFound, fmt.Sprintf("Check %s: no page you can open has the ID %s.", field, pageID),
		apiErrorTarget{Kind: "page", ID: pageID}, apiErrorField{Name: field, Problem: "not found"})
}
