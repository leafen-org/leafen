package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type workspaceImportCommentOwner struct {
	ID     string `db:"id"`
	PageID string `db:"page_id"`
}

type workspaceImportCommentParentOwner struct {
	ID         string `db:"id"`
	TargetKind string `db:"target_kind"`
	TargetID   string `db:"target_id"`
	BlockID    string `db:"block_id"`
}

func (r *durableJobRunner) applyWorkspaceArchiveComments(
	job storedJob,
	payload workspaceImportJobPayload,
	chunk workspaceImportStagedChunk,
	nextOffset int64,
) error {
	return r.applyWorkspaceArchiveItems(job, payload, chunk, nextOffset, func(
		txApp core.App, current storedJob, authorization workspaceAuthorization, items []workspaceImportStagedItem,
	) error {
		comments, attachments, err := validateWorkspaceImportCommentChunk(
			txApp, current, authorization, items,
		)
		if err != nil {
			return err
		}
		allFileIDs := []string{}
		for _, ids := range attachments {
			allFileIDs = append(allFileIDs, ids...)
		}
		if len(allFileIDs) > 0 {
			if _, err := loadGraphFileAuthorityRecords(
				txApp, authorization.WorkspaceID, uniqueWorkspaceImportCommentIDs(allFileIDs),
			); err != nil {
				return workspaceImportFailureAt(err, "archive-comment-file-authority")
			}
		}
		now := r.clock.now().UTC().Format(time.RFC3339Nano)
		for index, comment := range comments {
			createdAt := comment.CreatedAt
			if createdAt == "" {
				createdAt = now
			}
			discussionID, err := notionImportedCommentDiscussionID(
				txApp, authorization.WorkspaceID, comment,
			)
			if err != nil {
				return workspaceImportFailureAt(err, "archive-comment-discussion-identity")
			}
			if _, err := txApp.DB().Insert(commentsTable, dbx.Params{
				"id": comment.ID, "workspace_id": authorization.WorkspaceID,
				"page_id": comment.PageID, "block_id": comment.BlockID,
				"target_kind": comment.TargetKind, "target_id": comment.TargetID,
				"parent_id": comment.ParentID, "author_id": firstNonEmpty(comment.AuthorID, current.Owner),
				"body_json": string(comment.Body), "resolved": comment.Resolved,
				"notion_discussion_id":    discussionID,
				"workspace_import_job_id": current.ID, "created_at": createdAt,
				"updated_at": now, "edited_at": comment.EditedAt,
			}).Execute(); err != nil {
				return workspaceImportFailureAt(err, "archive-comment-insert")
			}
			if _, err := ensureNotionObjectIdentity(
				txApp, notionObjectIdentityComment, authorization.WorkspaceID, comment.ID,
			); err != nil {
				return workspaceImportFailureAt(err, "archive-comment-public-identity")
			}
			if err := ensureNativeCommentTargetNotionIdentities(txApp, storedComment{
				WorkspaceID: authorization.WorkspaceID, TargetKind: comment.TargetKind,
				TargetID: comment.TargetID, BlockID: comment.BlockID,
			}); err != nil {
				return workspaceImportFailureAt(err, "archive-comment-target-identity")
			}
			if comment.Waits && comment.BlockID != "" {
				if err := commentsWait(txApp, []leftComment{{ID: comment.ID, BlockID: comment.BlockID}}); err != nil {
					return workspaceImportFailureAt(err, "archive-comment-waits")
				}
			}
			if len(attachments[index]) > 0 {
				files := make(graphFilesValue, len(attachments[index]))
				for fileIndex, fileID := range attachments[index] {
					files[fileIndex] = graphFileValueItem{FileID: fileID}
				}
				if err := insertProductFileReferences(
					txApp, authorization.WorkspaceID, comment.PageID,
					productFileReferenceOwnerComment, comment.ID, "", files,
				); err != nil {
					return workspaceImportFailureAt(err, "archive-comment-file-reference")
				}
			}
			if err := insertWorkspaceImportCommentReactions(txApp, current.Owner, comment); err != nil {
				return workspaceImportFailureAt(err, "archive-comment-reaction")
			}
			if err := keepWorkspaceImportCommentAuthor(txApp, comment); err != nil {
				return workspaceImportFailureAt(err, "archive-comment-kept-author")
			}
		}
		commentPageIDs := make([]string, 0, len(comments))
		for _, comment := range comments {
			commentPageIDs = append(commentPageIDs, comment.PageID)
		}
		for _, pageID := range uniqueWorkspaceImportCommentIDs(commentPageIDs) {
			if err := advanceCommentPageRevision(txApp, pageID); err != nil {
				return workspaceImportFailureAt(err, "archive-comment-page-revision")
			}
		}
		return nil
	})
}

