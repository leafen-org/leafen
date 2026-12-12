package app

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Blocks copied on a page of another workspace of this server and pasted
// here bring their files with them: a block here names a file of this page's
// workspace (content_graph_file_references.go), which its people may read
// and which stays when the other workspace goes. The paste puts each file
// block in empty, as a pasted file's block is, and asks here for this
// workspace's own copy of the file it named there, which the block then takes
// as it takes an upload — the copy a page copied into another workspace makes
// of its files (page_duplication_files.go), under the same organization rule
// on copying out of a workspace. Before, the page refused the whole paste and
// only its first line stayed (of a quote, a heading and two
// columns with a picture).

type pageFileBringInput struct {
	// RequestID names the ask: asked again, it answers the same copy.
	RequestID string `json:"requestId"`
	FileID    string `json:"fileId"`
}

const pageFileBringRequestPrefix = "page-file-bring-"

func registerPageFileBringRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/pages/{pageId}/file-copies", bringPageFileRoute).Bind(apis.BodyLimit(4096))
}

// bringPageFileRoute answers the page's workspace's copy of a file the person
// may open elsewhere on this server, as an upload answers its file; a file of
// the page's own workspace is answered as it is.
func bringPageFileRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	page, err := authorizePageBody(event.App, user.Id, pageID, permissionWorkspaceWrite)
	if err != nil {
		if answered, answer := answerPageWrite(event, user.Id, pageID, err, false, "page-file-bring"); answered {
			return answer
		}
		return refusalUnlessStorage(err, func() error { return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.") })
	}
	input := pageFileBringInput{}
	if err := event.BindBody(&input); err != nil || !workspaceExportFileRecordIDPattern.MatchString(strings.TrimSpace(input.FileID)) ||
		!validProductFileUploadRequestID(pageFileBringRequestPrefix+strings.TrimSpace(input.RequestID)) || strings.TrimSpace(input.RequestID) == "" {
		return apiError(event, http.StatusBadRequest, errorCodePageFileSaveInvalid, "Give the file to copy and a requestId.")
	}
	input.FileID, input.RequestID = strings.TrimSpace(input.FileID), strings.TrimSpace(input.RequestID)
	source, from, err := authorizeWorkspaceFile(event.App, user.Id, input.FileID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return apiError(event, http.StatusNotFound, errorCodeFileNotFound, "Check the file: it isn't one you can open.")
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageFileSaveInvalid, "The file couldn't be read.", err)
	}
	if from.WorkspaceID == page.Workspace.WorkspaceID {
		return event.JSON(http.StatusOK, fileRecordResponse(source))
	}
	if err := enforceSharingSecurityCrossWorkspaceCopy(event.App, from, page.Workspace); err != nil {
		if errors.Is(err, errOrganizationSharingSecurityBlocked) {
			return writeSharingSecurityBlockedError(event)
		}
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageFileSaveInvalid, "The file couldn't be copied.", err)
	}
	if err := requireDataDiskRoom(event.App, int64(source.GetFloat("size"))); err != nil {
		return writeServerDiskLow(event, "file-upload", err)
	}
	release := acquireProductFileOperationLock(
		productFileOperationScopedNamespace(productFileOperationUploadRequest, user.Id),
		pageFileBringRequestPrefix+input.RequestID,
	)
	defer release()
	copied, _, err := copyFileIntoWorkspace(
		event.App, personAccessSubject(user.Id), user.Id, from.WorkspaceID, page.Workspace.WorkspaceID,
		pageFileBringRequestPrefix+input.RequestID, input.FileID, pageFileBringTargetID(user.Id, input.RequestID),
	)
	if errors.Is(err, errPageDuplicationConflict) {
		return apiError(event, http.StatusConflict, errorCodePageFileSaveInvalid, "The file changed or went while it was copied; copy it again.")
	}
	if err != nil {
		return directFileUploadError(event, err, "page-file-bring")
	}
	return event.JSON(http.StatusCreated, fileRecordResponse(copied))
}

// pageFileBringTargetID is the copy's ID, the same for the same ask, so an
// ask sent again answers the copy it made.
func pageFileBringTargetID(personID, requestID string) string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	sum := sha256.Sum256([]byte(personID + "\x00" + requestID))
	id := make([]byte, 15)
	for index := range id {
		id[index] = letters[int(sum[index])%len(letters)]
	}
	return string(id)
}
