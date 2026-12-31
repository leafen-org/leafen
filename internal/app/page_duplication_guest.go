package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every copy carries only what the person making it reads, wherever it goes:
// a member's ⌘D, "복제", "이동"'s copy, a block copy of a sub-page or of a
// database, a database item's duplicate. Below a page they open, a sub-page
// shared only with others — its access cut from the page above — stays
// behind with all under it, its files and rows with it; a database's items
// they may not open stay behind with their files, and their sub-items they
// may open come as items of their own; an item's duplicate leaves its
// sub-items they may not open, and theirs. Before, a copy in the same
// workspace read its pages as their owner and took them all, and the copy,
// open to whoever opens the place it goes, gave them to its maker
// (2026-11-16: a member's copy of a teamspace page held a sub-page only its
// owner opened, and the member opened the copy's).
//
// A guest copies a page shared with them only within its workspace — beside
// it, under a page they may edit — never into another workspace, a workspace
// of their own included: their menus offer no "페이지 복제 ›" (a page's "⋯"
// given edit or full access, and a sidebar row's, the page topping what is
// shared with them and a page under one they edit), and as with copying a page's
// contents and exporting it, the page stays with the workspace that shares
// it. The server refuses such a copy with its reason (guestCopyElsewhereRefusal),
// whoever asks — the screen, the REST route or an agent through it.
// A visitor's copy of a published site keeps to what the site shows, whoever
// makes it (public_page_duplicate.go, page_duplication_site_reader.go).

// A guest who may edit the page above a page shared with them duplicates it
// beside it with "복제" ("〈page〉 (1)" right after it under the same page,
// open as that page is, without its sub-page shared only with others).
// Where they only read the page above, or the page tops what is shared
// with them, the menu has no "복제", and the server refuses such a copy.

// pageDuplicationSourceWorkspace is the workspace a copy reads its page in:
// one the person writes, or, for a guest's copy beside the page under a page
// they may edit, the page's own, which they read by its shares and which
// admitting the copy checks. A guest's copy into another workspace is refused
// with its reason.
func pageDuplicationSourceWorkspace(
	app core.App, actorID string, source pageAuthorization, input pageDuplicationInput,
) (workspaceAuthorization, error) {
	workspace, err := authorizeWorkspace(app, actorID, source.Workspace.WorkspaceID, permissionWorkspaceWrite)
	elsewhere := input.DestinationWorkspaceID != "" && input.DestinationWorkspaceID != source.Workspace.WorkspaceID
	beside := !elsewhere && input.DestinationParentID != "" && input.DestinationTeamspaceID == "" && !input.ToPrivatePages
	if !isPermissionDenied(err) || !elsewhere && !beside {
		return workspace, err
	}
	if elsewhere {
		return workspaceAuthorization{}, guestCopyElsewhereRefused(app, actorID, source.Workspace.WorkspaceID, err)
	}
	return source.Workspace, nil
}

// guestCopyElsewhereRefusal is why a guest's copy of a page into another
// workspace is refused, wherever it is asked.
const guestCopyElsewhereRefusal = "Check destinationWorkspaceId: a guest can't duplicate a page shared with them into another workspace; " +
	"it stays with the workspace that shares it. Duplicate it beside itself under a page you may edit, or ask a member of its workspace."

// guestCopyElsewhereRefused refuses a guest's copy into another workspace with
// its reason; one who is no guest there keeps the refusal they had (denied).
func guestCopyElsewhereRefused(app core.App, actorID, workspaceID string, denied error) error {
	guest, err := workspaceGuest(app, actorID, workspaceID)
	if err != nil {
		return err
	}
	if !guest {
		return denied
	}
	return refusedFor(http.StatusForbidden, errorCodePermissionDenied, guestCopyElsewhereRefusal,
		apiErrorField{Name: "destinationWorkspaceId", Problem: "a guest's copy stays in the page's workspace"})
}