func validateWorkspaceImportCommentChunk(
	app core.App,
	job storedJob,
	authorization workspaceAuthorization,
	items []workspaceImportStagedItem,
) ([]workspaceImportStagedComment, [][]string, error) {
	comments := make([]workspaceImportStagedComment, len(items))
	pageIDs := []string{}
	blockIDs := []string{}
	rowBlockIDs := []string{}
	rowIDs := []string{}
	parentIDs := []string{}
	attachments := make([][]string, len(items))
	seen := map[string]struct{}{}
	for index, item := range items {
		if item.Comment == nil || item.Page != nil || item.Operation != nil ||
			item.PageID == "" || item.PageID != item.Comment.PageID {
			return nil, nil, workspaceImportStateErrorAt("archive-comment-item")
		}
		comment := *item.Comment
		if comment.TargetKind == "" {
			comment.TargetKind, comment.TargetID = commentTargetPage, comment.PageID
		}
		if _, duplicate := seen[comment.ID]; duplicate || !validWorkspaceImportStagedComment(comment) {
			return nil, nil, workspaceImportStateErrorAt("archive-comment-shape")
		}
		seen[comment.ID] = struct{}{}
		comments[index] = comment
		pageIDs = append(pageIDs, comment.PageID)
		if comment.BlockID != "" {
			if comment.TargetKind == commentTargetDatabaseRow {
				rowBlockIDs = append(rowBlockIDs, comment.BlockID)
			} else {
				blockIDs = append(blockIDs, comment.BlockID)
			}
		}
		if comment.TargetKind == commentTargetDatabaseRow {
			rowIDs = append(rowIDs, comment.TargetID)
		}
		if comment.ParentID != "" {
			parentIDs = append(parentIDs, comment.ParentID)
		}
		ids, err := workspaceImportCommentAttachmentIDs(comment.Body)
		if err != nil {
			return nil, nil, err
		}
		attachments[index] = ids
	}
	if err := validateWorkspaceImportCommentPages(
		app, job, authorization, uniqueWorkspaceImportCommentIDs(pageIDs),
	); err != nil {
		return nil, nil, err
	}
	blocks, err := loadWorkspaceImportCommentOwners(
		app, "leafen_blocks", "[[owner]]={:owner} AND [[workspace_id]]={:workspaceId}",
		uniqueWorkspaceImportCommentIDs(blockIDs),
		dbx.Params{"owner": authorization.OwnerID, "workspaceId": authorization.WorkspaceID},
	)
	if storageFailure(err) {
		return nil, nil, err
	}
	// One whose block is gone keeps its ID (workspaceImportArchiveCommentPlace).
	if err != nil {
		return nil, nil, workspaceImportStateErrorAt("archive-comment-block-owner")
	}
	// A database page's blocks are its row page's blocks.
	rowBlocks, err := loadWorkspaceImportCommentTargetOwners(
		app, "leafen_blocks", "page_id",
		"[[workspace_id]]={:workspaceId}",
		uniqueWorkspaceImportCommentIDs(rowBlockIDs),
		dbx.Params{"workspaceId": authorization.WorkspaceID},
	)
	if storageFailure(err) {
		return nil, nil, err
	}
	if err != nil {
		return nil, nil, workspaceImportStateErrorAt("archive-comment-row-block-owner")
	}
	rows, err := loadWorkspaceImportCommentTargetOwners(
		app, "leafen_database_rows", "page_id",
		"[[owner]]={:owner} AND [[workspace_id]]={:workspaceId}",
		uniqueWorkspaceImportCommentIDs(rowIDs),
		dbx.Params{"owner": authorization.OwnerID, "workspaceId": authorization.WorkspaceID},
	)
	if storageFailure(err) {
		return nil, nil, err
	}
	if err != nil || len(rows) != len(uniqueWorkspaceImportCommentIDs(rowIDs)) {
		return nil, nil, workspaceImportStateErrorAt("archive-comment-row-owner")
	}
	parents, err := loadWorkspaceImportCommentParents(
		app, job.ID, uniqueWorkspaceImportCommentIDs(parentIDs),
	)
	if err != nil {
		return nil, nil, err
	}
	ready := parents
	for index, comment := range comments {
		// Said to be on another page than what it is on, it goes where that is.
		if comment.TargetKind == commentTargetPage {
			comment.TargetID = comment.PageID
		} else {
			comment.PageID = rows[comment.TargetID].PageID
		}
		comments[index] = comment
		// One on a block of another page waits for it
		// (workspaceImportArchiveCommentWaits); any other whose block came in
		// on another page stays on its own, with no block.
		on := blocks
		if comment.TargetKind == commentTargetDatabaseRow {
			on = rowBlocks
		}
		if block, here := on[comment.BlockID]; here && block.PageID != comment.TargetID && !comment.Waits {
			comments[index].BlockID = ""
		}
		if comment.ParentID != "" && (ready[comment.ParentID].TargetKind != comment.TargetKind ||
			ready[comment.ParentID].TargetID != comment.TargetID) {
			return nil, nil, workspaceImportStateErrorAt("archive-comment-parent")
		}
		// A reply stands where its thread's first comment stands, as one
		// written here does (comment_reply_place.go).
		if comment.ParentID != "" {
			comments[index].BlockID = ready[comment.ParentID].BlockID
		}
		ready[comment.ID] = workspaceImportCommentParentOwner{
			ID: comment.ID, TargetKind: comment.TargetKind, TargetID: comment.TargetID, BlockID: comments[index].BlockID,
		}
	}
	return comments, attachments, nil
}

