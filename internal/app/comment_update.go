package app

import (
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func updateCommentRecord(
	app core.App, actorID, pageID, commentID string, input commentUpdateInput,
) (commentMutationResponse, error) {
	target := nativePageCommentTarget(pageID)
	return updateCommentRecordForTarget(
		app, actorID, target, commentID, input,
		func(txApp core.App) (commentAuthorization, error) {
			return authorizeCommentPage(
				txApp, actorID, pageID, permissionWorkspaceWrite, "",
			)
		},
	)
}

func updateCommentRecordForTarget(
	app core.App,
	actorID string,
	target nativeCommentTarget,
	commentID string,
	input commentUpdateInput,
	authorize func(core.App) (commentAuthorization, error),
) (commentMutationResponse, error) {
	input.RequestID, commentID = strings.TrimSpace(input.RequestID), strings.TrimSpace(commentID)
	if !validCommentIdentifier(commentID) || !validCommentIdentifier(target.ID) || !validCommentIdentifier(target.StoragePageID) {
		return commentMutationResponse{}, commentInvalid("%s", firstNonempty(commentIdentifierProblem("the comment ID in the path", commentID), commentIdentifierProblem("the page ID in the path", target.ID)))
	}
	bodyProblem := ""
	switch {
	case len(input.Body) == 0 && input.Resolved == nil:
		bodyProblem = "an edit sends body, resolved or both"
	case len(input.Body) != 0:
		bodyProblem = commentBodyRefusalProblem(input.Body)
	}
	if problem := firstNonempty(commentIdentifierProblem("requestId", input.RequestID),
		commentRevisionProblem(input.ExpectedRevision), bodyProblem); problem != "" {
		return commentMutationResponse{}, commentInvalid("%s", problem)
	}
	if len(input.Body) != 0 {
		if err := commentBodyProblem(input.Body); err != nil {
			return commentMutationResponse{}, err
		}
	}
	hash, err := commentRequestHash("update", target.Kind+":"+target.ID, commentID, input)
	if err != nil {
		return commentMutationResponse{}, err
	}
	response := commentMutationResponse{}
	err = app.RunInTransaction(func(txApp core.App) error {
		authorization, err := authorize(txApp)
		if err != nil {
			return err
		}
		if authorization.Target != target {
			return permissionDenied()
		}
		if replay, err := readCommentReceipt(txApp, actorID, input.RequestID, hash, &response); err != nil || replay {
			response.Duplicate = replay
			return err
		}
		row, err := loadCommentShownTo(txApp, actorID, target, commentID)
		if err != nil {
			return err
		}
		if err := authorizeCommentChange(authorization, actorID, row.AuthorID, input); err != nil {
			return err
		}
		if len(input.Body) != 0 {
			if err := enforceOrganizationDLPContent(txApp, authorization.Page.Workspace.Organization.OrganizationID, input.Body); err != nil {
				return err
			}
		}
		// A suggestion is settled by accepting or rejecting it.
		if _, suggestion := pageSuggestionThread(row); suggestion {
			return commentInvalid("the comment is an edit suggestion: accept or reject it instead")
		}
		if row.Revision != input.ExpectedRevision {
			return errCommentRevisionConflict
		}
		if len(input.Body) != 0 && !sameCommentPropertyAnchor(row.BodyJSON, string(input.Body)) {
			return commentInvalid("body keeps the property the comment was left on, as the comments list reads it")
		}
		if len(input.Body) != 0 {
			if input.Body, err = keepConnectionCommentPart(input.Body, row.BodyJSON); err != nil {
				return err
			}
			if input.Body, err = commentBodyWrittenAsStored(row.BodyJSON, input.Body); err != nil {
				return err
			}
		}
		attachments := []string(nil)
		if len(input.Body) != 0 {
			attachments, err = commentAttachmentIDs(input.Body)
			if err != nil {
				return err
			}
			if len(attachments) > 0 {
				if _, err := loadGraphFileAuthorityRecords(
					txApp, authorization.Page.Workspace.WorkspaceID, uniqueStrings(attachments),
				); err != nil {
					return refusedUnlessStorage(errCommentInvalid, err)
				}
				kept, err := commentAttachmentIDs(json.RawMessage(row.BodyJSON))
				if err != nil {
					return err
				}
				if err := authorizeCommentAttachmentFiles(txApp, actorID, attachments, kept); err != nil {
					return err
				}
			}
		}
		if len(input.Body) != 0 {
			added := commentNewlyMentioned(json.RawMessage(row.BodyJSON), input.Body)
			if err := refuseMentionGoingOutside(txApp, authorization.Page.Workspace.WorkspaceID, added); err != nil {
				return err
			}
			if err := refuseWritingToReaders(txApp, authorization.Page.Workspace.WorkspaceID, authorization.Page.Page.Id); err != nil {
				return err
			}
		}
		nowTime := time.Now().UTC()
		now := nowTime.Format(time.RFC3339Nano)
		previousBody := row.BodyJSON
		if len(input.Body) != 0 {
			row.BodyJSON, row.EditedAt = storedCommentBody(input.Body), now
		}
		if input.Resolved != nil {
			row.Resolved = *input.Resolved
		}
		if !sameCommentBody(previousBody, row.BodyJSON) {
			// What it said, where a legal hold covers it (held_comments.go).
			if err := keepHeldComment(txApp, row, heldCommentEdited, actorID); err != nil {
				return err
			}
		}
		row.Revision++
		row.UpdatedAt = now
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_comments}} SET [[body_json]]={:body},[[resolved]]={:resolved},
				[[revision]]={:revision},[[updated_at]]={:updated},[[edited_at]]={:edited}
			WHERE [[target_kind]]={:targetKind} AND [[target_id]]={:targetId}
				AND [[id]]={:commentId} AND [[revision]]={:expected}
		`).Bind(dbx.Params{
			"body": row.BodyJSON, "resolved": row.Resolved, "revision": row.Revision,
			"updated": now, "edited": row.EditedAt,
			"targetKind": target.Kind, "targetId": target.ID,
			"commentId": commentID, "expected": input.ExpectedRevision,
		}).Execute()
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil || changed != 1 {
			return refusedUnlessStorage(errCommentRevisionConflict, err)
		}
		recordCommentWebhookEvent(txApp, eventWebhookCommentUpdated, row, actorID)
		if !sameCommentBody(previousBody, row.BodyJSON) {
			if err := followCommentWords(txApp, row); err != nil {
				return err
			}
		}
		if err := noteCommentNotices(txApp, row); err != nil {
			return err
		}
		if len(input.Body) != 0 {
			if err := insertCommentEditMentionEvent(
				txApp, authorization, row, actorID, previousBody, nowTime.UnixMilli(),
			); err != nil {
				return err
			}
			if err := deleteProductFileCommentReferences(
				txApp, row.WorkspaceID, target.StoragePageID, row.ID,
			); err != nil {
				return err
			}
			if len(attachments) > 0 {
				items := make(graphFilesValue, len(attachments))
				for index, fileID := range attachments {
					items[index] = graphFileValueItem{FileID: fileID}
				}
				if err := insertProductFileReferences(
					txApp, row.WorkspaceID, target.StoragePageID,
					productFileReferenceOwnerComment,
					row.ID, "", items,
				); err != nil {
					return err
				}
			}
		}
		if err := advanceCommentPageRevision(txApp, target.StoragePageID); err != nil {
			return err
		}
		record, err := renderComment(row)
		if err != nil {
			return err
		}
		if err := attachCommentDetail(txApp, actorID, &record); err != nil {
			return err
		}
		response.Comment = record
		return insertCommentReceipt(
			txApp, actorID, row.WorkspaceID, target.StoragePageID,
			input.RequestID, hash, "update", response,
		)
	})
	return answeredAsListed(app, actorID, target, response, err)
}
