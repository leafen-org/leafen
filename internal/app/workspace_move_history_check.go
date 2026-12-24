package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A moved workspace's history goes in after its pages are shown, a turn at a
// time, for a long time in a large workspace. A line that doesn't read, met
// there, ended the move with its pages already in and shown: the workspace
// took no other move, no other workspace here took the same one — its IDs were
// taken — and the person was told to try again. So the history is read whole
// first, each line as it will be read to go in, while the pages are still
// unpublished: one that doesn't read ends the move there, its cleanup takes the
// pages out, and the workspace is as empty as it was for the next try.

// checkWorkspaceMoveHistoryTurn reads a turn of a moved workspace's history
// before its pages are shown, putting nothing in.
func (r *durableJobRunner) checkWorkspaceMoveHistoryTurn(job storedJob, payload workspaceImportJobPayload) error {
	history := *payload.History
	file, err := openWorkspaceMoveHistory(r.app, &history)
	if err != nil {
		return err
	}
	defer file.Close()
	history.Checked, err = takeWorkspaceMoveHistoryLines(r.app, job.WorkspaceID, &history.Checking,
		workspaceMoveHistoryPeopleOf(payload.People), newWorkspaceMoveHistoryReader(file, history.Checking.Offset), false)
	if err != nil {
		return err
	}
	return r.app.RunInTransaction(func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		currentPayload, err := decodeWorkspaceImportPayload(current)
		if err != nil || currentPayload.CancelRequested {
			return err
		}
		currentPayload.History = &history
		return r.updateWorkspaceImportPayload(txApp, current, currentPayload, current.Cursor, current.Processed, true)
	})
}
