package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file import can go into a database, each file its row, as Notion's file
// windows (Text & Markdown, HTML, PDF, Word, Zip) list the databases under
// "데이터베이스" beside the pages (seen 2026-11-15; its CSV window doesn't).
// The import's page is made, filled and published as any other, at the top
// of the importer's private pages, and then becomes the database's row by
// the same change that moves a page into a database (page_row_conversion.go),
// after its last row: the import's own page, judged by the database alone
// (authorizePageToBeRow). So one who may add rows to the database but make
// no page of the workspace, a guest it is shared with to edit, brings files
// into it as rows (authorizeWorkspaceImportWriter), as Notion's guests do
// (seen 2026-12-01 in two tabs: a Markdown and an HTML file, its "가져오기"
// window listing the database). That change is a change to the content
// graph of the page holding the database, so it goes outside the import's
// own transactions: a batch's top pages as soon as they are made, before
// their text goes in, and a single import's page once it is published. A lock
// on the database, or on the page holding it, refuses neither, as no move
// into a database is refused for one (database_move_lock.go). A database that
// went, or that the importer can no longer add rows to, leaves the page where
// it was made, as an import whose parent page went does — except for someone
// who couldn't keep it there (workspace_import_row_place.go).

// authorizeWorkspaceImportDataSource checks a database an import asks to go
// into: a live data source of the workspace that takes added rows
// (database_added_rows.go) and whose page the importer may change, as a
// CSV's rows joining it are checked, and gives that page. A database whose
// page is in the trash, itself or under a page that is, or deleted for good
// is refused as that page (workspaceImportTargetGone) to one who may change
// it.
func authorizeWorkspaceImportDataSource(app core.App, ownerID, workspaceID, dataSourceID string) (string, error) {
	container, err := authorizeWorkspaceImportDataSourcePage(app, ownerID, workspaceID, dataSourceID)
	if err != nil {
		return "", err
	}
	return container.Page.Id, nil
}

// authorizeWorkspaceImportDataSourcePage is authorizeWorkspaceImportDataSource
// answering the authorization of the page that holds the database.
func authorizeWorkspaceImportDataSourcePage(app core.App, ownerID, workspaceID, dataSourceID string) (pageAuthorization, error) {
	var source struct {
		PageID      string `db:"page_id"`
		WorkspaceID string `db:"workspace_id"`
	}
	err := app.DB().NewQuery(`
		SELECT [[page_id]], [[workspace_id]] FROM {{leafen_data_sources}}
		WHERE [[id]] = {:id} AND ` + databaseSourceNotTrashedSQL("{:id}") + `
			AND ` + databaseSourceTakesAddedRowsSQL("{:id}") + `
	`).Bind(dbx.Params{"id": dataSourceID}).One(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return pageAuthorization{}, permissionDenied()
	}
	if err != nil {
		return pageAuthorization{}, err
	}
	if source.WorkspaceID != workspaceID {
		return pageAuthorization{}, permissionDenied()
	}
	container, err := authorizePageBody(app, ownerID, source.PageID, permissionWorkspaceWrite)
	if isPermissionDenied(err) {
		if busy := pageHeldForMember(app, ownerID, source.PageID); busy != "" {
			return pageAuthorization{}, workspaceImportParentHeld(busy)
		}
	}
	// A database edited alone by its own shares takes rows from it too.
	container, err = authorizeImportedDatabaseAlone(app, ownerID, source.PageID, dataSourceID, container, err)
	if err != nil {
		return pageAuthorization{}, err
	}
	if container.Workspace.WorkspaceID != workspaceID {
		return pageAuthorization{}, permissionDenied()
	}
	if gone := workspaceImportTargetGone(app, source.PageID); gone != nil {
		return pageAuthorization{}, gone
	}
	if container.Page.GetBool("notion_import_staging") {
		return pageAuthorization{}, permissionDenied()
	}
	return container, nil
}

