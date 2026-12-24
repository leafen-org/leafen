package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type pageDuplicationSourceBlock struct {
	ID             string `db:"id"`
	ParentID       string `db:"parent_id"`
	TargetID       string `db:"target_id"`
	TargetParentID string `db:"target_parent_id"`
	Position       string `db:"position"`
	Type           string `db:"type"`
	Content        string `db:"content"`
	Created        int64  `db:"created"`
	Updated        int64  `db:"updated"`
}

type pageDuplicationIdentity struct {
	SourceID string `db:"source_id"`
	TargetID string `db:"target_id"`
}

func mapPageDuplicationIdentity(
	app core.App,
	jobID, kind, sourceID, targetID, sourcePageID, targetPageID string,
	createdAt int64,
) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_page_duplication_identity_map}}
			([[job_id]],[[kind]],[[source_id]],[[target_id]],
			 [[source_page_id]],[[target_page_id]],[[created_at]])
		VALUES ({:jobId},{:kind},{:sourceId},{:targetId},
			{:sourcePageId},{:targetPageId},{:createdAt})
		ON CONFLICT ([[job_id]],[[kind]],[[source_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"jobId": jobID, "kind": kind, "sourceId": sourceID, "targetId": targetID,
		"sourcePageId": sourcePageID, "targetPageId": targetPageID, "createdAt": createdAt,
	}).Execute()
	return err
}

