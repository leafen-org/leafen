package app

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page duplication refused says why, every field at fault at once, as an
// agent's request is answered (api_error_refused_not_changed.go): a copy
// into another workspace was refused "Check the page duplication request."
// and "The page can't be duplicated at the current location." with nothing
// named, while an earlier copy of the page was still being made
// (2026-12-09). Each refusal stays the failure it was to the checks that
// read it — a sub-page's link kept when its page can't be copied now
// (admitChildPageBlockCopy) — with the reason its caller reads.

var (
	// errPageDuplicationSourceBusy refuses a copy of a page another copy
	// reads or makes now (pageDuplicationSourceBusy).
	errPageDuplicationSourceBusy = errors.Join(errPageDuplicationConflict, refusedFor(http.StatusConflict,
		errorCodePageDuplicationConflict, "This page is being copied now, by an earlier duplicate of it, or is itself a copy "+
			"still being made: ask again once that copy is done."))
	// errPageDuplicationWikiChanging refuses a copy while a wiki change is
	// under way on the page or above it (wikiMutationFenceActive).
	errPageDuplicationWikiChanging = errors.Join(errPageDuplicationConflict, refusedFor(http.StatusConflict,
		errorCodePageDuplicationConflict, "A wiki change is under way on this page or a page above it: ask again once it is done."))
	// errPageDuplicationIntoItself refuses a copy under a page inside the one copied.
	errPageDuplicationIntoItself = errors.Join(errPageDuplicationConflict, refusedFor(http.StatusConflict,
		errorCodePageDuplicationConflict, "Check destinationParentId: that page is inside the page copied, and a copy can't go "+
			"inside what it copies; name a page outside it.",
		apiErrorField{Name: "destinationParentId", Problem: "inside the page copied"}))
)

// pageDuplicationPrivateIn reads a copy to private pages given a workspace:
// the person's private pages there. Into another workspace, a copy with no
// place goes there already (pageDuplicationTargetTeamspaceFailure); into its
// own, it is the copy to private pages (2026-12-09: refused as a request
// that doesn't read, though it says what a person's move to another
// workspace's private pages does).
func pageDuplicationPrivateIn(app core.App, sourcePageID string, input *pageDuplicationInput) error {
	if !input.ToPrivatePages || input.DestinationWorkspaceID == "" {
		return nil
	}
	source, err := app.FindRecordById(pagesCollection, sourcePageID)
	if err != nil {
		// A page not found is said so where it is read (admitPageDuplication).
		if storageFailure(err) {
			return err
		}
		return nil
	}
	if source.GetString("workspace") != input.DestinationWorkspaceID {
		input.ToPrivatePages = false
	} else {
		input.DestinationWorkspaceID = ""
	}
	return nil
}

// pageDuplicationInputRefusal names what a page duplication request gets
// wrong, every field at once, or is nil.
func pageDuplicationInputRefusal(input pageDuplicationInput) error {
	fields := []apiErrorField{}
	add := func(name, problem string) { fields = append(fields, apiErrorField{Name: name, Problem: problem}) }
	if input.RequestID == "" {
		add("requestId", "a new ID of yours for this copy, the same one to ask about it again")
	} else if len([]rune(input.RequestID)) > maxPageDuplicationRequestIDRunes {
		add("requestId", fmt.Sprintf("at most %d characters", maxPageDuplicationRequestIDRunes))
	}
	if len(input.DestinationParentID) > maxWorkspacePermissionIdentifierLength {
		add("destinationParentId", "longer than any ID")
	}
	if len(input.DestinationTeamspaceID) > maxWorkspacePermissionIdentifierLength {
		add("destinationTeamspaceId", "longer than any ID")
	}
	if len([]rune(input.Title)) > maxGraphTitleRunes {
		add("title", fmt.Sprintf("at most %d characters", maxGraphTitleRunes))
	}
	// A copy to private pages goes to their top.
	if input.ToPrivatePages && input.DestinationParentID != "" {
		add("destinationParentId", "not with toPrivatePages, which puts the copy at the top of your private pages; leave out one of them")
	}
	if input.ToPrivatePages && input.DestinationTeamspaceID != "" {
		add("destinationTeamspaceId", "not with toPrivatePages, which puts the copy at the top of your private pages; leave out one of them")
	}
	fields = append(fields, pageDuplicationDatabaseInputProblems(input)...)
	// A page's copy checks no revision: a database row's page copied beside
	// it, in its database, is its row's copy (itemCopiedBeside).
	fields = append(fields, rowPageOnlyFields("a database row's page copied beside it, in its own database",
		rowPageOnlyField{"expectedAuthorityRevision", input.ExpectedAuthorityRevision != 0})...)
	if len(fields) == 0 {
		return nil
	}
	reasons := make([]string, 0, len(fields))
	for _, field := range fields {
		reasons = append(reasons, field.Name+": "+field.Problem)
	}
	return errors.Join(errPageDuplicationInvalid, refusedFor(http.StatusBadRequest, errorCodePageDuplicationInvalid,
		"Check "+strings.Join(reasons, "; ")+".", fields...))
}

// publicSiteDuplicateMissing refuses a visitor's copy at an address that
// publishes nothing they may copy: no site is published there, it doesn't
// show the page, or it doesn't let its visitors duplicate it (2026-12-09:
// "Page duplication job not found.", of a job never asked for).
func publicSiteDuplicateMissing(slug string) error {
	return errors.Join(errPageDuplicationNotFound, refusedForMissing(http.StatusNotFound, errorCodePageDuplicationNotFound,
		"No page to duplicate here: no site published at "+slug+" lets its visitors duplicate that page; it isn't published, "+
			"doesn't show the page (pageId), "+
			"or its \"Duplicate as template\" (allowDuplicate) is off.",
		apiErrorTarget{Kind: "site", ID: slug}, apiErrorField{Name: "pageId", Problem: "not a page this site lets its visitors duplicate"}))
}
