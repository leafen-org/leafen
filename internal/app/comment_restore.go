package app

import (
	"cmp"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Taking back a comment's deletion (⌘Z after it, and ⌘⇧Z after a comment just
// sent was taken back): the comment comes back as it was — its ID, words,
// files, reactions and times, in its place in its discussion — from what the
// server keeps of it for whoever deleted it (comment_deletions_kept.go). It
// tells no one anew: a notice of it, hidden while it was gone, shows again as
// it was, read or not. It is refused to anyone else, to someone who may no
// longer delete it there, and once it isn't kept.

// errCommentDeletionNotKept is a deletion the person can't take back, or no
// longer: a comment not found.
var errCommentDeletionNotKept = errors.Join(errors.New("comment deletion not kept"), errCommentNotFound)

func registerCommentRestoreRoutes(event *core.ServeEvent) {
	event.Router.Route(commentRestoreMethod, apiRoot+commentRestorePath, commentsOfRowPage(
		refuseCommentWritesInTrash(restoreCommentRoute), refuseCommentWritesInTrash(restoreDatabaseRowCommentRoute),
	)).Bind(requestBodyLimit(1024))
	event.Router.Route(databaseRowCommentRestoreMethod, apiRoot+databaseRowCommentRestorePath,
		refuseCommentWritesInTrash(restoreDatabaseRowCommentRoute)).Bind(requestBodyLimit(1024))
}

func restoreCommentRoute(event *core.RequestEvent) error {
	user, ok, err := commentActor(event)
	if !ok {
		return err
	}
	input := commentRestoreInput{}
	if err := event.BindBody(&input); err != nil {
		return commentAPIError(event, commentBodyRefused("comment restore", err), persistentWriteComment)
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	response, err := restoreCommentForTarget(
		event.App, user.Id, nativePageCommentTarget(pageID), event.Request.PathValue("commentId"), input,
		func(txApp core.App) (commentAuthorization, error) {
			return authorizeCommentPage(txApp, user.Id, pageID, permissionWorkspaceWrite, "")
		},
	)
	if err != nil {
		return commentAPIError(event, err, persistentWriteComment)
	}
	return event.JSON(http.StatusOK, newCommentAsRead(event.App, user.Id, response))
}

func restoreDatabaseRowCommentRoute(event *core.RequestEvent) error {
	user, ok, err := commentActor(event)
	if !ok {
		return err
	}
	input := commentRestoreInput{}
	if err := event.BindBody(&input); err != nil {
		return databaseRowCommentAPIError(event, commentBodyRefused("comment restore", err), persistentWriteComment)
	}
	target, authorize, ok, err := databaseRowCommentMutationTarget(event, user.Id, strings.TrimSpace(event.Request.PathValue("rowId")))
	if !ok {
		return err
	}
	response, err := restoreCommentForTarget(
		event.App, user.Id, target, event.Request.PathValue("commentId"), input, authorize,
	)
	if err != nil {
		return databaseRowCommentAPIError(event, err, persistentWriteComment)
	}
	return event.JSON(http.StatusOK, newCommentAsRead(event.App, user.Id, response))
}

// restoreCommentForTarget takes back the actor's own deletion of a comment
// (input.Undoes, the deletion's request).
func restoreCommentForTarget(
	app core.App,
	actorID string,
	target nativeCommentTarget,
	commentID string,
	input commentRestoreInput,
	authorize func(core.App) (commentAuthorization, error),
) (commentMutationResponse, error) {
	commentID, input.RequestID, input.Undoes = strings.TrimSpace(commentID), strings.TrimSpace(input.RequestID), strings.TrimSpace(input.Undoes)
	if problem := firstNonempty(
		commentIdentifierProblem("the comment ID in the path", commentID),
		commentIdentifierProblem("the page ID in the path", target.ID),
		commentIdentifierProblem("requestId", input.RequestID), commentIdentifierProblem("undoes", input.Undoes),
	); problem != "" {
		return commentMutationResponse{}, commentInvalid("%s", problem)
	}
	hash, err := commentRequestHash("restore", target.Kind+":"+target.ID, commentID, input)
	if err != nil {
		return commentMutationResponse{}, err
	}
	key := commentDeletionKey{actorID: actorID, requestID: input.Undoes}
	response := commentMutationResponse{}
	var handover commentHandover
	restore := func(txApp core.App) error {
		response, handover = commentMutationResponse{}, commentHandover{}
		authorization, err := authorize(txApp)
		if err != nil {
			return err
		}
		if authorization.Target != target {
			return permissionDenied()
		}
		if replay, err := readCommentReceipt(txApp, actorID, input.RequestID, hash, &response); err != nil {
			return err
		} else if replay {
			row, err := loadCommentForTarget(txApp, target, commentID)
			if err != nil {
				return err
			}
			response, err = restoredCommentResponse(txApp, actorID, row)
			response.Duplicate = true
			return err
		}
		kept, found := commentDeletionsKept(txApp).of(key)
		if !found || kept.comment.ID != commentID || kept.comment.TargetKind != target.Kind || kept.comment.TargetID != target.ID ||
			kept.comment.WorkspaceID != authorization.Page.Workspace.WorkspaceID {
			return errCommentDeletionNotKept
		}
		if err := authorizeCommentDeletion(authorization, actorID, kept.comment.AuthorID); err != nil {
			return err
		}
		if err := enforceOrganizationDLPContent(txApp, authorization.Page.Workspace.Organization.OrganizationID, []byte(kept.comment.BodyJSON)); err != nil {
			return err
		}
		// Its item may have gone to another database since, on another page.
		kept.comment.PageID = target.StoragePageID
		row, taken, err := restoreKeptComment(txApp, kept)
		if err != nil {
			return err
		}
		handover = taken
		// One on a value this person doesn't see now is not theirs to bring back.
		if err := refuseClosedComment(txApp, actorID, row.ID); err != nil {
			return err
		}
		if err := advanceCommentPageRevision(txApp, row.PageID); err != nil {
			return err
		}
		if err := noteCommentNotices(txApp, row); err != nil {
			return err
		}
		recordCommentWebhookEvent(txApp, eventWebhookCommentCreated, row, actorID)
		if response, err = restoredCommentResponse(txApp, actorID, row); err != nil {
			return err
		}
		// Its words are the comment's alone to hold: the receipt names it.
		return insertCommentReceipt(txApp, actorID, row.WorkspaceID, row.PageID, input.RequestID, hash, "create",
			commentMutationResponse{Comment: commentRecord{ID: row.ID}})
	}
	err = onceMoreWhenUnsure(func() error { return app.RunInTransaction(restore) })
	if err == nil {
		commentDeletionsKept(app).letGo(key)
		if handover.FormerID != "" {
			moveCommentThreadMarks(app, actorID, handover, authorize)
		}
	}
	return answeredAsListed(app, actorID, target, response, err)
}

func restoredCommentResponse(app core.App, actorID string, row storedComment) (commentMutationResponse, error) {
	record, err := renderComment(row)
	if err != nil {
		return commentMutationResponse{}, err
	}
	if err := attachCommentDetail(app, actorID, &record); err != nil {
		return commentMutationResponse{}, err
	}
	return commentMutationResponse{Comment: record}, nil
}

// restoreKeptComment writes a kept comment back with what went with it. The
// handover is its discussion's, when it takes its first place back or its
// marks (marksOfEmptiedDiscussion).
func restoreKeptComment(app core.App, kept keptCommentDeletion) (storedComment, commentHandover, error) {
	row := kept.comment
	first, err := restoredCommentPlace(app, &row)
	if err != nil {
		return row, commentHandover{}, err
	}
	handover := commentHandover{}
	if row.ParentID == "" && first.ID == "" {
		if handover, err = marksOfEmptiedDiscussion(app, kept, row); err != nil {
			return row, commentHandover{}, err
		}
	}
	// Whoever read it before its deletion reads it again as changed.
	row.Revision++
	if err := insertKeptCommentRow(app, kept, row); err != nil {
		return row, commentHandover{}, err
	}
	if row.ParentID == "" && first.ID != "" {
		if err := giveBackCommentThread(app, first, row); err != nil {
			return row, commentHandover{}, err
		}
		handover = commentHandover{FormerID: first.ID, Thread: row}
	}
	for _, table := range keptCommentTables {
		// Whoever had a state of the discussion has it by the comment that was first meanwhile.
		if table == commentThreadStatesTable && first.ID != "" {
			continue
		}
		for _, with := range kept.with[table] {
			if userID, named := with["user_id"]; named && userID.String != "" {
				if there, err := accountThere(app, userID.String); err != nil {
					return row, commentHandover{}, err
				} else if !there {
					continue
				}
			}
			if _, err := app.DB().Insert(table, keptRowParams(with)).Execute(); err != nil {
				return row, commentHandover{}, err
			}
		}
	}
	return row, handover, giveBackCommentFiles(app, kept, row)
}

func keptRowParams(row dbx.NullStringMap) dbx.Params {
	params := make(dbx.Params, len(row))
	for name, value := range row {
		if value.Valid {
			params[name] = value.String
		} else {
			params[name] = nil
		}
	}
	return params
}

func accountThere(app core.App, userID string) (bool, error) {
	var there bool
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{users}} WHERE [[id]]={:id})`).Bind(dbx.Params{"id": userID}).Row(&there)
	return there, err
}

// restoredCommentPlace settles where a comment comes back in its discussion as
// it stands now, and answers the discussion's first comment, none when the
// comment is alone in it. One said before every comment left there is the
// first again, taking what the discussion was left on from the one that is
// first now; any other answers the comment it answered, or, that one gone,
// the first. An answer in a discussion nothing is left of has no place: what
// the discussion was left on went with its last comment.
func restoredCommentPlace(app core.App, row *storedComment) (storedComment, error) {
	if row.ParentID != "" {
		answered, err := loadCommentForTarget(app, nativeCommentTarget{Kind: row.TargetKind, ID: row.TargetID, StoragePageID: row.PageID}, row.ParentID)
		if err == nil && answered.ParentID == "" {
			return answered, nil
		}
		if err != nil && !errors.Is(err, errCommentNotFound) {
			return storedComment{}, err
		}
	}
	thread := []storedComment{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[page_id]],[[target_kind]],[[target_id]],
			[[block_id]],[[parent_id]],[[author_id]],
			[[body_json]],[[notion_discussion_id]],[[resolved]],[[revision]],
			[[created_at]],[[updated_at]],[[edited_at]]
		FROM {{leafen_comments}} INDEXED BY [[idx_leafen_comments_discussion_lookup]]
		WHERE [[workspace_id]]={:workspaceId} AND [[notion_discussion_id]]={:discussionId} AND [[notion_discussion_id]]!=''
			AND [[parent_id]]=''
		ORDER BY [[created_at]],[[id]] LIMIT 1
	`).Bind(dbx.Params{"workspaceId": row.WorkspaceID, "discussionId": row.NotionDiscussionID}).All(&thread); err != nil {
		return storedComment{}, err
	}
	if len(thread) == 0 {
		if row.ParentID != "" {
			return storedComment{}, errCommentParentGone
		}
		elsewhere, err := commentBlockElsewhere(app, *row)
		if elsewhere {
			err = errCommentDeletionNotKept
		}
		return storedComment{}, err
	}
	first := thread[0]
	// The discussion went to another page with the block it is on.
	if first.TargetKind != row.TargetKind || first.TargetID != row.TargetID {
		return storedComment{}, errCommentDeletionNotKept
	}
	if cmp.Or(strings.Compare(row.CreatedAt, first.CreatedAt), strings.Compare(row.ID, first.ID)) > 0 {
		row.ParentID, row.BlockID, row.Resolved = first.ID, first.BlockID, false
		var err error
		// What the discussion was left on is its first comment's to hold.
		row.BodyJSON, err = commentBodyWithThreadParts(row.BodyJSON, `{}`)
		return first, err
	}
	var err error
	row.ParentID, row.BlockID, row.Resolved = "", first.BlockID, first.Resolved
	row.BodyJSON, err = commentBodyWithThreadParts(row.BodyJSON, first.BodyJSON)
	return first, err
}

