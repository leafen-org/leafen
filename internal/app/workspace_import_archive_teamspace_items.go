package app

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every Teamspace a workspace's archive carries comes in as an item of its
// own, in the archive's last chunks, so one without pages is made too
// (2026-12-04: a closed Teamspace with no pages was left out of a moved
// workspace, as only the pages' Teamspaces were made). Those a page chunk
// made are found again by their requests. A Teamspace is no step of the
// import's count: an import staged before Teamspaces came as items counted
// none, and one staged after counts the same.

// workspaceImportArchiveTeamspaceItem is an archived Teamspace's item.
func workspaceImportArchiveTeamspaceItem(db *sql.DB, sourceID, encoded string) (workspaceImportStagedItem, error) {
	teamspace, err := workspaceImportArchiveTeamspaceValue(db, encoded, sourceID)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	return workspaceImportStagedItem{Teamspace: teamspace}, nil
}

// appendWorkspaceImportArchiveTeamspaces writes the archive's Teamspaces in
// its order, for an archive read whole.
func appendWorkspaceImportArchiveTeamspaces(w *workspaceImportArchiveChunkWriter, db *sql.DB) error {
	rows, err := db.Query(`SELECT source_id, value_json FROM entities WHERE kind = ? ORDER BY sequence`,
		workspaceExportItemTeamspace)
	if err != nil {
		return workspaceImportStorageError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var sourceID, encoded string
		if rows.Scan(&sourceID, &encoded) != nil {
			return workspaceImportInputError()
		}
		item, err := workspaceImportArchiveTeamspaceItem(db, sourceID, encoded)
		if err != nil {
			return err
		}
		if err := w.append(item); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return workspaceImportStorageError(err)
	}
	return nil
}

// applyWorkspaceArchiveTeamspaces makes a Teamspace chunk's Teamspaces and
// moves the import on to its next chunk.
func (r *durableJobRunner) applyWorkspaceArchiveTeamspaces(
	job storedJob,
	payload workspaceImportJobPayload,
	chunk workspaceImportStagedChunk,
	nextOffset int64,
) error {
	left := []workspaceImportLeftOut{}
	for _, item := range chunk.Items {
		made, err := r.makeWorkspaceArchiveTeamspace(job, *item.Teamspace)
		if err != nil {
			return err
		}
		if made == "" {
			left = append(left, workspaceImportLeftOut{
				ID: item.Teamspace.ID, What: workspaceExportItemTeamspace, Why: "It couldn't be made here; its pages came in as private pages",
			})
		}
		if item.Teamspace.Archived && made != "" {
			if err := r.archiveWorkspaceArchiveTeamspace(job, item.Teamspace.ID, made, item.Teamspace.ArchivedOpen); err != nil {
				return err
			}
		}
	}
	return r.app.RunInTransaction(func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued || current.Cursor != job.Cursor {
			return err
		}
		currentPayload, err := decodeWorkspaceImportPayload(current)
		if err != nil || currentPayload.ChunkIndex != payload.ChunkIndex || currentPayload.ItemOffset != 0 {
			if err != nil {
				return err
			}
			return workspaceImportStateErrorAt("archive-teamspace-frontier")
		}
		if _, err := authorizeWorkspace(txApp, current.Owner, current.WorkspaceID, permissionWorkspaceWrite); err != nil {
			return err
		}
		currentPayload.LeftOut.add(left...)
		currentPayload.SourceVerified = true
		currentPayload.ItemOffset = 0
		currentPayload.ChunkIndex++
		currentPayload.ReadyToPublish = chunk.Last
		currentPayload.Phase = workspaceImportPhaseApply
		return r.updateWorkspaceImportPayload(
			txApp, current, currentPayload, strconv.FormatInt(nextOffset, 10), current.Processed, true,
		)
	})
}

// archiveWorkspaceArchiveTeamspace archives a made Teamspace that was
// archived where it was exported, once its pages are in, through the
// ordinary archive change, the importer its archiver as for an archived
// page. One archived already — this turn retried — isn't archived again, and
// one the change refuses is kept as a live Teamspace rather than stopping the
// import. One shut to the rest of its workspace there, or of an archive from
// before that was said, is shut here, in a turn retried too: a server that
// stopped after the archiving, which opens it, hadn't shut it yet.
func (r *durableJobRunner) archiveWorkspaceArchiveTeamspace(job storedJob, archivedID, madeID string, open bool) error {
	row := struct {
		ArchivedAt int64 `db:"archived_at"`
		Revision   int   `db:"revision"`
	}{}
	if err := r.app.DB().NewQuery(`
		SELECT [[archived_at]], [[revision]] FROM {{leafen_teamspaces}}
		WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0
	`).Bind(dbx.Params{"id": madeID, "workspaceId": job.WorkspaceID}).One(&row); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if row.ArchivedAt == 0 {
		_, _, err := executeTeamspaceMutation(context.Background(), r.app, r.rooms, job.Owner, job.WorkspaceID,
			teamspaceMutationInput{
				// Not the making request's prefix, which the import's cleanup and
				// a move's places read as the Teamspaces made.
				RequestID: "workspace-import-archived:" + job.ID + ":" + archivedID,
				Action:    teamspaceActionArchive, TeamspaceID: madeID, ExpectedRevision: row.Revision,
			})
		if errors.Is(err, errTeamspaceNotFound) || errors.Is(err, errTeamspaceConflict) || errors.Is(err, errTeamspaceInvalid) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	if open {
		return nil
	}
	_, err := r.app.DB().NewQuery(`UPDATE {{leafen_teamspaces}} SET [[archived_outside]]={:unsaid} WHERE [[id]]={:id} AND [[archived_at]]!=0`).
		Bind(dbx.Params{"unsaid": teamspaceArchivedOutsideUnsaid, "id": madeID}).Execute()
	return err
}
