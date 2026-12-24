package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An import always ends, and what it holds goes with it, whatever stops it.
// A turn that fails takes it to its cleanup, which takes out what it put in
// (workspace_import_cleanup_subject.go); its publishing, refused for a while,
// is tried again first. Neither is tried again without end:
//
//   - a cleanup refused in a way that doesn't clear by itself — the page gone
//     from its workspace or no longer as the import's hold found it, what it
//     kept no longer fitting, its records not as its step needs — ends at once;
//   - publishing tried again, and a cleanup failing otherwise, are tried
//     workspaceImportFailedTurns times — a cleanup 30 seconds apart (some ten
//     minutes), publishing sooner at first; then publishing gives up to the
//     cleanup, and the cleanup ends where it is;
//   - a page an operation holds for a while is waited for, uncounted, as
//     that operation ends; a busy store is the runner's to bound
//     (jobs_settle_bounds.go).
//
// Ended where it is, the import lets its page go — a replacement's hold on it
// and what it kept of it, its source — the page keeping what it holds then,
// and it shows as failed for the reason it ended or, cancelled, for its
// cleanup's (endWorkspaceImportCleanup). A cancel always comes to this end.
// Tried again every 30 seconds for good, a replacement whose cleanup its
// workspace's owner couldn't make kept its hold on its page — no row, check
// or change there for days, cancelling and restarting included.

// workspaceImportFailedTurns is how many failed turns an import's publishing
// or cleanup is tried again for.
const workspaceImportFailedTurns = 20

