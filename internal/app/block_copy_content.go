package app

import (
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// remapBlockCopyContent names a linked view copied by itself as a copy
// (nameBlockCopyLinkedView) and points a copied block's references to other copied
// blocks, to the copied databases' sources and views and, with pages, to the
// copied pages and rows (block_copy_page_links.go), a button's steps' among
// them (page_duplication_button_steps.go); a database block's
// uploaded icons at the copies of their files (block_kept_file.go). A
// database block, sourceBlockID, goes without its sources in the trash
// (database_copy_trash.go) and, into another workspace, keeps its linked
// databases of what the copy leaves behind waiting for a source.
func remapBlockCopyContent(
	app core.App,
	job storedBlockMoveJob,
	sourceBlockID, blockType string,
	content map[string]any,
	pages bool,
) (map[string]any, error) {
	jobID := job.ID
	if _, err := databaseCopyWithoutTrashedSources(sourceBlockID, blockType, content); err != nil {
		return nil, err
	}
	if err := nameBlockCopyLinkedView(app, job, sourceBlockID, blockType, content); err != nil {
		return nil, err
	}
	if blockType == graphBlockTypeInlineDatabase {
		changed, err := newPageDuplicationUnlinks(app, blockCopyDuplicationJob(job)).content(content)
		if err == nil && changed {
			err = plainDatabaseMembers(content)
		}
		if err != nil {
			return nil, err
		}
	}
	references := pageDuplicationReferenceSet{
		pageIDs: map[string]struct{}{}, blockIDs: map[string]struct{}{},
		dataSourceIDs: map[string]struct{}{}, viewIDs: map[string]struct{}{},
	}
	collectPageDuplicationReferences(content, false, &references)
	blocks, err := pageDuplicationReferenceMappings(app, jobID, "block", referenceIDs(references.blockIDs))
	if err != nil {
		return nil, err
	}
	dataSources, err := pageDuplicationReferenceMappings(app, jobID, "data_source", referenceIDs(references.dataSourceIDs))
	if err != nil {
		return nil, err
	}
	views, err := pageDuplicationReferenceMappings(app, jobID, "view", referenceIDs(references.viewIDs))
	if err != nil {
		return nil, err
	}
	pageMappings := map[string]string{}
	if pages {
		if pageMappings, err = pageDuplicationMentionTargetMappings(app, jobID, referenceIDs(references.pageIDs)); err != nil {
			return nil, err
		}
	}
	if blockType != graphBlockTypeInlineDatabase {
		if err := blockCopyNamesWithinRoot(app, jobID, sourceBlockID, pageMappings, blocks); err != nil {
			return nil, err
		}
	}
	rewritePageDuplicationReferences(content, false, pageMappings, blocks, dataSources, views)
	if err := nameCopiedButtonSteps(app, jobID, job.SourcePageID, []map[string]any{content}); err != nil {
		return nil, err
	}
	// A synced copy of an original copied with it shows the original's copy
	// (synced_block_duplication.go).
	originals, err := copiedSyncedOriginals(app, jobID, []map[string]any{content})
	if err != nil {
		return nil, err
	}
	pointSyncedCopyAtCopiedOriginal(content, originals)
	icons := graphDatabaseBlockIconFiles(blockType, content)
	if len(icons) == 0 {
		return content, nil
	}
	files, err := pageDuplicationReferenceMappings(app, jobID, "file", slices.Collect(maps.Values(icons)))
	if err != nil {
		return nil, err
	}
	renameDatabaseBlockIconFiles(blockType, content, files)
	return content, nil
}