// turnWorkspaceImportPageIntoRow makes an import's page a row of the
// database it was asked to go into, a batch's in the batch's order
// (workspaceImportBatchRowPosition); a page that is a row already (a turn
// done again) stays as it is. stayed reports a page that can't become one,
// left where it was made: the database gone, no longer the importer's to add
// to, or refusing it. One held for a while, or a busy store, is an error,
// tried again.
func (r *durableJobRunner) turnWorkspaceImportPageIntoRow(
	ctx context.Context, ownerID, workspaceID, dataSourceID, batchJobID, pageID string,
) (stayed bool, err error) {
	if r.ygo == nil || dataSourceID == "" || pageID == "" {
		return false, nil
	}
	var rowOf, made string
	err = r.app.DB().NewQuery(`SELECT [[data_source_id]], [[created]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&rowOf, &made)
	if errors.Is(err, sql.ErrNoRows) || err == nil && rowOf != "" {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	containerPageID, err := authorizeWorkspaceImportDataSource(r.app, ownerID, workspaceID, dataSourceID)
	if workspaceImportParentLost(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	// A page made again under its ID, the same file chosen again after its row was taken back
	// (workspace_import_batch_failed_row.go), turns into a row anew.
	mutationID, requestHash := workspaceImportBatchRowMutationID("row", pageID, dataSourceID, made)
	_, err = r.ygo.convertPageToDatabaseRow(ctx, pageToDatabaseRowRequest{
		PrincipalID: ownerID, PageID: pageID, DataSourceID: dataSourceID, ContainerPageID: containerPageID, Imported: true,
		MutationID: mutationID, RequestHash: requestHash, Lock: pageLockIgnored, BatchJobID: batchJobID,
	})
	if err == nil || ctx.Err() != nil || workspaceImportBatchMayWait(err) {
		return false, err
	}
	if reason := workspaceImportHeldReason(r.app, ownerID, err, containerPageID, pageID); reason != "" &&
		reason != pageBusyWorkspaceMoved {
		return false, workspaceImportParentHeld(reason)
	}
	// The database refused it (it changed meanwhile): the page stays a page.
	r.app.Logger().Warn("workspace import page not made a database row", "pageId", pageID, "dataSourceId", dataSourceID, "error", err)
	return true, nil
}

// workspaceImportBatchRowSource is the database a batch's top file goes into
// as its row: a file the batch imports on its own (its own page, made and
// published by its import) rather than a page the batch made first.
func workspaceImportBatchRowSource(payload workspaceImportJobPayload, item storedWorkspaceImportBatchItem) string {
	if item.ParentPosition >= 0 || item.Kind == workspaceImportBatchItemKindDatabase || item.Format != workspaceImportFormatMarkdown {
		return ""
	}
	return payload.DataSourceID
}

// cleanupPublishedWorkspaceImportIntoRow turns the databases a published
// import's page holds inline there (workspace_import_inline_databases.go),
// makes the page the row of the database it was asked to go into, then
// cleans up as any published import does.
func (r *durableJobRunner) cleanupPublishedWorkspaceImportIntoRow(ctx context.Context, job storedJob, payload workspaceImportJobPayload) error {
	if len(payload.InlineDatabases) > 0 && r.ygo != nil {
		return r.turnWorkspaceImportDatabasesInline(ctx, job, payload)
	}
	if payload.DataSourceID != "" && !payload.AppendToExistingPage && !payload.ReplaceExistingPage &&
		payload.Format == workspaceImportFormatMarkdown {
		stayed, err := r.turnWorkspaceImportPageIntoRow(
			ctx, job.Owner, job.WorkspaceID, payload.DataSourceID, payload.BatchJobID, workspaceImportPrimaryRootPageID(payload),
		)
		if err == nil && stayed {
			// Published at the private top, it is taken back from one who
			// couldn't keep it there.
			if err = refuseImportPageToClosedPrivatePages(r.app, job.Owner, job.WorkspaceID); isPermissionDenied(err) {
				return r.takeBackWorkspaceImportRow(job, err)
			}
		}
		if err != nil {
			return err
		}
	}
	return r.cleanupPublishedWorkspaceImport(job, payload)
}
