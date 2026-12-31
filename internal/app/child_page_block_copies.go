package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copied block that holds a sub-page's block copies the sub-page too:
// the copied block first links to the page it copies, and the
// page's own copy, made by a page duplication, takes the link's place once
// it is ready. A page that can't be copied keeps the link.

type childPageBlockCopy struct {
	placeholderID, pageID string
}

// admitChildPageBlockCopy starts copying a sub-page into the page holding a
// placeholder link to it, and reports whether the copy started. A page the
// person can't copy now keeps the link. A planned ID is the copy's ID the
// copied blocks already name (planBlockCopyPages). withoutContent is the
// block copy's: a full-page database's line copied without content comes
// as its database without its pages, as its menu's "콘텐츠 제외 복제" makes
// it, and a sub-page's databases come without theirs, as the copy's inline
// ones do (block_copy_database.go). numbered names the copy as a duplicate
// of its page (pageDuplicationCopyTitle), and askedAt says when a
// block copy under way was asked for, 0 for a person asking now
// (admitPageDuplicationInPlace).
func admitChildPageBlockCopy(
	app core.App, actorID, parentPageID, placeholderID, sourcePageID, requestID, plannedID string, withoutContent, numbered bool, askedAt int64,
) (bool, error) {
	if copies, err := blockCopyCopiesSubPages(app, parentPageID); err != nil || !copies {
		return false, err
	}
	_, err := admitPageDuplicationInPlace(app, actorID, sourcePageID, pageDuplicationInput{
		RequestID: requestID, DestinationParentID: parentPageID, WithoutContent: withoutContent,
	}, placeholderID, plannedID, numbered, askedAt)
	// Refused its place by name (destinationParentRefused: a page the person
	// can't add pages under, one in another workspace), it is one that can't
	// be copied there now too, and keeps the link rather than failing the copy.
	var failure *pageDuplicationFailure
	if isPermissionDenied(err) || destinationRefused(err) || errors.As(err, &failure) {
		return false, nil
	}
	return err == nil, err
}