// authorizePageDuplicationTarget says the copy's maker may still write where
// it goes: its workspace, or, for a guest's copy beside its page or of a
// sub-page their block copy carries, the page it goes under, as it stands
// (pagesAsTheyStand): a block copy holds the page its blocks went to until
// the copies of their sub-pages are made, which then failed a guest's every
// one. A copy into a database is asked as the database's. It goes on though
// that page went to the trash (copy_into_trashed_page.go).
func authorizePageDuplicationTarget(app core.App, actorID string, job storedPageDuplicationJob) error {
	_, err := authorizeWorkspace(app, actorID, job.WorkspaceID, permissionWorkspaceWrite)
	if !isPermissionDenied(err) || job.crossWorkspace() || job.DestinationParentID == "" {
		return err
	}
	scope, err := pagesAsTheyStand(app, job.WorkspaceID, actorID, job.DestinationParentID)
	if err != nil {
		return err
	}
	leaveTrashAside(scope)
	if into, err := pageDuplicationIntoDatabase(app, job.ID); err != nil {
		return err
	} else if into.DataSourceID != "" {
		_, err = pageAccessDespiteHold(authorizeCopyIntoDatabase(scope, actorID, job.DestinationParentID, into.DataSourceID))
		return err
	}
	_, err = pageAccessDespiteHold(authorizePageCopyParent(scope, actorID, job.DestinationParentID))
	return err
}

// pageDuplicationReadsAsActor says whether a copy keeps to what its maker
// reads: every copy but a visitor's copy of a published site.
func pageDuplicationReadsAsActor(job storedPageDuplicationJob) bool {
	return job.SourcePublicLinkID == ""
}

// copyUnreadablePages are the pages among pageIDs — sub-pages, or database
// items, whose pages they are — that the copy's maker may not open. They are
// judged as the pages stand (pagesAsTheyStand), without the fence a block
// move or copy puts on its pages while it runs. One copy's window asks its questions — the teamspace's roles, the pages
// above — once.
func copyUnreadablePages(app core.App, actorID, workspaceID string, pageIDs []string) (map[string]struct{}, error) {
	left := map[string]struct{}{}
	if len(pageIDs) == 0 {
		return left, nil
	}
	reading, err := pagesAsTheyStand(app, workspaceID, actorID)
	if err != nil {
		return nil, err
	}
	for _, pageID := range pageIDs {
		if _, err := pageAccessDespiteHold(authorizePage(reading, actorID, pageID, permissionWorkspaceRead)); isPermissionDenied(err) {
			left[pageID] = struct{}{}
		} else if err != nil {
			return nil, err
		}
	}
	return left, nil
}

// pageDuplicationReadableChildren are the sub-pages found under a page that
// the copy takes, with their IDs: those its maker may open.
func pageDuplicationReadableChildren(
	app core.App, job storedPageDuplicationJob, children []pageDuplicationChild,
) ([]pageDuplicationChild, []string, error) {
	left := map[string]struct{}{}
	if pageDuplicationReadsAsActor(job) {
		ids := make([]string, len(children))
		for index, child := range children {
			ids[index] = child.ID
		}
		var err error
		if left, err = copyUnreadablePages(app, job.ActorID, job.sourceWorkspace(), ids); err != nil {
			return nil, nil, err
		}
	}
	kept := make([]pageDuplicationChild, 0, len(children))
	ids := make([]string, 0, len(children))
	for _, child := range children {
		if _, unreadable := left[child.ID]; !unreadable {
			kept = append(kept, child)
			ids = append(ids, child.ID)
		}
	}
	return kept, ids, nil
}

// pageDuplicationUnreadableRows are the rows of a database a copy leaves out:
// those whose pages its maker may not open, or, for a visitor's copy, those a
// site's views don't list.
func pageDuplicationUnreadableRows(
	app core.App, job storedPageDuplicationJob, rows []pageDuplicationDatabaseSourceID,
) (map[string]struct{}, error) {
	ids := make([]string, len(rows))
	for index, row := range rows {
		ids[index] = row.ID
	}
	if !pageDuplicationReadsAsActor(job) {
		return siteCopyRowsApart(app, ids)
	}
	return copyUnreadablePages(app, job.ActorID, job.sourceWorkspace(), ids)
}