// insertWorkspaceImportCommentReactions puts back an imported comment's
// reactions, in the order they were used, and makes the exporting person's
// state of its thread the importing person's.
func insertWorkspaceImportCommentReactions(app core.App, ownerID string, comment workspaceImportStagedComment) error {
	base := time.Now().UTC()
	for index, reaction := range comment.Reactions {
		if _, err := app.DB().NewQuery(`
			INSERT OR IGNORE INTO {{leafen_comment_reactions}} ([[comment_id]],[[user_id]],[[emoji]],[[created_at]])
			VALUES ({:commentId},{:userId},{:emoji},{:at})
		`).Bind(dbx.Params{
			"commentId": comment.ID, "userId": reaction.UserID, "emoji": reaction.Emoji,
			"at": base.Add(time.Duration(index) * time.Microsecond).Format(reactionTimeLayout),
		}).Execute(); err != nil {
			return err
		}
	}
	state := comment.ThreadState
	if state == nil || comment.ParentID != "" || (!state.RepliesMuted && !state.Unread) {
		return nil
	}
	_, err := app.DB().Insert(commentThreadStatesTable, dbx.Params{
		"comment_id": comment.ID, "user_id": ownerID, "replies_muted": state.RepliesMuted,
		"marked_unread": state.Unread, "updated_at": base.Format(time.RFC3339Nano),
	}).Execute()
	return err
}

// validWorkspaceImportCommentReactions accepts at most a comment's reactions
// of every person: one emoji each, at most as many per person as a person
// may use.
func validWorkspaceImportCommentReactions(reactions []workspaceImportArchiveReaction) bool {
	seen := map[workspaceImportArchiveReaction]struct{}{}
	for _, reaction := range reactions {
		if _, duplicate := seen[reaction]; duplicate || !validCommentIdentifier(reaction.UserID) ||
			!validCommentReactionEmoji(reaction.Emoji) {
			return false
		}
		seen[reaction] = struct{}{}
	}
	return true
}

// validWorkspaceImportStagedComment takes the IDs a comment is written
// with: a moved workspace keeps them as they were made (a UUID, a row page's
// row-…), not a record's 15 characters (2026-11-03 audit: a page comment
// turned a workspace's move away).
func validWorkspaceImportStagedComment(comment workspaceImportStagedComment) bool {
	return validWorkspaceImportCommentReactions(comment.Reactions) &&
		validCommentIdentifier(comment.ID) &&
		validCommentIdentifier(comment.PageID) &&
		(comment.TargetKind == commentTargetPage || comment.TargetKind == commentTargetDatabaseRow) &&
		validCommentIdentifier(comment.TargetID) &&
		(comment.BlockID == "" || validCommentBlockIdentifier(comment.BlockID)) &&
		(comment.ParentID == "" || validCommentIdentifier(comment.ParentID)) &&
		len(comment.Body) > 0 && len(comment.Body) <= workspaceImportArchiveEntityJSONBytes &&
		json.Valid(comment.Body)
}

