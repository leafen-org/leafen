package app

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func beginPageDuplicationCleanupInTransaction(
	app core.App,
	job storedPageDuplicationJob,
	errorCode string,
) error {
	now := time.Now().UTC().UnixMilli()
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_page_duplication_jobs}}
		SET [[phase]]='cleaning', [[error_code]]={:errorCode},
			[[revision]]=[[revision]]+1, [[updated_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[phase]] NOT IN ('cleaning','completed','failed')
	`).Bind(dbx.Params{
		"jobId": job.ID, "errorCode": errorCode, "updatedAt": now,
	}).Execute(); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[cursor]]='cleaning', [[attempt]]=[[max_attempts]],
			[[not_before]]={:notBefore}, [[updated]]={:updatedAt}
		WHERE [[id]]={:jobId} AND [[status]]='queued'
	`).Bind(dbx.Params{
		"jobId": job.ID, "notBefore": now + durableJobReadyDelay.Milliseconds(),
		"updatedAt": now,
	}).Execute()
	return err
}

// turnPageDuplicationToCleanup has a copy going forward begin taking away
// what it made.
func turnPageDuplicationToCleanup(app core.App, detail storedPageDuplicationJob, code, reference string) error {
	return app.RunInTransaction(func(txApp core.App) error {
		if err := beginPageDuplicationCleanupInTransaction(txApp, detail, code); err != nil {
			return err
		}
		_, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}} SET [[diagnostic_reference]]={:reference}
			WHERE [[id]]={:jobId} AND [[status]]='queued'
		`).Bind(dbx.Params{"jobId": detail.ID, "reference": reference}).Execute()
		return err
	})
}

// cleanPageDuplicationFailureWindow takes away the pages a copy that failed
// made, the deepest first, page after page while the turn's window has room,
// as a stopped import's are (workspace_import_cleanup_window.go), and says
// whether none is left. A turn for each of a page's lanes, most of them empty,
// took a copy of 60 pages half a minute, its original closed to edits all the
// while.
func cleanPageDuplicationFailureWindow(
	app core.App,
	job storedPageDuplicationJob,
) (bool, error) {
	for window := newWorkspaceImportCleanupWindow(); window.open(); {
		if done, err := cleanPageDuplicationFailurePage(app, job, window); err != nil || done {
			return done, err
		}
	}
	return false, nil
}

// cleanPageDuplicationFailurePage takes away the next page a copy that failed
// made, or as much of what is kept beside it as the window has room for, and
// says whether there was none.
func cleanPageDuplicationFailurePage(app core.App, job storedPageDuplicationJob, window *workspaceImportCleanupWindow) (bool, error) {
	item := storedPageDuplicationItem{}
	err := app.DB().NewQuery(`
		SELECT [[job_id]],[[source_page_id]],[[target_page_id]],[[cleanup_lane]],[[cleaned]]
		FROM {{leafen_page_duplication_items}}
			INDEXED BY [[idx_leafen_page_duplication_cleanup_work]]
		WHERE [[job_id]]={:jobId} AND [[page_created]]=1 AND [[cleaned]]=0
		ORDER BY [[depth]] DESC,[[target_page_id]] LIMIT 1
	`).Bind(dbx.Params{"jobId": job.ID}).One(&item)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	emptied, err := window.emptyPage(app, item.TargetPageID, &item.CleanupLane)
	if err != nil {
		return false, err
	}
	if emptied {
		err = deletePageDuplicationTarget(app, job, item.TargetPageID)
	}
	if err != nil {
		return false, err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_page_duplication_items}}
		SET [[cleanup_lane]]={:lane}, [[cleaned]]={:cleaned}, [[updated_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[source_page_id]]={:sourcePageId}
	`).Bind(dbx.Params{
		"jobId": job.ID, "sourcePageId": item.SourcePageID, "lane": item.CleanupLane, "cleaned": emptied,
		"updatedAt": time.Now().UTC().UnixMilli(),
	}).Execute()
	return false, err
}

// deletePageDuplicationTarget deletes a page a copy made once nothing is kept
// beside it; one gone already is passed by.
func deletePageDuplicationTarget(app core.App, job storedPageDuplicationJob, pageID string) error {
	target, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	target.Set("icon", "")
	target.Set("icon_type", "none")
	target.Set("cover", "")
	if err := app.Save(target); err != nil {
		return err
	}
	if err := replaceProductFilePageReferences(
		app, job.WorkspaceID, target.Id, "", "none", "",
	); err != nil {
		return err
	}
	if err := removeCopiedPropertyAccess(app, job.ID, target.Id); err != nil {
		return err
	}
	if err := markCopiedRowsGone(app, job.ID, job.WorkspaceID, target.Id); err != nil {
		return err
	}
	return app.Delete(target)
}

// cleanPageDuplicationFiles takes away the files a copy that failed brought,
// each in a write of its own, while the turn's window has room
// (cleanPageDuplicationFailureWindow).
func cleanPageDuplicationFiles(ctx context.Context, app core.App, job storedPageDuplicationJob) error {
	for window := newWorkspaceImportCleanupWindow(); window.open(); {
		if err := cleanPageDuplicationFile(ctx, app, job); err != nil {
			return err
		}
		if clean, err := pageDuplicationFilesClean(app, job.ID); err != nil || clean {
			return err
		}
	}
	return nil
}