func copyPageDuplicationWindow(
	app core.App,
	job storedPageDuplicationJob,
) (bool, error) {
	mappingItem, err := nextPageDuplicationBlockMappingItem(app, job.ID)
	if err == nil {
		return false, mapPageDuplicationBlockWindow(app, job, mappingItem)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	databaseMapping, err := nextPageDuplicationDatabaseMappingState(app, job.ID)
	if err == nil {
		return false, mapPageDuplicationDatabaseWindow(app, job, databaseMapping)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	item, err := nextPageDuplicationCopyItem(app, job.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	// The page under the copy's hand holds still for its own windows.
	held, err := pageDuplicationHeldPage(app, job.ID)
	if err != nil {
		return false, err
	}
	if held != item.SourcePageID {
		return false, holdPageDuplicationItem(app, job, item)
	}
	if !item.PageCreated {
		return false, createPageDuplicationTarget(app, job, item)
	}
	if !item.BlocksCopied {
		return false, copyPageDuplicationBlockWindow(app, job, item)
	}
	databaseState, err := nextPageDuplicationDatabaseCopyState(app, job.ID, item.SourcePageID)
	if err == nil {
		return false, copyPageDuplicationDatabaseWindow(app, job, databaseState)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	// The page's databases take their templates once their data is copied.
	if err := copyDatabaseTemplates(
		app, job.ID, job.sourceOwner(), job.sourceWorkspace(), job.OwnerID, job.WorkspaceID, job.ActorID,
		item.SourcePageID, item.TargetPageID,
	); err != nil {
		return false, err
	}
	now := time.Now().UTC().UnixMilli()
	var marked int
	err = app.DB().NewQuery(`
		UPDATE {{leafen_page_duplication_items}}
		SET [[copied]]=1, [[updated_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[source_page_id]]={:sourcePageId}
			AND [[copied]]=0 AND [[page_created]]=1
			AND [[blocks_mapped]]=1 AND [[database_mapped]]=1 AND [[blocks_copied]]=1
		RETURNING 1
	`).Bind(dbx.Params{
		"jobId": job.ID, "sourcePageId": item.SourcePageID,
		"updatedAt": now,
	}).Row(&marked)
	if err != nil {
		return false, err
	}
	// Done, a page under the copy's top is a page like any: it shows and takes
	// changes while the rest is made.
	// The top keeps its mark until the end, which says the copy goes on.
	if item.TargetPageID != job.TargetRootPageID {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_pages}} SET [[duplication_target_job_id]]=''
			WHERE [[id]]={:pageId} AND [[duplication_target_job_id]]={:jobId}
		`).Bind(dbx.Params{"pageId": item.TargetPageID, "jobId": job.ID}).Execute(); err != nil {
			return false, err
		}
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_page_duplication_jobs}}
		SET [[copied_count]]=[[copied_count]]+1, [[held_page_id]]='', [[updated_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[phase]]='copying'
	`).Bind(dbx.Params{"jobId": job.ID, "updatedAt": now}).Execute()
	return false, err
}

func nextPageDuplicationBlockMappingItem(
	app core.App,
	jobID string,
) (storedPageDuplicationItem, error) {
	item := storedPageDuplicationItem{}
	err := app.DB().NewQuery(`
		SELECT [[job_id]],[[source_page_id]],[[target_page_id]],[[block_map_cursor]],[[blocks_mapped]]
		FROM {{leafen_page_duplication_items}}
			INDEXED BY [[idx_leafen_page_duplication_item_work]]
		WHERE [[job_id]]={:jobId} AND [[blocks_mapped]]=0 AND [[database_mapped]]=0
		ORDER BY [[depth]],[[source_page_id]] LIMIT 1
	`).Bind(dbx.Params{"jobId": jobID}).One(&item)
	return item, err
}

func nextPageDuplicationCopyItem(
	app core.App,
	jobID string,
) (storedPageDuplicationItem, error) {
	item := storedPageDuplicationItem{}
	err := app.DB().NewQuery(`
		SELECT [[job_id]],[[source_page_id]],[[target_page_id]],[[source_parent_id]],
			[[target_parent_id]],[[depth]],[[discovery_cursor]],[[discovered]],
			[[page_created]],[[block_map_cursor]],[[blocks_mapped]],
			[[block_copy_cursor]],[[blocks_copied]],[[copied]],[[published]]
		FROM {{leafen_page_duplication_items}}
		WHERE [[job_id]]={:jobId} AND [[copied]]=0
		ORDER BY [[depth]],[[source_page_id]] LIMIT 1
	`).Bind(dbx.Params{"jobId": jobID}).One(&item)
	return item, err
}

func createPageDuplicationTarget(
	app core.App,
	job storedPageDuplicationJob,
	item storedPageDuplicationItem,
) error {
	source, err := app.FindRecordById(pagesCollection, item.SourcePageID)
	if err != nil || source.GetString("workspace") != job.sourceWorkspace() ||
		source.GetString("owner") != job.sourceOwner() {
		if err != nil {
			return err
		}
		return errPageDuplicationConflict
	}
	pages, err := app.FindCollectionByNameOrId(pagesCollection)
	if err != nil {
		return err
	}
	cursors, err := reservePageCursors(app, job.OwnerID, 1)
	if err != nil {
		return err
	}
	nextCursor, err := cursors.take()
	if err != nil {
		return err
	}
	position := source.GetFloat("position")
	targetTeamspaceID := source.GetString("teamspace_id")
	// A visitor's copy of a published page goes to their private pages too.
	if job.crossWorkspace() || job.SourcePublicLinkID != "" {
		// Another workspace's teamspaces are its own: a copy at its top goes
		// to the teamspace the person chose there, which they must still be
		// able to add to, or is private.
		targetTeamspaceID = ""
		if item.SourcePageID == job.SourceRootPageID && item.TargetParentID == "" {
			if targetTeamspaceID, err = pageDuplicationDestinationTeamspace(app, job.ID); err != nil {
				return err
			}
			if targetTeamspaceID != "" {
				if err := pageDuplicationTeamspaceWritable(app, job.ActorID, job.WorkspaceID, targetTeamspaceID); err != nil {
					return err
				}
			}
		}
	}
	toPrivate := false
	if item.SourcePageID == job.SourceRootPageID && item.TargetParentID == "" && !job.crossWorkspace() {
		if toPrivate, err = pageDuplicationToPrivatePages(app, job.ID); err != nil {
			return err
		}
		if toPrivate {
			targetTeamspaceID = ""
		}
	}
	if item.TargetParentID != "" {
		targetParent, err := app.FindRecordById(pagesCollection, item.TargetParentID)
		if err != nil || targetParent.GetString("workspace") != job.WorkspaceID ||
			targetParent.GetString("owner") != job.OwnerID {
			if err != nil {
				return err
			}
			return errPageDuplicationConflict
		}
		targetTeamspaceID = targetParent.GetString("teamspace_id")
	}
	if item.SourcePageID == job.SourceRootPageID {
		position, err = nextPageSiblingPosition(app, job.WorkspaceID, item.TargetParentID)
		// A copy beside its original stands right after it (2026-10-25: it
		// stood before it, then at the end).
		if !job.crossWorkspace() && job.SourcePublicLinkID == "" && item.TargetParentID == source.GetString("parent_id") &&
			targetTeamspaceID == source.GetString("teamspace_id") {
			position, err = pageSiblingPositionAfter(app, job.WorkspaceID, item.TargetParentID, source.GetFloat("position"))
		}
		if toPrivate {
			// A copy to private pages heads them.
			position, err = firstPageSiblingPosition(app, job.WorkspaceID, "")
		}
		if err != nil {
			return err
		}
	}
	target := core.NewRecord(pages)
	target.Id = item.TargetPageID
	target.Set("owner", job.OwnerID)
	target.Set("workspace", job.WorkspaceID)
	target.Set("teamspace_id", targetTeamspaceID)
	title, err := pageDuplicationSourceTitle(app, job, item, source)
	if err != nil {
		return err
	}
	target.Set("title", title)
	titleSpans, err := pageDuplicationTitleSpans(app, job.ID, keptPageTitleSpans(source, title))
	if err != nil {
		return err
	}
	target.Set("title_spans", titleSpans)
	target.Set("content", source.GetString("content"))
	target.Set("revision", 0)
	target.Set("cursor", nextCursor)
	target.Set("parent_id", item.TargetParentID)
	target.Set("position", position)
	target.Set("is_locked", source.GetBool("is_locked"))
	target.Set("locked_by", source.GetString("locked_by"))
	target.Set("kind", source.GetString("kind"))
	applyPageTrashState(target, false, "")
	target.Set("font", source.GetString("font"))
	target.Set("small_text", source.GetBool("small_text"))
	target.Set("full_width", source.GetBool("full_width"))
	target.Set("backlinks_display", source.GetString("backlinks_display"))
	target.Set("table_of_contents_display", pageTableOfContentsDisplay(source))
	target.Set("inline_comments_display", pageInlineCommentsDisplay(source))
	target.Set("page_comments_display", source.GetString("page_comments_display"))
	// Its icon and cover; a database copied alone, the full-page database it becomes.
	shown, err := pageDuplicationTopPresentation(app, job, item, source)
	if err != nil {
		return err
	}
	shown.set(target)
	target.Set("duplication_target_job_id", job.ID)
	// A sub-page hanging on a line hangs on the line's copy, which mentions
	// the copy as its line does it (mention_anchored_pages.go); one on its
	// parent's title, on the copy's title, and one on a cell, on the copy's
	// cell of its property (mention_anchored_fields.go).
	if anchor := source.GetString(pageAnchorBlockField); anchor != "" && item.SourcePageID != job.SourceRootPageID {
		copied, err := pageDuplicationAnchor(app, job.ID, anchor)
		if err != nil {
			return err
		}
		setCopiedPageAnchor(target, source, copied)
	}
	setNewPageCustodianProvenance(target, job.ActorID)
	if err := app.Save(target); err != nil {
		return err
	}
	quiet, err := pageDuplicationQuietMentions(app, job.ID)
	if err != nil {
		return err
	}
	if !quiet {
		if err := expectPagePersonMentions(app, target.Id, time.Now().UTC().UnixMilli()); err != nil {
			return err
		}
	}
	if err := replaceProductFilePageReferences(app, job.WorkspaceID, target.Id, shown.Icon, shown.IconType, shown.Cover); err != nil {
		return err
	}
	if err := recordNotionAdminLegalHoldPageInteraction(app, pageCreatedInteraction(
		job.OrganizationID, job.WorkspaceID, target.Id, job.ActorID,
		time.Now().UTC().UnixMilli(),
	)); err != nil {
		return err
	}
	// A copy at the top says it was made once it is done (placePageDuplicationCopy).
	if !pageDuplicationTopCopy(job, item.SourcePageID, target) {
		if err := recordPageDuplicationMade(app, job, target); err != nil {
			return err
		}
	}
	_, err = app.DB().NewQuery(`
        UPDATE {{leafen_page_duplication_items}}
        SET [[page_created]]=1, [[updated_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[source_page_id]]={:sourcePageId}
	`).Bind(dbx.Params{
		"jobId": job.ID, "sourcePageId": item.SourcePageID,
		"updatedAt": time.Now().UTC().UnixMilli(),
	}).Execute()
	return err
}

func projectPageDuplicationDatabaseContainerBlock(
	app core.App,
	job storedPageDuplicationJob,
	item storedPageDuplicationItem,
	block pageDuplicationSourceBlock,
) error {
	if block.Type != graphBlockTypeInlineDatabase {
		return nil
	}
	content, err := parseDatabaseContainerBlockContent(json.RawMessage(block.Content))
	if err != nil {
		return errPageDuplicationConflict
	}
	return projectDatabaseContainerBlock(
		app, job.OwnerID, job.WorkspaceID, item.TargetPageID,
		block.TargetID, block.TargetParentID, block.Position, content,
	)
}
