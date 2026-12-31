package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
	"slices"
	"strconv"
)

// Turning a sub-page back into a block is asked for explicitly: a native
// history restore, or "전환" on the page's block. A change that only
// retypes a page's block is refused. The
// person must be able to write both bodies; the page and its body stay
// recoverable.
func prepareChildPageConversionRestore(
	app core.App, actorID string, parent pageAuthorization, doc *crdt.Doc, pageID string,
) error {
	page, err := authorizePageBody(app, actorID, pageID, permissionWorkspaceWrite)
	if isPermissionDenied(err) {
		return childPageChangeRefusal(app, actorID, pageID, pageMetadataPageMissing)
	}
	if err != nil {
		return err
	}
	if page.Page.GetString("parent_id") != parent.Page.Id ||
		page.Workspace.WorkspaceID != parent.Workspace.WorkspaceID {
		return errChildPageBlockInvalid
	}
	if locked, err := pageLockedFor(app, page.Page, actorID); err != nil {
		return err
	} else if locked {
		return pageLockedError()
	}
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return err
	}
	entry := metadata[pageID]
	order, err := structuralOrder(doc, entry.ParentID)
	if err != nil {
		return err
	}
	after := ""
	if index := structuralIndex(order, pageID); index > 0 {
		after = order[index-1]
	}
	return rememberChildPageBlockPlace(app, pageID, parent.Workspace.WorkspaceID, parent.Page.Id, entry.ParentID, after)
}

// restoreChildPageConversions turns pages a change takes back into the lines
// they were made from: each to the trash, and the body of each that has one
// back inside its line by a move; it answers those moves.
func restoreChildPageConversions(
	app core.App, actorID, parentID string, pageIDs []string, mutationID string, beforeBodies func() error,
) ([]string, error) {
	// Apply the metadata lifecycle of every page — these, and the change's
	// other pages' (`beforeBodies`) — before any move's fence denies ordinary
	// page writes: a page with a body holds the page it goes back to from its
	// return on, and the next page's trash there was refused (2026-11-30:
	// blocks taken back out of a database at once, a line after one holding a
	// line stayed a page, and a page made around a block stayed, with "The
	// page couldn't be changed."). All of it is still inside the graph
	// transaction.
	for _, pageID := range pageIDs {
		if err := setChildPageTrash(app, actorID, pageID, true, mutationID); err != nil {
			return nil, err
		}
	}
	if err := beforeBodies(); err != nil {
		return nil, err
	}
	jobIDs := []string{}
	for _, pageID := range pageIDs {
		var count int
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[page_id]]={:pageId} LIMIT 1)`).
			Bind(dbx.Params{"pageId": pageID}).Row(&count); err != nil {
			return nil, err
		}
		if count == 0 {
			// No body to move: its discussions go to the block at once.
			if err := moveConvertedPageComments(app, pageID, parentID, true); err != nil {
				return nil, err
			}
			continue
		}
		admission, err := admitPageBodyConversionReturn(app, actorID, pageID, blockMoveInput{
			RequestID: "page-block-return:" + childPageBlockDigest(mutationID, pageID), DestinationPageID: parentID,
		})
		if err != nil {
			return nil, err
		}
		jobIDs = append(jobIDs, admission.Job.ID)
	}
	// The restored block is already in the parent projection, so the page's
	// usual trash lifecycle leaves it alone. A durable move holds both bodies
	// and brings every current child back without a second text snapshot.
	return jobIDs, nil
}

// trashPages brings back the pages whose blocks a change put back and sends
// those whose blocks it deleted to the trash, each remembering its place.
func (plan childPageBlockPlan) trashPages(app core.App, actorID string, authorization pageAuthorization, mutationID string) error {
	for _, id := range plan.restore {
		if err := setChildPageTrash(app, actorID, id, false, mutationID); err != nil {
			return err
		}
		// A line made the page again, the change writes its page block itself.
		if slices.Contains(plan.made, id) {
			if err := moveConvertedPageComments(app, id, authorization.Page.Id, false); err != nil {
				return err
			}
		}
	}
	for _, trashed := range plan.trash {
		if err := setChildPageTrash(app, actorID, trashed.pageID, true, mutationID); err != nil {
			return err
		}
		if err := rememberChildPageBlockPlace(
			app, trashed.pageID, authorization.Workspace.WorkspaceID, authorization.Page.Id, trashed.containerID, trashed.afterID,
		); err != nil {
			return err
		}
	}
	return nil
}

// A failed return keeps the current body on its original page. If the
// writer lost permission, keep it recoverable in the trash instead of
// bypassing the new authority or holding both pages' fences indefinitely.
func recoverChildPageConversion(app core.App, job storedBlockMoveJob) error {
	if err := setChildPageTrash(app, job.ActorID, job.SourcePageID, false, "page-block-return-failed:"+job.ID); err != nil {
		if refused, _ := childPageRefusalOf(err); refused != nil || isPermissionDenied(err) {
			return nil
		}
		return err
	}
	return nil
}

// Restoring the page from the trash also reverses its conversion Undo.
// Native Redo has already restored the page block and admits its own move;
// an ordinary trash restore finds the original block here instead. Redo
// brings the page back inside its change, before its parent's stored body
// shows the page block, which the parent's blocks already name a page block
// (2026-11-16: read from the stored body, a redo moved the block's body
// twice and was refused with a 500).
func restoreConvertedChildPageBlock(app core.App, ownerID, workspaceID, parentID, pageID, actorID string) error {
	if parentID == "" {
		return nil
	}
	batch, err := loadStructuralMutationBatch(app, parentID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	metadata, err := structuralMetadata(batch.doc)
	if err != nil {
		return err
	}
	holder, held, err := childPageBlockHolder(app, ownerID, pageID)
	if err != nil {
		return err
	}
	current, exists := metadata[pageID]
	converted := exists && !isChildPageBlock(pageID, current) && !(held && holder == parentID)
	if err := restoreChildPageBlock(app, ownerID, workspaceID, parentID, pageID, actorID, converted); err != nil || !converted {
		return err
	}
	if err := moveConvertedPageComments(app, pageID, parentID, false); err != nil {
		return err
	}
	batch, err = loadStructuralMutationBatch(app, parentID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return err
	}
	_, err = moveChildPageBlockChildren(app, actorID, parentID, batch.doc,
		"page-trash-restore:"+strconv.Itoa(page.GetInt("cursor")), []string{pageID})
	return err
}
