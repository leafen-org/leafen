package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A restore is no one's edit of what it brings. A restored page's blocks keep
// when they were made and last changed, and by whom, as its file carried them
// (workspace_import_archive_database_times.go), but the restore writes each
// page through the editor's own changes, which the page's history recorded as
// the person restoring changing every block then: a block's menu named the
// restore as every block's last edit (2026-12-02), and a restored page's
// versions listed the restore's steps. Before its publish the restore takes
// what it wrote of its pages' and rows' histories out, so a restored page's history
// begins at its first change after the restore, as a page a migration moved
// in does, and a block's menu reads what the restore kept of each block from
// its record (page_block_last_edit.go). A moved workspace's own history goes
// in after (workspace_move_history.go). A line of the workspace's updates the
// restore left keeps no versions, as a line from before a history beginning
// anew shows none of its changes (workspaceActivityVersionChanges): a version
// it named will be another change's.

// settleWorkspaceArchivePages settles a restore's pages as it publishes them:
// their kinds (settleWorkspaceArchivePageKinds), and their histories, which
// begin at their next change. Their histories were cleared before, a window
// of pages per write (prepareWorkspaceImportPublish); what the publish itself
// may write of them goes here.
func settleWorkspaceArchivePages(app core.App, job storedJob, kindsUnknown bool) error {
	if err := settleWorkspaceArchivePageKinds(app, job.ID, kindsUnknown); err != nil {
		return err
	}
	restored := `[[page_id]] IN (SELECT [[page]].[[id]] FROM {{leafen_pages}} AS [[page]]
		WHERE [[page]].[[workspace]] = {:workspaceId} AND ` + workspaceArchiveTargetPageSQL("[[page]]") + `)`
	_, err := app.DB().NewQuery(workspaceArchiveImportHistoryClearSQL(restored)).Bind(dbx.Params{"workspaceId": job.WorkspaceID}).Execute()
	return err
}

// workspaceArchiveImportHistoryPageWindow is how many restored pages' history
// one write clears.
const workspaceArchiveImportHistoryPageWindow = 100

// prepareWorkspaceImportPublish checks an import's source is still there, puts
// the table rows it brought outside a table in tables, and takes out, before a restore's publish, the history it wrote of the pages
// and rows it brought: the workspace's every page but the server's own
// (workspaceArchiveTargetPageSQL: a restore comes only into an empty
// workspace), a window of pages per write. Cleared in the publish's one write,
// a restore's whole history — its block and text spans, events and versions
// for every block it brought — held every other write on the server back
// until it was gone (2026-12-02). Its pages are still unpublished, so nothing
// else writes their history meanwhile.
func (r *durableJobRunner) prepareWorkspaceImportPublish(job storedJob, payload workspaceImportJobPayload) error {
	if _, err := loadStoredWorkspaceImportSource(r.app, job.ID); err != nil {
		return refusedUnlessStorage(workspaceImportStateError(), err)
	}
	if payload.Format != workspaceImportFormatNativeArchiveV2 {
		return nil
	}
	// A moved workspace is shown while its old server waits for it.
	if payload.KeepIDs {
		if err := workspaceMoveAwaited(r.app, job); err != nil {
			return err
		}
	}
	for after := ""; ; {
		window := []string{}
		if err := r.app.DB().NewQuery(`SELECT [[page]].[[id]] FROM {{leafen_pages}} AS [[page]]
			WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[id]] > {:after} AND ` + workspaceArchiveTargetPageSQL("[[page]]") + `
			ORDER BY [[page]].[[id]] LIMIT {:limit}`).Bind(dbx.Params{
			"workspaceId": job.WorkspaceID, "after": after, "limit": workspaceArchiveImportHistoryPageWindow,
		}).Column(&window); err != nil || len(window) == 0 {
			return err
		}
		encoded, err := json.Marshal(window)
		if err != nil {
			return err
		}
		restored := `[[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))`
		if err := r.app.RunInTransaction(func(txApp core.App) error {
			if err := settleImportedTableRows(txApp, window); err != nil {
				return err
			}
			_, err := txApp.DB().NewQuery(workspaceArchiveImportHistoryClearSQL(restored)).
				Bind(dbx.Params{"workspaceId": job.WorkspaceID, "pages": string(encoded)}).Execute()
			return err
		}); err != nil {
			return err
		}
		after = window[len(window)-1]
	}
}

// workspaceArchiveImportHistoryClearSQL takes out the history of the pages
// restored names, their rows in the workspace's updates kept without versions.
func workspaceArchiveImportHistoryClearSQL(restored string) string {
	return `
		DELETE FROM {{leafen_page_history_bookmarks}} WHERE ` + restored + `;
		DELETE FROM {{leafen_page_history_snapshot_blocks}} WHERE [[materialization_id]] IN
			(SELECT [[materialization_id]] FROM {{leafen_page_history_snapshot_jobs}} WHERE ` + restored + `);
		DELETE FROM {{leafen_page_history_snapshot_jobs}} WHERE ` + restored + `;
		DELETE FROM {{leafen_page_history_block_spans}} WHERE ` + restored + `;
		DELETE FROM {{leafen_page_history_text_spans}} WHERE ` + restored + `;
		DELETE FROM {{leafen_page_history_events}} WHERE ` + restored + `;
		DELETE FROM {{leafen_page_history_checkpoints}} WHERE ` + restored + `;
		DELETE FROM {{leafen_page_history_restore_receipts}} WHERE ` + restored + `;
		DELETE FROM {{leafen_page_history_versions}} WHERE ` + restored + `;
		` + letGoOfPageHistoryFilesSQL(restored) + `;
		UPDATE {{leafen_workspace_activity}} SET [[first_version]] = NULL, [[last_version]] = NULL
		WHERE [[workspace_id]] = {:workspaceId} AND [[first_version]] IS NOT NULL AND ` + restored + `;
	`
}
