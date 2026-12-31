package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who sends and follows a batch of files: one who may write in the
// workspace, as any import (authorizeWorkspaceArchiveUpload); or, for a batch
// into a database, one who may add rows to it (authorizeWorkspaceImportWriter)
// — a guest the database's page is shared with to edit, as Notion's guests
// bring files into it (workspace_import_database_place.go). Anything else is
// refused first, as before.

// workspaceImportBatchOpener is the person opening a batch; ok false is a
// refusal answered here. denied is one who may not write in the workspace,
// whose batch may only go into a database (admitWorkspaceImportBatchIntoDatabase).
func workspaceImportBatchOpener(event *core.RequestEvent) (*core.Record, string, bool, bool, error) {
	user, ok := authenticatedUser(event)
	if !ok {
		return nil, "", false, false, apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	_, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceWrite)
	if err != nil && !isPermissionDenied(err) {
		return nil, "", false, false, workspaceImportAPIError(event, err, "batch-authorize")
	}
	return user, workspaceID, err != nil, true, nil
}

// admitWorkspaceImportBatchIntoDatabase admits, for one who may not write in
// the workspace, a batch only into a database they may add rows to; ok false
// is the refusal answered here, as before for anything else.
func admitWorkspaceImportBatchIntoDatabase(
	event *core.RequestEvent, userID, workspaceID string, bindErr error, dataSourceID string,
) (bool, error) {
	dataSourceID = strings.TrimSpace(dataSourceID)
	if bindErr != nil || dataSourceID == "" {
		return false, apiError(event, http.StatusForbidden, errorCodePermissionDenied, "You don't have permission to import.")
	}
	if _, err := authorizeWorkspaceImportWriter(event.App, userID, workspaceID, dataSourceID); isPermissionDenied(err) {
		return false, answerWorkspaceImportDenied(event, userID, workspaceID, "", dataSourceID)
	} else if err != nil {
		return false, workspaceImportBatchPersonRefused(event, err, "batch-authorize")
	}
	return true, nil
}

// authorizeWorkspaceImportBatchPerson judges the person of a batch's route by
// the batch its path names; a refusal is answered here, ok false.
func authorizeWorkspaceImportBatchPerson(event *core.RequestEvent, stage string) (*core.Record, string, bool, error) {
	user, ok := authenticatedUser(event)
	if !ok {
		return nil, "", false, apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	// A batch of theirs into a database is judged by the database, as
	// following it is (authorizeWorkspaceImportJob).
	judge := authorizeWorkspaceImportJob
	if event.Request.Method == http.MethodGet {
		judge = authorizeWorkspaceImportReading
	}
	err := judge(event.App, user.Id, workspaceID, strings.TrimSpace(event.Request.PathValue("jobId")))
	if err != nil {
		return nil, "", false, workspaceImportBatchPersonRefused(event, err, stage)
	}
	return user, workspaceID, true, nil
}

// workspaceImportBatchPersonRefused answers a batch's person refused.
func workspaceImportBatchPersonRefused(event *core.RequestEvent, err error, stage string) error {
	if isPermissionDenied(err) {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "You don't have permission to import.")
	}
	return workspaceImportAPIError(event, err, stage)
}