// pageCopyNumbered says, for a page's copy a block copy started before it
// said so with the copy (copyBlockCopySubPages), whether it is named as a
// duplicate: the one line that copy was sent for, copied onto its own page.
// The block copy is found by the block it made, along the index of copies by
// it (block_move_copy_target_root_schema.go).
func pageCopyNumbered(app core.App, placeholderID string) (bool, error) {
	if placeholderID == "" {
		return true, nil
	}
	duplicates := 0
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_block_move_jobs}} INDEXED BY [[` + blockCopyTargetRootIndex + `]]
		WHERE [[target_root_block_id]] = {:placeholder} AND [[operation]] = '` + blockMoveOperationCopy + `'
			AND [[source_page_id]] = [[destination_page_id]] AND [[source_workspace_id]] = ''
	`).Bind(dbx.Params{"placeholder": placeholderID}).Row(&duplicates)
	return duplicates > 0, err
}

// copyBlockCopySubPages starts copying the sub-pages whose blocks a block
// copy copied, into the page the blocks went to; their copied blocks are
// the links the copy made of them.
func copyBlockCopySubPages(app core.App, job storedBlockMoveJob) error {
	placeholders := []struct {
		Source string `db:"block_id"`
		Target string `db:"target_block_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[item]].[[block_id]], [[item]].[[target_block_id]]
		FROM {{leafen_block_move_items}} AS [[item]]
		JOIN {{leafen_blocks}} AS [[copy]] ON [[copy]].[[id]] = [[item]].[[target_block_id]]
			AND [[copy]].[[page_id]] = {:destinationPageId}
		WHERE [[item]].[[job_id]] = {:jobId} AND [[copy]].[[type]] = 'link_to_page'
			AND json_valid([[copy]].[[content]])
			AND json_extract([[copy]].[[content]], '$.childPageId') = [[item]].[[block_id]]
		ORDER BY [[item]].[[depth]], [[item]].[[position]], [[item]].[[block_id]]
	`).Bind(dbx.Params{"jobId": job.ID, "destinationPageId": job.DestinationPageID}).All(&placeholders); err != nil {
		return err
	}
	withoutContent, err := durableJobWithoutContent(app, job.ID)
	if err != nil {
		return err
	}
	// A sub-page's line the copy was sent for, one of its lines, copied onto
	// its own page, is a duplicate of that page, named as its block menu's
	// duplicate names it, each of several as the editor's duplicate of them
	// does; a sub-page those lines carry, or one copied onto another page,
	// keeps its name.
	placement, err := loadBlockMovePlacement(app, job.ID)
	if err != nil {
		return err
	}
	sent := blockCopyRootRanks(placement.rootsOf(job))
	duplicates := job.SourcePageID == job.DestinationPageID && job.SourceWorkspaceID == ""
	// Every sub-page's copy starts before any is tied to the block copy, as
	// the copy's own writes, which its hold lets through (holdBlockMoveLanding):
	// one tied keeps the copy's page closed to others' writes until it is done
	// (blockMoveActiveFenceSQL), and a sub-page's copy refused its place there
	// stayed a link (2026-11-13: of a button's eight sub-pages, only the first
	// came as a page each press).
	admitted := make([]string, 0, len(placeholders))
	for _, placeholder := range placeholders {
		planned, err := pageDuplicationReferenceMappings(app, job.ID, "page", []string{placeholder.Source})
		if err != nil {
			return err
		}
		_, line := sent[placeholder.Source]
		started, err := admitChildPageBlockCopy(
			app, job.ActorID, job.DestinationPageID, placeholder.Target, placeholder.Source,
			"block-copy-page:"+childPageBlockDigest(job.ID, placeholder.Source), planned[placeholder.Source], withoutContent,
			duplicates && line, job.CreatedAt,
		)
		if err != nil {
			return err
		}
		if started {
			admitted = append(admitted, placeholder.Source)
		}
	}
	for _, source := range admitted {
		if err := linkNativePageCopyUndo(app, job, source); err != nil {
			return err
		}
	}
	return nil
}

// replaceChildPageCopyPlaceholder puts a copied page's block where the
// placeholder link to the page it copies stands, and takes the link away.
// It reports false when the link is gone, and the copy goes where copies go.
// activity is the copy's own where its placing is no line
// (pageDuplicationQuietActivity).
func replaceChildPageCopyPlaceholder(
	app core.App, ownerID, workspaceID, parentPageID, placeholderID, sourcePageID, copyPageID, actorID string,
	activity ...workspaceActivityGraphContext,
) (bool, error) {
	if _, inWiki, err := loadWikiPlace(app, parentPageID); err != nil || inWiki {
		return false, err
	}
	batches := map[string]*structuralMutationBatch{}
	batch, err := loadStructuralMutationBatch(app, parentPageID, batches)
	if err != nil {
		return false, err
	}
	metadata, err := structuralMetadata(batch.doc)
	if err != nil {
		return false, err
	}
	placeholder, found := metadata[placeholderID]
	linked, _ := placeholder.Content["childPageId"].(string)
	if _, copied := metadata[copyPageID]; !found || copied ||
		placeholder.Type != graphBlockTypeLinkToPage || linked != sourcePageID {
		return false, nil
	}
	var parentID *string
	if placeholder.ParentID != "" {
		container := placeholder.ParentID
		parentID = &container
	}
	after := placeholderID
	placement := []graphOperation{
		{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
			ID: copyPageID, ParentID: parentID, AfterID: &after,
			Type: graphBlockTypeChildPage, Content: childPageBlockContent(copyPageID),
		}},
		{Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: placeholderID}},
	}
	history, err := changeServerBlocks(app, batch, ownerID, workspaceID, parentPageID, actorID, placement, nil)
	if err != nil {
		return false, err
	}
	if err := saveServerStructuralBatch(
		app, ownerID, parentPageID, actorID, "child-page-block:"+copyPageID, batch, history, activity...,
	); err != nil {
		return false, err
	}
	metadata, err = structuralMetadata(batch.doc)
	if err != nil {
		return false, err
	}
	return true, alignChildPageSidebar(app, batch.doc, metadata, ownerID, workspaceID, parentPageID, []string{copyPageID})
}
