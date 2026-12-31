package app

import (
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A comment's file preview has "페이지에 추가" too: the file goes to the
// end of the page chosen, as a block's
// does (page_file_add_to_page.go). Whoever reads the comment may take its
// files there, onto a page they can edit.

func registerCommentFileAddToPageRoute(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/pages/{pageId}/comments/{commentId}/attachments/{fileId}/add-to-page",
		commentsOfRowPage(addPageCommentFileToPageRoute, addDatabaseRowCommentFileToPageRoute)).Bind(requestBodyLimit(4096))
}

func addPageCommentFileToPageRoute(event *core.RequestEvent) error {
	user, ok, err := commentActor(event)
	if !ok {
		return err
	}
	authorization, err := authorizeCommentPage(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("pageId")), permissionWorkspaceRead, "")
	if err != nil {
		return commentAPIError(event, err, persistentReadComment)
	}
	if held, answer := answerChangeUnderHold(event, user.Id, authorization.Target.StoragePageID); held {
		return answer
	}
	return addCommentFileToPage(event, user.Id, authorization.Target)
}

func addDatabaseRowCommentFileToPageRoute(event *core.RequestEvent) error {
	user, ok, err := commentActor(event)
	if !ok {
		return err
	}
	authorization, _, err := authorizeDatabaseRowCommentTarget(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("rowId")), permissionWorkspaceRead)
	if err != nil {
		return databaseRowCommentAPIError(event, err, persistentReadComment)
	}
	if held, answer := answerChangeUnderHold(event, user.Id, authorization.Target.StoragePageID); held {
		return answer
	}
	return addCommentFileToPage(event, user.Id, authorization.Target)
}

// addCommentFileToPage adds one of the files a comment of the target holds to
// the end of the page the body names.
func addCommentFileToPage(event *core.RequestEvent, personID string, target nativeCommentTarget) error {
	input := pageFileAddInput{}
	if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.DestinationPageID) == "" || len(input.RequestID) > pageFileAddRequestMax {
		return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "Choose the page to add the file to.")
	}
	comment, err := loadCommentShownTo(event.App, personID, target, strings.TrimSpace(event.Request.PathValue("commentId")))
	if err != nil {
		return commentAPIError(event, err, persistentReadComment)
	}
	fileID := strings.TrimSpace(event.Request.PathValue("fileId"))
	attached, err := commentAttachmentIDs([]byte(comment.BodyJSON))
	if err != nil || !slices.Contains(attached, fileID) {
		return apiError(event, http.StatusNotFound, errorCodePageFileSaveInvalid, "No such file on that comment.")
	}
	record, err := event.App.FindRecordById(filesCollection, fileID)
	if storageFailure(err) {
		return err
	}
	if err != nil || record.GetString("workspace") != comment.WorkspaceID || record.GetString("sha256") == productFileUploadPendingDigest {
		return apiError(event, http.StatusNotFound, errorCodePageFileSaveInvalid, "No such file on that comment.")
	}
	return addStoredFileToPage(event, personID, target.StoragePageID, input, record, "")
}
