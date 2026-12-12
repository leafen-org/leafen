package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceImportBatchMostFailed is why most of an ended batch's files that
// failed didn't come in: the words they failed with, or the code of the
// refusal of one that failed with a code alone, the one first met of those
// as many — the reason its log page lists first
// (workspaceImportBatchFailedList). The batch's rows are counted here, by
// the failed rows' index, so "완료됨" says it from the job alone, however
// many files the batch held; nil when none failed with a reason.
func workspaceImportBatchMostFailed(app core.App, jobID string) (*workspaceImportBatchFailure, error) {
	most := struct {
		ErrorCode string `db:"error_code"`
		Message   string `db:"message"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[error_code]], trim([[message]]) AS [[message]] FROM {{leafen_workspace_import_batch_items}}
		WHERE [[job_id]] = {:jobId} AND [[state]] = {:failed} AND [[kind]] <> {:folder}
			AND (trim([[message]]) <> '' OR [[error_code]] <> '')
		GROUP BY CASE WHEN trim([[message]]) <> '' THEN 'm' || trim([[message]]) ELSE 'c' || [[error_code]] END
		ORDER BY COUNT(*) DESC, MIN([[position]]) LIMIT 1
	`).Bind(dbx.Params{
		"jobId": jobID, "failed": workspaceImportBatchItemFailed, "folder": workspaceImportBatchItemKindFolder,
	}).One(&most)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// The words it failed with say why; a code is what one refused gives.
	if most.Message != "" {
		most.ErrorCode = ""
	}
	return &workspaceImportBatchFailure{ErrorCode: most.ErrorCode, Message: most.Message}, nil
}