func (r *durableJobRunner) scheduleWorkspaceImportFailure(
	app core.App, jobID, reference, code, detail string,
	retryPublication, countCleanup bool,
) (bool, error) {
	handled := false
	err := app.RunInTransaction(func(txApp core.App) error {
		job, err := loadStoredJob(txApp, jobID, "")
		if err != nil || job.Kind != workspaceImportJobKind || job.Status != durableJobStatusQueued {
			return err
		}
		handled = true
		payload, decodeErr := decodeWorkspaceImportPayload(job)
		if decodeErr != nil {
			appendTarget := false
			if job.PageID != "" {
				if page, pageErr := txApp.FindRecordById(pagesCollection, job.PageID); pageErr == nil { // dropped read: words of the failure only; unread, the target isn't named in it
					appendTarget = !page.GetBool("notion_import_staging")
				}
			}
			payloadVersion := 1
			if appendTarget {
				payloadVersion = 2
			}
			payload = workspaceImportJobPayload{
				SchemaVersion: payloadVersion, Format: workspaceImportFormatMarkdown, Title: "corrupt import",
				RootPageID: job.PageID, RootPageIDs: []string{job.PageID}, AppendToExistingPage: appendTarget,
			}
		}
		retryDelay := durableJobReadyDelay
		preservePublication := retryPublication && payload.Phase == workspaceImportPhaseApply &&
			payload.ReadyToPublish && job.Processed == job.Total && payload.FailedTurns < workspaceImportFailedTurns
		// An ended import's cleanup keeps why it ended; its own failure is only tried again.
		if payload.Phase == workspaceImportPhaseCleanup && payload.TerminalErrorCode != "" {
			code, detail = payload.TerminalErrorCode, payload.TerminalErrorDetail
		}
		if payload.Phase == workspaceImportPhaseCleanup || payload.Phase == workspaceImportPhasePublishCleanup {
			retryDelay = workspaceImportCleanupRetryDelay
			if countCleanup {
				payload.FailedTurns++
			}
		} else if preservePublication {
			// Sooner at first, then as a cleanup is (some seven minutes in all).
			retryDelay = min(durableJobReadyDelay<<payload.FailedTurns, workspaceImportCleanupRetryDelay)
			payload.FailedTurns++
		} else {
			payload.Phase = workspaceImportPhaseCleanup
			payload.CleanupLane = 4
			payload.FailedTurns = 0
		}
		if !payload.CancelRequested {
			payload.TerminalErrorCode, payload.TerminalErrorDetail = code, detail
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		now := r.clock.now().UnixMilli()
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}}
			SET [[payload_json]] = {:payload}, [[error_code]] = {:errorCode},
				[[diagnostic_reference]] = {:reference},
				[[attempt]] = CASE WHEN [[attempt]] < [[max_attempts]] THEN [[attempt]] + 1 ELSE [[attempt]] END,
				[[not_before]] = {:notBefore}, [[updated]] = {:updated}
			WHERE [[id]] = {:id} AND [[status]] = 'queued'
		`).Bind(dbx.Params{
			"id": job.ID, "payload": string(encoded), "errorCode": code, "reference": reference,
			"notBefore": now + retryDelay.Milliseconds(), "updated": now,
		}).Execute()
		return err
	})
	return handled, err
}

// workspaceImportCleanupPage is the page an import's cleanup works in.
func workspaceImportCleanupPage(job storedJob, payload workspaceImportJobPayload) string {
	if job.PageID != "" {
		return job.PageID
	}
	return workspaceImportPrimaryRootPageID(payload)
}

// endSpentWorkspaceImportCleanup ends an import whose cleanup's turn failed
// for good, or for the last time it is tried, and reports whether it did;
// one held for a while, or with turns left, is left to be tried again
// (scheduleWorkspaceImportFailure). counted says whether the failure counts
// among its turns.
func (r *durableJobRunner) endSpentWorkspaceImportCleanup(job storedJob, refusal error) (ended, counted bool, err error) {
	payload, decodeErr := decodeWorkspaceImportPayload(job)
	if decodeErr != nil || (payload.Phase != workspaceImportPhaseCleanup && payload.Phase != workspaceImportPhasePublishCleanup) {
		return false, false, nil
	}
	if workspaceImportCleanupHeld(r.app, refusal, workspaceImportCleanupPage(job, payload)) {
		return false, false, nil
	}
	if !workspaceImportRefusedForGood(refusal) && payload.FailedTurns+1 < workspaceImportFailedTurns {
		return false, true, nil
	}
	ended, err = r.endWorkspaceImportCleanup(job, refusal)
	return ended, true, err
}

// endWorkspaceImportCleanup ends an import where its cleanup is, letting go
// of what it holds, and reports whether it did (a job no longer queued is
// left as it is).
func (r *durableJobRunner) endWorkspaceImportCleanup(job storedJob, refusal error) (bool, error) {
	payload, err := decodeWorkspaceImportPayload(job)
	if err != nil {
		return false, err
	}
	source, err := loadStoredWorkspaceImportSource(r.app, job.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if err == nil {
		if err := removeWorkspaceImportSourceFile(r.app.DataDir(), source.StorageKey); err != nil {
			return false, err
		}
	}
	for _, key := range workspaceMoveSourceKeys(payload, false) {
		if err := removeWorkspaceImportSourceFile(r.app.DataDir(), key); err != nil {
			return false, err
		}
	}
	ended := false
	err = r.app.RunInTransaction(func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		currentPayload, err := decodeWorkspaceImportPayload(current)
		if err != nil {
			return err
		}
		ended = true
		// One cancelled ends failed for the refusal, as the page may keep
		// some of what the import put in.
		if currentPayload.TerminalErrorCode == "" {
			currentPayload.TerminalErrorCode = stableWorkspaceImportFailureCode(refusal)
			currentPayload.TerminalErrorDetail = workspaceImportRefusalDetail(txApp, current, refusal)
		}
		return r.releaseEndedWorkspaceImport(txApp, current, currentPayload)
	})
	return ended, err
}

// releaseEndedWorkspaceImport ends an import whose cleanup is over or ended
// where it was: its source, its replacement's hold on its page and what it
// kept of the page go, and it shows as failed when it was refused, else as
// cancelled.
func (r *durableJobRunner) releaseEndedWorkspaceImport(
	txApp core.App,
	current storedJob,
	currentPayload workspaceImportJobPayload,
) error {
	if _, err := txApp.DB().NewQuery(`
		DELETE FROM {{leafen_workspace_import_sources}} WHERE [[job_id]] = {:jobId};
		DELETE FROM {{leafen_workspace_import_replace_snapshots}} WHERE [[job_id]] = {:jobId};
		DELETE FROM {{leafen_workspace_import_replace_leases}} WHERE [[job_id]] = {:jobId};
	`).Bind(dbx.Params{"jobId": current.ID}).Execute(); err != nil {
		return err
	}
	status := durableJobStatusCanceled
	currentPayload.Phase = workspaceImportPhaseCancelled
	if currentPayload.TerminalErrorCode != "" {
		status = durableJobStatusFailed
		currentPayload.Phase = workspaceImportPhaseFailed
	}
	encoded, err := json.Marshal(currentPayload)
	if err != nil {
		return err
	}
	now := r.clock.now().UnixMilli()
	_, err = txApp.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[status]] = {:status}, [[payload_json]] = {:payload},
			[[error_code]] = {:errorCode}, [[updated]] = {:updated}
		WHERE [[id]] = {:id} AND [[owner]] = {:owner} AND [[status]] = 'queued'
	`).Bind(dbx.Params{
		"id": current.ID, "owner": current.Owner, "status": status,
		"payload": string(encoded), "errorCode": currentPayload.TerminalErrorCode, "updated": now,
	}).Execute()
	if err != nil {
		return err
	}
	return cleanupWorkspaceImportTerminalHistory(txApp, current.WorkspaceID)
}

// workspaceImportCleanupHeld reports whether a cleanup's turn was refused at
// a page an operation holds for a while — a copy, a move, a wiki's change —
// as the system sees it, which it waits for; a page moved to another server
// or gone isn't.
func workspaceImportCleanupHeld(app core.App, refusal error, pageID string) bool {
	held := &workspaceImportHeldError{}
	if errors.As(refusal, &held) || pageHeldRefusal(refusal) != "" {
		return true
	}
	if pageID == "" || !isPermissionDenied(refusal) {
		return false
	}
	busy, err := pageBusyReasonOf(app, pageID, false)
	if err != nil {
		return !errors.Is(err, sql.ErrNoRows)
	}
	return busy != "" && busy != pageBusyDeleting && busy != pageBusyWorkspaceMoved
}
