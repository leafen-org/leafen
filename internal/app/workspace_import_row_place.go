package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The page of an import into a database waits at the top of the importer's
// private pages until it is the database's row (workspace_import_database_place.go).
// Someone kept from making private pages (privateTopClosed) — a guest who
// may add rows to the database among them — may have it wait there, but
// never keeps it there: when it can't become the row — the database gone, no
// longer theirs to add to, or refusing the page — it is taken out and its
// file refused, as an import whose place is gone is. For anyone else it stays
// a private page.

// authorizeWorkspaceImportWriter is the workspace an import is made in: for
// one who may write in it, as every import is admitted and run; or, for an
// import into a database (dataSourceID), for one who may add rows to it
// (authorizeWorkspaceImportDataSourcePage), as its CSV merge admits them —
// a guest the database's page is shared with to edit, judged so at each turn
// while their import runs. One who may write in the workspace is judged as
// before.
func authorizeWorkspaceImportWriter(app core.App, ownerID, workspaceID, dataSourceID string) (workspaceAuthorization, error) {
	authorization, err := authorizeWorkspace(app, ownerID, workspaceID, permissionWorkspaceWrite)
	if dataSourceID == "" || !isPermissionDenied(err) {
		return authorization, err
	}
	container, err := authorizeWorkspaceImportDataSourcePage(app, ownerID, workspaceID, dataSourceID)
	if err != nil {
		return workspaceAuthorization{}, err
	}
	return container.Workspace, nil
}

// refuseWorkspaceImportWaitingRow refuses a page to wait for, or to be
// published waiting for, a database that can no longer take it, when its
// person couldn't keep it at the private top. A database held for a while is
// refused as held, which the import waits for.
func refuseWorkspaceImportWaitingRow(app core.App, ownerID, workspaceID, dataSourceID string) error {
	_, err := authorizeWorkspaceImportDataSource(app, ownerID, workspaceID, dataSourceID)
	if !workspaceImportParentLost(err) {
		return err
	}
	return refuseImportPageToClosedPrivatePages(app, ownerID, workspaceID)
}

// admitWorkspaceImportBatchRow judges, before a batch makes it, a top page
// that will wait for its database: whether the batch waits for a held
// database, or else the code its file is refused with.
func admitWorkspaceImportBatchRow(
	app core.App, job storedJob, dataSourceID string, position int, hold *workspaceImportBatchHold,
) (string, bool, error) {
	err := refuseWorkspaceImportWaitingRow(app, job.Owner, job.WorkspaceID, dataSourceID)
	if reason := workspaceImportHeldReason(app, job.Owner, err); reason != "" {
		if hold.waits(position, reason) {
			return "", true, nil
		}
		return errorCodePageCreateParentConflict, false, nil
	}
	if isPermissionDenied(err) {
		return errorCodePermissionDenied, false, nil
	}
	return "", false, err
}

// settleWorkspaceImportBatchPage finishes a page a batch just made: a top
// page of a batch asked to go into a database becomes its row; any other
// joins the wiki it was made under, as making a page does (page_creation.go).
// It says whether the batch waits for a held database, or took the page out
// as one its person couldn't keep at the private top.
func (r *durableJobRunner) settleWorkspaceImportBatchPage(
	ctx context.Context, job storedJob, payload workspaceImportJobPayload, row workspaceImportBatchPageRow,
	hold *workspaceImportBatchHold,
) (waits, removed bool, err error) {
	if payload.DataSourceID == "" || row.ParentPosition >= 0 {
		_, err := r.ygo.adoptPageTreeIntoWiki(ctx, job.Owner, row.PageID)
		return false, false, err
	}
	stayed, err := r.turnWorkspaceImportPageIntoRow(ctx, job.Owner, job.WorkspaceID, payload.DataSourceID, job.ID, row.PageID)
	if reason := workspaceImportHeldReason(r.app, job.Owner, err); reason != "" {
		if hold.waits(row.Position, reason) {
			return true, false, nil
		}
		stayed, err = true, nil
	}
	if err != nil || !stayed {
		return false, false, err
	}
	err = refuseImportPageToClosedPrivatePages(r.app, job.Owner, job.WorkspaceID)
	if !isPermissionDenied(err) {
		return false, false, err
	}
	return false, true, r.removeWorkspaceImportUnfilledPages(job.WorkspaceID, row.PageID)
}

// removeWorkspaceImportUnfilledPages takes out a page a batch just made and
// the pages it made under it, before anything went into them.
func (r *durableJobRunner) removeWorkspaceImportUnfilledPages(workspaceID, pageID string) error {
	return r.app.RunInTransaction(func(txApp core.App) error {
		under, err := pagesUnder(txApp, workspaceID, []string{pageID}, maxBootstrapPages)
		if err != nil {
			return err
		}
		for _, id := range append(under, pageID) {
			// No job but the batch's own names them, which goes on.
			if err := removeWorkspaceImportPageRecord(txApp, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// takeBackWorkspaceImportRow ends, refused, a published import whose page
// can't become its database's row and can't stay private: the page is staged
// again and the import's cleanup takes it out.
func (r *durableJobRunner) takeBackWorkspaceImportRow(job storedJob, refusal error) error {
	return r.app.RunInTransaction(func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		payload, err := decodeWorkspaceImportPayload(current)
		if err != nil || payload.Phase != workspaceImportPhasePublishCleanup {
			return err
		}
		page, err := txApp.FindRecordById(pagesCollection, workspaceImportPrimaryRootPageID(payload))
		if err != nil {
			return err
		}
		page.Set("notion_import_staging", true)
		if err := txApp.Save(page); err != nil {
			return err
		}
		payload.Phase, payload.CleanupLane = workspaceImportPhaseCleanup, 4
		payload.TerminalErrorCode = stableWorkspaceImportFailureCode(refusal)
		return r.updateWorkspaceImportPayload(txApp, current, payload, current.Cursor, current.Processed, false)
	})
}