// marksOfEmptiedDiscussion is the handover of a discussion's marks to a
// comment coming back alone in it. The words it was left on are marked by the
// last comment deleted there, its first by then: another, where the comment
// went before the discussion's last did and is back before it.
func marksOfEmptiedDiscussion(app core.App, kept keptCommentDeletion, row storedComment) (commentHandover, error) {
	last := ""
	err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_comment_tombstones}}
		WHERE [[page_id]]={:pageId} AND [[workspace_id]]={:workspaceId}
			AND [[notion_discussion_id]]={:discussionId} AND [[notion_discussion_id]]!=''
		ORDER BY [[deleted_at]] DESC LIMIT 1
	`).Bind(dbx.Params{
		"pageId": kept.row["page_id"].String, "workspaceId": row.WorkspaceID, "discussionId": row.NotionDiscussionID,
	}).Row(&last)
	if last == "" || last == row.ID {
		return commentHandover{}, ignoreNoRows(err)
	}
	return commentHandover{FormerID: last, Thread: row}, err
}

// commentBlockElsewhere is whether the block a comment was left on is on
// another page now. One in no page went with its words, and comes back to them.
func commentBlockElsewhere(app core.App, row storedComment) (bool, error) {
	if row.BlockID == "" {
		return false, nil
	}
	var elsewhere bool
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[id]]={:blockId} AND [[page_id]]!={:targetId})
	`).Bind(dbx.Params{"blockId": row.BlockID, "targetId": row.TargetID}).Row(&elsewhere)
	return elsewhere, err
}