func loadWorkspaceImportCommentTargetOwners(
	app core.App,
	table string,
	pageColumn string,
	condition string,
	ids []string,
	params dbx.Params,
) (map[string]workspaceImportCommentOwner, error) {
	result := map[string]workspaceImportCommentOwner{}
	if len(ids) == 0 {
		return result, nil
	}
	list := workspaceImportCommentQueryList(params, "targetOwner", ids)
	rows := []workspaceImportCommentOwner{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[` + pageColumn + `]] AS [[page_id]] FROM {{` + table + `}}
		WHERE ` + condition + ` AND [[id]] IN (` + list + `)
	`).Bind(params).All(&rows)
	for _, row := range rows {
		result[row.ID] = row
	}
	return result, err
}

// validateWorkspaceImportCommentPages checks that the import made the pages:
// pages of its own, or database pages and templates under them, whose bodies
// hold databases with comments and templates of their own (2026-12-22: a
// template of a database in a database page's body stopped the archive).
func validateWorkspaceImportCommentPages(
	app core.App,
	job storedJob,
	authorization workspaceAuthorization,
	pageIDs []string,
) error {
	params := dbx.Params{
		"jobId": job.ID, "owner": authorization.OwnerID, "workspaceId": authorization.WorkspaceID,
	}
	list := workspaceImportCommentQueryList(params, "page", pageIDs)
	if len(pageIDs) == 0 {
		return workspaceImportStateErrorAt("archive-comment-page-owner")
	}
	pages := []struct {
		ID   string `db:"id"`
		Made bool   `db:"made"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[notion_import_staging]] AND EXISTS (
			SELECT 1 FROM {{leafen_workspace_archive_import_pages}} AS [[owned]]
			WHERE [[owned]].[[job_id]]={:jobId} AND [[owned]].[[page_id]]=[[page]].[[id]]) AS [[made]]
		FROM {{leafen_pages}} AS [[page]]
		WHERE [[page]].[[id]] IN (` + list + `)
			AND [[page]].[[owner]]={:owner} AND [[page]].[[workspace]]={:workspaceId}
	`).Bind(params).All(&pages); err != nil {
		return err
	}
	if len(pages) != len(pageIDs) {
		return workspaceImportStateErrorAt("archive-comment-page-owner")
	}
	for _, page := range pages {
		if !page.Made && !workspaceImportStagedRowPage(app, page.ID) {
			return workspaceImportStateErrorAt("archive-comment-page-owner")
		}
	}
	return nil
}

func loadWorkspaceImportCommentOwners(
	app core.App,
	table string,
	condition string,
	ids []string,
	params dbx.Params,
) (map[string]workspaceImportCommentOwner, error) {
	result := map[string]workspaceImportCommentOwner{}
	if len(ids) == 0 {
		return result, nil
	}
	list := workspaceImportCommentQueryList(params, "owner", ids)
	rows := []workspaceImportCommentOwner{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[page_id]] FROM {{` + table + `}}
		WHERE ` + condition + ` AND [[id]] IN (` + list + `)
	`).Bind(params).All(&rows)
	for _, row := range rows {
		result[row.ID] = row
	}
	return result, err
}

func workspaceImportCommentQueryList(params dbx.Params, prefix string, values []string) string {
	bindings := make([]string, len(values))
	for index, value := range values {
		key := fmt.Sprintf("%s%d", prefix, index)
		params[key] = value
		bindings[index] = "{:" + key + "}"
	}
	return strings.Join(bindings, ",")
}

func uniqueWorkspaceImportCommentIDs(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func workspaceImportCommentAttachmentIDs(body json.RawMessage) ([]string, error) {
	value := any(nil)
	if json.Unmarshal(body, &value) != nil {
		return nil, workspaceImportStateErrorAt("archive-comment-body")
	}
	ids := []string{}
	var walk func(any, string) error
	walk = func(current any, field string) error {
		if field == "attachmentIds" {
			items, ok := current.([]any)
			if !ok {
				return workspaceImportStateErrorAt("archive-comment-attachments")
			}
			for _, item := range items {
				id, ok := item.(string)
				if !ok || !workspaceExportFileRecordIDPattern.MatchString(id) {
					return workspaceImportStateErrorAt("archive-comment-attachment")
				}
				ids = append(ids, id)
			}
			return nil
		}
		switch typed := current.(type) {
		case []any:
			for _, child := range typed {
				if err := walk(child, field); err != nil {
					return err
				}
			}
		case map[string]any:
			for key, child := range typed {
				if err := walk(child, key); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(value, ""); err != nil {
		return nil, err
	}
	return uniqueWorkspaceImportCommentIDs(ids), nil
}
