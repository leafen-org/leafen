package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file chosen, or one in a ZIP, that became no page — a PDF in the ZIP, a
// picture no document shows, a workbook that couldn't be read — was told of
// on the log page alone: the import's window and its notice said that all of
// it had come in. It is left out of the import as what a document had to
// leave is (import_left_out.go), so that every place the import's end is said
// counts and names it, and leads to the log page, where those that came along
// as attachments open.

// noteWorkspaceImportBatchOtherFiles counts a batch's among what it left out,
// anew each time the batch ends, the ones that came along on logPageID once
// there is one, and answers with the batch as it is now.
func (r *durableJobRunner) noteWorkspaceImportBatchOtherFiles(
	job storedJob, payload workspaceImportJobPayload, logPageID string,
) (workspaceImportJobPayload, error) {
	files := []struct {
		Name   string `db:"name"`
		FileID string `db:"file_id"`
	}{}
	if err := r.app.DB().NewQuery(`
		SELECT [[name]], [[file_id]] FROM {{leafen_workspace_import_batch_items}}
		WHERE [[job_id]] = {:jobId} AND [[kind]] = {:skipped} ORDER BY [[position]]
	`).Bind(dbx.Params{"jobId": job.ID, "skipped": workspaceImportBatchItemKindSkipped}).All(&files); err != nil {
		return payload, err
	}
	if len(files) == 0 {
		return payload, nil
	}
	err := r.scheduleWorkspaceImportBatch(job, 0, func(_ core.App, current *workspaceImportJobPayload) error {
		current.LeftOut.dropKind(workspaceImportLeftOutOtherFiles)
		for _, file := range files {
			pageID := ""
			if file.FileID != "" {
				pageID = logPageID
			}
			current.LeftOut.addKind(pageID, workspaceImportLeftOutOtherFiles, 1, []string{strings.TrimSpace(file.Name)})
		}
		payload = *current
		return nil
	})
	return payload, err
}