// insertKeptCommentRow writes the comment's own row, every column as it was
// but for its place, and ends what stood in for it while it was gone.
func insertKeptCommentRow(app core.App, kept keptCommentDeletion, row storedComment) error {
	params := keptRowParams(kept.row)
	params["parent_id"], params["block_id"], params["resolved"] = row.ParentID, row.BlockID, row.Resolved
	params["body_json"], params["revision"], params["page_id"] = row.BodyJSON, row.Revision, row.PageID
	if _, err := app.DB().Insert(commentsTable, params).Execute(); err != nil {
		return err
	}
	deletedAt := ""
	if err := app.DB().NewQuery(`DELETE FROM {{leafen_comment_tombstones}} WHERE [[id]]={:id} RETURNING [[deleted_at]]`).
		Bind(dbx.Params{"id": row.ID}).Row(&deletedAt); ignoreNoRows(err) != nil {
		return err
	}
	// Its deletion's record is done; its place there would refuse its next one.
	if _, err := app.DB().Delete(commentDeletionFrontierTable, dbx.HashExp{"comment_id": row.ID}).Execute(); err != nil {
		return err
	}
	if _, err := ensureNotionObjectIdentity(app, notionObjectIdentityComment, row.WorkspaceID, row.ID); err != nil {
		return err
	}
	if err := ensureNativeCommentTargetNotionIdentities(app, row); err != nil {
		return err
	}
	return tellOfRestoredComment(app, row, deletedAt)
}

