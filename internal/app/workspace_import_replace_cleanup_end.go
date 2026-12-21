package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// endWorkspaceMarkdownReplaceCleanup ends a replacement whose cleanup was
// refused in a way that doesn't clear by itself — the page no longer as its
// hold found it, out of its workspace, or what it kept no longer fitting the
// page — where it is: the page keeps what it holds now and takes changes
// again, and the replacement shows as failed for the reason it ended, or,
// cancelled, for the refusal. Tried
// again every 30 seconds, such a cleanup kept its hold on the page for good,
// cancelling and restarting the server included. The refusal is logged under
// a reference of its own.
func (r *durableJobRunner) endWorkspaceMarkdownReplaceCleanup(job storedJob, refusal error) error {
	source, err := loadStoredWorkspaceImportSource(r.app, job.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return errors.Join(refusal, err)
	}
	if err == nil {
		if err := removeWorkspaceImportSourceFile(r.app.DataDir(), source.StorageKey); err != nil {
			return errors.Join(refusal, err)
		}
	}
	ended := false
	err = r.app.RunInTransaction(func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		currentPayload, err := decodeWorkspaceImportPayload(current)
		if err != nil || !currentPayload.ReplaceExistingPage || currentPayload.Phase != workspaceImportPhaseCleanup {
			if err != nil {
				return err
			}
			return workspaceImportStateErrorAt("replace-cleanup-end")
		}
		ended = true
		// One cancelled ends failed for the refusal, as the page may keep
		// some of what the replacement put in.
		if currentPayload.TerminalErrorCode == "" {
			currentPayload.TerminalErrorCode = stableWorkspaceImportFailureCode(refusal)
			currentPayload.TerminalErrorDetail = workspaceImportRefusalDetail(txApp, current, refusal)
		}
		return r.releaseWorkspaceMarkdownReplace(txApp, current, currentPayload)
	})
	if err != nil {
		return errors.Join(refusal, err)
	}
	if ended {
		logDurableJobDiagnostic(
			r.app, stableWorkspaceImportFailureCode(refusal), newDiagnosticReference(), job.ID,
			"workspace-import.cleanup", "ended-refused", refusal,
		)
	}
	return nil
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
	if !isPermissionDenied(refusal) {
		return false
	}
	busy, err := pageBusyReasonOf(app, pageID, false)
	if err != nil {
		return !errors.Is(err, sql.ErrNoRows)
	}
	return busy != "" && busy != pageBusyDeleting && busy != pageBusyWorkspaceMoved
}
