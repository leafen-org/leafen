package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A batch cut short goes on when its files are chosen again for the same
// place (reopenWorkspaceImportBatch): what came in stays, and the rest goes
// into the pages it made. That holds only while those pages are there. One
// whose pages the rest goes into went to the trash, or were deleted for good,
// would fail every file left (2026-12-06: a ZIP cancelled at 94 of 600, its
// page then put in the trash and the ZIP chosen again, failed the other 506
// as in the trash and said it had succeeded). Such a batch is over, as one
// with all its files in: chosen again, its files are imported anew, as Notion
// imports files chosen again. Restored, it goes on again. Its answer says
// which (resumable), so the import screen promises going on only for a batch
// that will.

// workspaceImportBatchGoesOn says whether the same files chosen again go on
// with this batch: it isn't all in, and every page it made that the rest goes
// into is neither in the trash, itself or under a page that is, nor deleted
// for good. A batch still taking its files goes on by the same rule.
func workspaceImportBatchGoesOn(app core.App, job storedJob) (bool, error) {
	// One that moved here with its workspace is a record alone
	// (workspace_move_imports.go).
	if job.Status == durableJobStatusCompleted && job.Processed >= job.Total || strings.HasPrefix(job.RequestID, workspaceMoveImportRequest) {
		return false, nil
	}
	places := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[place]].[[page_id]] FROM {{leafen_workspace_import_batch_items}} AS [[item]]
		JOIN {{leafen_workspace_import_batch_items}} AS [[place]]
			ON [[place]].[[job_id]] = [[item]].[[job_id]] AND [[place]].[[position]] = [[item]].[[parent_position]]
		WHERE [[item]].[[job_id]] = {:jobId} AND [[item]].[[state]] NOT IN ('imported', 'skipped')
			AND [[place]].[[page_ready]] = 1 AND [[place]].[[page_id]] <> ''
	`).Bind(dbx.Params{"jobId": job.ID}).Column(&places); err != nil {
		return false, err
	}
	lives, err := readPageLives(app, places, true)
	if err != nil {
		return false, err
	}
	for _, pageID := range places {
		if life := lives[pageID]; life.gone() || life.TrashRootID != "" {
			return false, nil
		}
	}
	return true, nil
}

// endWorkspaceImportBatchTaking ends a batch still taking its files whose
// pages went (workspaceImportBatchGoesOn), as it would end once its files
// stopped coming (closeIdleWorkspaceImportBatch): cancelled, what came in
// staying. The text it was sent is let go once this is written
// (removeWorkspaceImportBatchText); the same files chosen again start anew.
func endWorkspaceImportBatchTaking(txApp core.App, job storedJob, payload workspaceImportJobPayload, now int64) error {
	if _, err := txApp.DB().NewQuery(`
		UPDATE {{leafen_workspace_import_batch_items}} SET [[state]] = 'cancelled'
		WHERE [[job_id]] = {:jobId} AND [[state]] IN ('pending', 'received')
	`).Bind(dbx.Params{"jobId": job.ID}).Execute(); err != nil {
		return err
	}
	payload.Phase = workspaceImportPhaseCancelled
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := txApp.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[status]] = 'canceled', [[payload_json]] = {:payload}, [[error_code]] = '', [[updated]] = {:now},
			[[processed_items]] = (SELECT COUNT(*) FROM {{leafen_workspace_import_batch_items}}
				WHERE [[job_id]] = {:id} AND [[state]] = 'imported' AND [[kind]] <> 'folder')
		WHERE [[id]] = {:id} AND [[status]] = 'queued'
	`).Bind(dbx.Params{"id": job.ID, "payload": string(encoded), "now": now}).Execute(); err != nil {
		return err
	}
	return cleanupWorkspaceImportTerminalHistory(txApp, job.WorkspaceID)
}