// pageDuplicationParentLeftOut says whether a sub-item's item stayed behind,
// its copy's maker unable to open it: the sub-item then comes as an item of
// its own, as one whose item is in the trash does.
func pageDuplicationParentLeftOut(app core.App, job storedPageDuplicationJob, parentID string) (bool, error) {
	left, err := pageDuplicationUnreadableRows(app, job, []pageDuplicationDatabaseSourceID{{ID: parentID}})
	_, unreadable := left[parentID]
	return unreadable, err
}

// storePageDuplicationReadableFiles takes in the files among references a
// copy brings (pageDuplicationBroughtFiles).
func storePageDuplicationReadableFiles(
	app core.App, job storedPageDuplicationJob, references []pageDuplicationFileReference,
) error {
	brought, err := pageDuplicationBroughtFiles(app, job, references)
	if err != nil {
		return err
	}
	return storePageDuplicationFileMappings(app, job.ID, brought)
}

// pageDuplicationBroughtFiles are the references among references whose files
// a copy brings: those of what it carries
// (pageDuplicationCarriedFileReferences) that its maker may read, so those of
// a database item they may not open (its file cells', its page icon's) stay
// behind with the item, and those of a value they don't see with the value. A visitor's copy takes those its site shows alone
// (siteCopyFileReferences), of a database copied alone its own
// (databaseAloneCopyFiles).
func pageDuplicationBroughtFiles(
	app core.App, job storedPageDuplicationJob, references []pageDuplicationFileReference,
) ([]pageDuplicationFileReference, error) {
	references, err := pageDuplicationCarriedFileReferences(app, job, references)
	if err != nil {
		return nil, err
	}
	if !pageDuplicationReadsAsActor(job) {
		if references, err = siteCopyFileReferences(app, references); err != nil {
			return nil, err
		}
		return databaseAloneCopyFiles(app, job, references)
	}
	rowIDs := []string{}
	for _, reference := range references {
		if reference.OwnerKind == productFileReferenceOwnerRow ||
			reference.OwnerKind == productFileReferenceOwnerDatabaseRowPageIcon {
			rowIDs = append(rowIDs, reference.OwnerID)
		}
	}
	left, err := copyUnreadablePages(app, job.ActorID, job.sourceWorkspace(), rowIDs)
	if err != nil {
		return nil, err
	}
	kept := make([]pageDuplicationFileReference, 0, len(references))
	for _, reference := range references {
		if _, unreadable := left[reference.OwnerID]; !unreadable || reference.OwnerKind != productFileReferenceOwnerRow &&
			reference.OwnerKind != productFileReferenceOwnerDatabaseRowPageIcon {
			kept = append(kept, reference)
		}
	}
	return withoutClosedValueFiles(app, job.ActorID, kept)
}

// readableRowDuplicateTree is an item's tree its duplicate takes: without
// the sub-items its maker may not open and those under them. The item
// itself, at depth 0, they write.
func readableRowDuplicateTree(
	app core.App, actorID, workspaceID string, rows []databaseRowTreeRow,
) ([]databaseRowTreeRow, error) {
	ids := make([]string, 0, len(rows))
	parents := make(map[string]string, len(rows))
	for _, row := range rows {
		parents[row.ID] = row.ParentID
		if row.Depth > 0 {
			ids = append(ids, row.ID)
		}
	}
	left, err := copyUnreadablePages(app, actorID, workspaceID, ids)
	if err != nil || len(left) == 0 {
		return rows, err
	}
	kept := make([]databaseRowTreeRow, 0, len(rows))
	for _, row := range rows {
		readable := true
		for id, depth := row.ID, row.Depth; depth > 0 && readable; depth-- {
			_, unreadable := left[id]
			readable, id = !unreadable, parents[id]
		}
		if readable {
			kept = append(kept, row)
		}
	}
	return kept, nil
}
