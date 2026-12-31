package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page files are being imported into doesn't move to another workspace
// until they are in, nor does a page above it. The import goes on in the
// workspace it began in: moved away, its page took none of the rest — of 160
// files 16 were in —, first as held by the move and then as another
// workspace's. A page the import has nothing to do with moves as ever, and
// so do these once it is done, or was canceled, or its files stopped coming.

// refusePageWorkspaceMoveOfImport refuses a move of pages, given as SQL, that
// an import going on still puts something in: under one of them, on it, among
// its database's items, or in a page of its own, or above one, with files yet
// to come in (left). One of its pages with all of its own in moves.
func refusePageWorkspaceMoveOfImport(app core.App, pages string, move storedPageWorkspaceMove) error {
	var importing bool
	if _, err := queryRow(app.DB().NewQuery(`
		WITH RECURSIVE [[going]] AS (
			SELECT [[job]].[[id]], [[job]].[[payload_json]] AS [[payload]] FROM {{leafen_jobs}} AS [[job]]
			WHERE [[job]].[[workspace_id]] = {:workspace} AND [[job]].[[status]] = 'queued' AND [[job]].[[kind]] = {:import}
				AND CASE WHEN json_extract([[job]].[[payload_json]], '$.phase') = {:uploading}
					THEN [[job]].[[updated]] >= {:batchIdle} ELSE [[job]].[[not_before]] <= {:soon} END),
		[[left]] ([[job_id]], [[position]]) AS (
			SELECT [[job_id]], [[position]] FROM {{leafen_workspace_import_batch_items}}
			WHERE [[job_id]] IN (SELECT [[id]] FROM [[going]]) AND [[state]] IN ('pending','received','importing')
			UNION SELECT [[item]].[[job_id]], [[item]].[[parent_position]] FROM [[left]] JOIN {{leafen_workspace_import_batch_items}} AS [[item]]
				ON [[item]].[[job_id]] = [[left]].[[job_id]] AND [[item]].[[position]] = [[left]].[[position]]
			WHERE [[item]].[[parent_position]] >= 0)
		SELECT EXISTS (
			SELECT 1 FROM [[going]] WHERE json_extract([[payload]], '$.parentPageId') IN `+pages+`
				OR json_extract([[payload]], '$.rootPageId') IN `+pages+`
					AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_import_batch_items}} WHERE [[job_id]] = [[going]].[[id]])
				OR EXISTS (SELECT 1 FROM {{leafen_data_sources}} AS [[source]]
					WHERE [[source]].[[id]] IN (json_extract([[payload]], '$.dataSourceId'), json_extract([[payload]], '$.mergeDataSourceId'))
						AND [[source]].[[page_id]] IN `+pages+`))
			OR EXISTS (SELECT 1 FROM [[left]] JOIN {{leafen_workspace_import_batch_items}} AS [[item]]
					ON [[item]].[[job_id]] = [[left]].[[job_id]] AND [[item]].[[position]] = [[left]].[[position]]
				WHERE [[item]].[[page_id]] IN `+pages+`)`).
		Bind(dbx.Params{
			"jobId": move.JobID, "workspace": move.SourceWorkspaceID, "import": workspaceImportJobKind, "uploading": workspaceImportPhaseBatchUpload,
			"batchIdle": time.Now().Add(-workspaceMoveBatchIdle).UnixMilli(), "soon": time.Now().Add(workspaceMoveWaitAhead).UnixMilli(),
		}), &importing); err != nil || !importing {
		return err
	}
	return refusalOnPage(pageBusyError(pageBusyImporting), move.RootPageID)
}