// giveBackCommentThread gives a discussion back to the comment that was its
// first (takeOverCommentThread, turned round): the one first meanwhile and
// its replies answer it, and each person's state of it is the comment's.
func giveBackCommentThread(app core.App, first, restored storedComment) error {
	body, err := commentBodyWithThreadParts(first.BodyJSON, `{}`)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_comments}} SET [[parent_id]]={:restored}
		WHERE [[workspace_id]]={:workspaceId} AND [[target_kind]]={:targetKind} AND [[target_id]]={:targetId} AND [[parent_id]]={:first}
	`).Bind(dbx.Params{
		"restored": restored.ID, "workspaceId": first.WorkspaceID,
		"targetKind": first.TargetKind, "targetId": first.TargetID, "first": first.ID,
	}).Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_comments}}
		SET [[parent_id]]={:restored},[[resolved]]=0,[[body_json]]={:body},[[revision]]=[[revision]]+1
		WHERE [[id]]={:first}
	`).Bind(dbx.Params{"restored": restored.ID, "body": body, "first": first.ID}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE OR REPLACE {{leafen_comment_thread_states}} SET [[comment_id]]={:restored} WHERE [[comment_id]]={:first}
	`).Bind(dbx.Params{"restored": restored.ID, "first": first.ID}).Execute()
	return err
}

// giveBackCommentFiles has the comment name its files again: those still there.
func giveBackCommentFiles(app core.App, kept keptCommentDeletion, row storedComment) error {
	if len(kept.files) == 0 {
		return nil
	}
	there, err := availableGraphFileRecords(app, row.WorkspaceID, uniqueStrings(kept.files))
	if err != nil || len(there) == 0 {
		return err
	}
	items := make(graphFilesValue, 0, len(there))
	for _, fileID := range kept.files {
		if _, found := there[fileID]; found {
			items = append(items, graphFileValueItem{FileID: fileID})
		}
	}
	return insertProductFileReferences(app, row.WorkspaceID, row.PageID, productFileReferenceOwnerComment, row.ID, "", items)
}

// tellOfRestoredComment sends on the notices of a comment that came up while
// it was gone. Whose they are was asked of a comment that wasn't there
// (commentNotificationPersonal), so they were no one's and never showed: they
// go, and are sent as they would have been. One told before isn't told again.
// A delivery notes the moment it began, which may be before a deletion it
// waited for: those of the last minute before it are asked of again too, and
// one that was no one's then stays so.
func tellOfRestoredComment(app core.App, comment storedComment, deletedAt string) error {
	deleted, err := time.Parse(time.RFC3339Nano, deletedAt)
	if err != nil {
		return nil
	}
	params := dbx.Params{
		"workspaceId": comment.WorkspaceID, "id": comment.ID, "since": deleted.Add(-time.Minute).UnixMilli(), "now": time.Now().UTC().UnixMilli(),
	}
	const events = `[[event]].[[workspace_id]]={:workspaceId} AND [[event]].[[source_kind]]='comment' AND [[event]].[[source_id]]={:id}`
	unshown := []struct {
		DeliveryID string `db:"delivery_id"`
		NoticeID   string `db:"notice_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[delivery]].[[id]] AS [[delivery_id]], [[notice]].[[id]] AS [[notice_id]] FROM {{leafen_notification_events}} AS [[event]]
		JOIN {{leafen_notification_deliveries}} AS [[delivery]] ON [[delivery]].[[event_id]]=[[event]].[[id]]
			AND [[delivery]].[[status]]='delivered' AND [[delivery]].[[delivered_at]]>={:since}
		JOIN {{leafen_notifications}} AS [[notice]] ON [[notice]].[[workspace_id]]=[[event]].[[workspace_id]]
			AND [[notice]].[[user_id]]=[[delivery]].[[user_id]] AND [[notice]].[[personal]]=0
			AND [[notice]].[[activity_key]]='comment:' || [[event]].[[source_id]] || ':' || [[event]].[[source_revision]]
		WHERE ` + events).Bind(params).All(&unshown); err != nil || len(unshown) == 0 {
		return err
	}
	for _, one := range unshown {
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_notifications}} WHERE [[id]]={:id}`).Bind(dbx.Params{"id": one.NoticeID}).Execute(); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_notification_deliveries}}
			SET [[status]]='pending',[[next_attempt_at]]=0,[[delivered_at]]=0,[[updated_at]]={:now} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": one.DeliveryID, "now": params["now"]}).Execute(); err != nil {
			return err
		}
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_notification_events}} AS [[event]] SET [[status]]='delivering',[[delivery_next_attempt_at]]=0,[[completed_at]]=0
		WHERE ` + events + ` AND [[event]].[[status]]='complete'
	`).Bind(params).Execute(); err != nil {
		return err
	}
	notifyCommentNotificationMaterializationAfterCommit(app)
	return nil
}
