package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notion-duplicate-page copies a page by a job that fills the copy in after
// the answer, and a database page or a template at once, with no job: only
// the databases and sub-pages in its body are copied after it. The answer
// says the same of all — the copy's page_id, which notion-get-async-task
// takes — so the ID of a copy made at once is answered too, as done or
// still taking its databases. Refused as "no task of that ID is this
// account's", an agent asked twenty times over for a copy that was there
// from the start (2026-12-22). A page whose job's record is gone is done the
// same way: nothing fills it any more.

// mcpCopiedPageID is the page a task_id names as notion-duplicate-page's
// answers and this tool's do: its page_id or address, or, for a database's
// copy, that database's address.
func mcpCopiedPageID(app core.App, taskID string) (string, error) {
	copyID := mcpLocalID(app, taskID)
	// dropped read: a page's ID stands as it is; unread, it is looked for as a database's next
	if _, err := app.FindRecordById(pagesCollection, copyID); err == nil {
		return copyID, nil
	}
	pageID, database, inline, err := mcpDatabaseOwnPage(app, copyID)
	if err != nil || !database || inline {
		return copyID, err
	}
	return pageID, nil
}

// mcpCopyWithoutTask is the state of the copy a task_id names that no job of
// the account's makes: succeeded, or running while its databases are still
// copied into it. Only a page the connection reaches is told of; any other
// is not found.
func mcpCopyWithoutTask(app core.App, authority mcpAuthority, written, copyID string) (notionMCPGetAsyncTaskOutput, error) {
	if !mcpWrittenAsReference(written) {
		return notionMCPGetAsyncTaskOutput{}, mcpInvalidReference(written)
	}
	missing := mcpFoundNone(errorCodePageNotFound, "no copy with ID %s that you can reach here: task_id is the page_id "+
		"notion-duplicate-page answered", mcpReferenceID(written))
	page, err := authorizeMCPPageRead(app, authority.PrincipalID, copyID)
	if storageFailure(err) {
		return notionMCPGetAsyncTaskOutput{}, failedBecause(errMCPToolFailed, err)
	}
	// While a database is put in its body, the copy it is put in is held, from
	// reading too: whoever reaches it is told it is still being made.
	if err != nil && mcpPageHeld(app, authority, copyID) != "" {
		copied, err := app.FindRecordById(pagesCollection, copyID)
		if err != nil {
			return notionMCPGetAsyncTaskOutput{}, failedBecause(errMCPToolFailed, err)
		}
		return mcpCopyTaskState(app, authority, copied, true), nil
	}
	if err != nil || !mcpAuthorityReachesPageID(app, authority, copyID) {
		return notionMCPGetAsyncTaskOutput{}, missing
	}
	workspaceID := page.Workspace.WorkspaceID
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true, WorkspaceID: workspaceID}, permissionWorkspaceRead)
	if err != nil || workspace.WorkspaceID != workspaceID {
		return notionMCPGetAsyncTaskOutput{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
	}
	filling, err := mcpPageStillFilling(app, copyID)
	if err != nil {
		return notionMCPGetAsyncTaskOutput{}, failedBecause(errMCPToolFailed, err)
	}
	return mcpCopyTaskState(app, authority, page.Page, filling), nil
}

// mcpCopyTaskState is such a copy's state as the tool answers it.
func mcpCopyTaskState(app core.App, authority mcpAuthority, copied *core.Record, filling bool) notionMCPGetAsyncTaskOutput {
	output := notionMCPGetAsyncTaskOutput{
		Object: "async_task", ID: copied.Id, Status: "succeeded", Phase: pageDuplicationPhaseCompleted,
		CreatedTime: personClockMillisOf(copied.GetString("created"), authority.clock()),
		Operation:   notionMCPDuplicatePageOperation{Surface: "mcp", OperationName: "duplicate_page"},
	}
	if filling {
		output.Status, output.Phase, output.PollAfterSeconds = "running", pageDuplicationPhaseCopying, 2
		return output
	}
	output.Result = &notionMCPAsyncTaskResult{PageID: copied.Id, URL: mcpPageAddress(app, authority, copied.Id)}
	return output
}

// mcpPageStillFilling says whether a copy is still being made into the page:
// its body's databases and sub-pages, or the whole of it by someone else's
// job.
func mcpPageStillFilling(app core.App, pageID string) (bool, error) {
	if copying, err := rowPageDatabasesCopying(app, pageID); err != nil || copying {
		return copying, err
	}
	filling := false
	err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_page_duplication_jobs}}
		WHERE [[target_root_page_id]] = {:pageId} AND [[phase]] NOT IN ('completed', 'failed'))`).
		Bind(dbx.Params{"pageId": pageID}).Row(&filling)
	return filling, err
}
