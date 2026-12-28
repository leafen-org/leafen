package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file an export's pages name may be deleted for good between their reading
// and the export's own file being written, as someone empties the trash. It
// stays out of the export, what names it with it, and the finished export
// says how many did and on which pages, as it does of one gone before
// (snapshotWorkspaceExportFiles). One deleted while the file is written has
// the file written again without it.

// workspaceExportFilesGoneTimes is how many times a file is written again.
const workspaceExportFilesGoneTimes = 5

// buildWorkspaceExportOfFilesHere writes the export's file of the files that
// are still here, noting in payload those that aren't.
func (r *durableJobRunner) buildWorkspaceExportOfFilesHere(
	ctx context.Context, job storedJob, payload *workspaceExportJobPayload,
) (storedWorkspaceExportArtifact, string, error) {
	for again := 0; ; again++ {
		gone, err := leaveOutGoneWorkspaceExportFiles(r.app, job.ID, payload)
		if err != nil {
			return storedWorkspaceExportArtifact{}, "", err
		}
		if again > 0 && gone == 0 {
			// Nothing went meanwhile: what stopped it wasn't a file.
			break
		}
		artifact, path, err := buildWorkspaceExportArtifact(ctx, r.app, job, *payload)
		if err == nil || storageFailure(err) || workspaceExportDrawingOver(err) || again == workspaceExportFilesGoneTimes {
			return artifact, path, err
		}
	}
	return buildWorkspaceExportArtifact(ctx, r.app, job, *payload)
}

// leaveOutGoneWorkspaceExportFiles takes the files no longer here out of what
// the export read, with what names them, and gives how many those were.
func leaveOutGoneWorkspaceExportFiles(app core.App, jobID string, payload *workspaceExportJobPayload) (int, error) {
	gone := map[string]struct{}{}
	if _, err := walkWorkspaceExportFileSnapshots(app, jobID, func(snapshot workspaceExportFileSnapshot) error {
		record, err := app.FindRecordById(filesCollection, snapshot.RecordID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil || record.BaseFilesPath()+"/"+record.GetString("blob") != snapshot.StorageKey {
			gone[snapshot.RecordID] = struct{}{}
		}
		return nil
	}); err != nil || len(gone) == 0 {
		return 0, err
	}
	ids := make([]string, 0, len(gone))
	for id := range gone {
		ids = append(ids, id)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return 0, err
	}
	params := func() dbx.Params { return dbx.Params{"jobId": jobID, "ids": string(encoded)} }
	pages := []string{}
	if err := app.RunInTransaction(func(txApp core.App) error {
		parts := []storedWorkspaceExportChunk{}
		if err := txApp.DB().NewQuery(`SELECT [[chunk_index]], [[item_count]], [[data_json]], [[sha256]] FROM {{leafen_workspace_export_chunks}}
			WHERE [[job_id]] = {:jobId} AND EXISTS (SELECT 1 FROM json_each([[data_json]], '$.files') AS [[file]]
				WHERE json_extract([[file]].[[value]], '$.recordId') IN (SELECT [[value]] FROM json_each({:ids})))
			ORDER BY [[chunk_index]]`).Bind(params()).All(&parts); err != nil {
			return err
		}
		for _, stored := range parts {
			part, err := decodeWorkspaceExportChunk(stored, stored.Index)
			if err != nil {
				return err
			}
			for _, pageID := range dropWorkspaceExportFiles(part.Items, gone) {
				if !slices.Contains(pages, pageID) {
					pages = append(pages, pageID)
				}
			}
			part.Files = slices.DeleteFunc(part.Files, func(file workspaceExportFileSnapshot) bool {
				_, out := gone[file.RecordID]
				return out
			})
			data, err := json.Marshal(part)
			if err != nil {
				return err
			}
			digest := sha256.Sum256(data)
			for _, table := range []string{"leafen_workspace_export_chunks", "leafen_job_chunks"} {
				set := `[[sha256]] = {:sha256}`
				if table == "leafen_workspace_export_chunks" {
					set += `, [[data_json]] = {:data}`
				}
				if _, err := txApp.DB().NewQuery(`UPDATE {{` + table + `}} SET ` + set + `
					WHERE [[job_id]] = {:jobId} AND [[chunk_index]] = {:index}`).Bind(dbx.Params{
					"jobId": jobID, "index": stored.Index, "data": string(data), "sha256": hex.EncodeToString(digest[:]),
				}).Execute(); err != nil {
					return err
				}
			}
		}
		_, err := txApp.DB().NewQuery(`DELETE FROM {{` + workspaceExportFilesTable + `}}
			WHERE [[job_id]] = {:jobId} AND [[record_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).Bind(params()).Execute()
		return err
	}); err != nil {
		return 0, err
	}
	payload.OmittedFiles += len(gone)
	for _, pageID := range pages {
		if !slices.Contains(payload.OmittedFilePages, pageID) && len(payload.OmittedFilePages) < workspaceExportOmittedPagesShown {
			payload.OmittedFilePages = append(payload.OmittedFilePages, pageID)
		}
	}
	return len(gone), nil
}
