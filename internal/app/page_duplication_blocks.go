package app

import (
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's blocks are mapped to their copies and then copied, a window of
// them at a time in the order of their IDs.

// maxPageDuplicationBlocksPerWindow is how many blocks a window takes: enough
// that what a window costs whatever it copies stays small beside them.
const maxPageDuplicationBlocksPerWindow = 256

// pageDuplicationBlocksPlacedLast marks the cursor of a page whose blocks
// take their order in the copy's structure once all are copied
// (placePageDuplicationBlocks). One without the mark was begun by an earlier
// version, which placed each block as it copied it.
const pageDuplicationBlocksPlacedLast = "placed-last:"

// pageDuplicationBlockCursor is the ID a page's block copy has come to, and
// whether its blocks are placed last.
func pageDuplicationBlockCursor(item storedPageDuplicationItem) (string, bool) {
	id, marked := strings.CutPrefix(item.BlockCopyCursor, pageDuplicationBlocksPlacedLast)
	return id, marked || item.BlockCopyCursor == ""
}

func mapPageDuplicationBlockWindow(
	app core.App,
	job storedPageDuplicationJob,
	item storedPageDuplicationItem,
) error {
	blocks := []pageDuplicationSourceBlock{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[type]],[[content]] FROM {{leafen_blocks}}
		WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[id]]>{:cursor}
		ORDER BY [[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"owner": job.sourceOwner(), "pageId": item.SourcePageID,
		"cursor": item.BlockMapCursor, "limit": maxPageDuplicationBlocksPerWindow + 1,
	}).All(&blocks)
	if err != nil {
		return err
	}
	hasMore := len(blocks) > maxPageDuplicationBlocksPerWindow
	if hasMore {
		blocks = blocks[:maxPageDuplicationBlocksPerWindow]
	}
	now := time.Now().UTC().UnixMilli()
	if err := mapPageDuplicationBlocks(app, job, item, blocks, now); err != nil {
		return err
	}
	nextCursor := item.BlockMapCursor
	if len(blocks) > 0 {
		nextCursor = blocks[len(blocks)-1].ID
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_page_duplication_items}}
		SET [[block_map_cursor]]={:cursor}, [[blocks_mapped]]={:done}, [[updated_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[source_page_id]]={:sourcePageId}
	`).Bind(dbx.Params{
		"jobId": job.ID, "sourcePageId": item.SourcePageID,
		"cursor": nextCursor, "done": !hasMore, "updatedAt": now,
	}).Execute()
	return err
}

func copyPageDuplicationBlockWindow(
	app core.App,
	job storedPageDuplicationJob,
	item storedPageDuplicationItem,
) error {
	blocks := []pageDuplicationSourceBlock{}
	cursor, placedLast := pageDuplicationBlockCursor(item)
	err := app.DB().NewQuery(`
		SELECT [[block]].[[id]],[[block]].[[parent_id]],
			[[self]].[[target_id]],COALESCE([[parent]].[[target_id]],'') AS [[target_parent_id]],
			[[block]].[[position]],[[block]].[[type]],[[block]].[[content]],
			[[block]].[[created]],[[block]].[[updated]]
		FROM {{leafen_blocks}} [[block]]
		JOIN {{leafen_page_duplication_identity_map}} [[self]]
			ON [[self]].[[job_id]]={:jobId} AND [[self]].[[kind]]='block'
			AND [[self]].[[source_id]]=[[block]].[[id]]
		LEFT JOIN {{leafen_page_duplication_identity_map}} [[parent]]
			ON [[parent]].[[job_id]]={:jobId} AND [[parent]].[[kind]]='block'
			AND [[parent]].[[source_id]]=[[block]].[[parent_id]]
		WHERE [[block]].[[owner]]={:owner} AND [[block]].[[page_id]]={:pageId}
			AND [[block]].[[id]]>{:cursor}
		ORDER BY [[block]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"jobId": job.ID, "owner": job.sourceOwner(), "pageId": item.SourcePageID,
		"cursor": cursor, "limit": maxPageDuplicationBlocksPerWindow + 1,
	}).All(&blocks)
	if err != nil {
		return err
	}
	hasMore := len(blocks) > maxPageDuplicationBlocksPerWindow
	if hasMore {
		blocks = blocks[:maxPageDuplicationBlocksPerWindow]
	}
	nextCursor := item.BlockCopyCursor
	if len(blocks) > 0 {
		nextCursor = blocks[len(blocks)-1].ID
		if placedLast {
			nextCursor = pageDuplicationBlocksPlacedLast + nextCursor
		}
	}
	// A write that was on its way as the page was taken can leave a block under
	// one with no copy: the copy goes without it rather than stopping. A
	// database copied alone stands at the copy's top (liftDatabaseAloneBlock).
	if err := liftDatabaseAloneBlock(app, job, item, blocks); err != nil {
		return err
	}
	blocks = slices.DeleteFunc(blocks, func(block pageDuplicationSourceBlock) bool {
		return block.TargetID == "" || (block.ParentID != "" && block.TargetParentID == "")
	})
	if err := standingPageDuplicationBlocks(app, job, item, blocks); err != nil {
		return err
	}
	// Without sources in the trash; one left in another workspace waits.
	if err := pageDuplicationDatabaseBlocks(app, job, blocks); err != nil {
		return err
	}
	if err := remapPageDuplicationBlockContents(app, job.ID, item.SourcePageID, blocks); err != nil {
		return err
	}
	if err := nameDuplicatedDatabaseBlock(app, job, item.SourcePageID, blocks); err != nil {
		return err
	}
	for index := range blocks {
		block := &blocks[index]
		block.Content = pageDuplicationClosedToggle(block.Type, block.Content)
		_, err = app.DB().NewQuery(`
			INSERT INTO {{leafen_blocks}}
				([[id]],[[owner]],[[workspace_id]],[[page_id]],[[parent_id]],[[position]],
				 [[type]],[[content]],[[created_by]],[[last_edited_by]],[[created]],[[updated]])
			VALUES ({:id},{:owner},{:workspaceId},{:pageId},{:parentId},{:position},
				{:type},{:content},{:actorId},{:actorId},{:created},{:updated})
			ON CONFLICT ([[id]]) DO NOTHING
		`).Bind(dbx.Params{
			"id": block.TargetID, "owner": job.OwnerID, "workspaceId": job.WorkspaceID,
			"pageId": item.TargetPageID, "parentId": block.TargetParentID,
			"position": block.Position, "type": block.Type, "content": block.Content,
			"actorId": job.ActorID, "created": block.Created, "updated": block.Updated,
		}).Execute()
		if err != nil {
			return err
		}
		if err := projectPageDuplicationDatabaseContainerBlock(app, job, item, *block); err != nil {
			return err
		}
	}
	now := time.Now().UTC().UnixMilli()
	if err := recordWorkspacePageCopyBlocks(app, job, item.TargetPageID, blocks, now); err != nil {
		return err
	}
	if err := recordPageDuplicationBlockFileReferences(
		app, job, item.TargetPageID, blocks,
	); err != nil {
		return err
	}
	if err := copyPageDuplicationDocumentsWindow(app, job, item, blocks, !hasMore); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_page_duplication_items}}
		SET [[block_copy_cursor]]={:cursor}, [[blocks_copied]]={:done}, [[updated_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[source_page_id]]={:sourcePageId}
	`).Bind(dbx.Params{
		"jobId": job.ID, "sourcePageId": item.SourcePageID,
		"cursor": nextCursor, "done": !hasMore, "updatedAt": now,
	}).Execute()
	return err
}
