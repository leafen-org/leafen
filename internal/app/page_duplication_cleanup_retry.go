package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// schedulePageDuplicationRetry has a copy whose window failed try again after
// rest, its attempt counted.
func schedulePageDuplicationRetry(
	app core.App, jobID, reference, code string, applyErr error, rest time.Duration, stage string,
) error {
	now := time.Now().UTC().UnixMilli()
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[attempt]]=[[attempt]]+1, [[diagnostic_reference]]={:reference},
			[[not_before]]={:notBefore}, [[updated]]={:updatedAt}
		WHERE [[id]]={:jobId} AND [[status]]='queued'
	`).Bind(dbx.Params{
		"jobId": jobID, "reference": reference,
		"notBefore": now + rest.Milliseconds(), "updatedAt": now,
	}).Execute()
	if err == nil {
		logDurableJobDiagnostic(app, code, reference, jobID, "page-duplication.apply", stage, applyErr)
	}
	return err
}

// retryPageDuplicationCleanup has a copy's cleanup whose window failed rest
// and try again, and end once its attempts are spent (undo_retry.go). Its
// attempts count past those its copying spent, which the cleanup begins at
// (beginPageDuplicationCleanupInTransaction).
func retryPageDuplicationCleanup(app core.App, job storedJob, reference, code string, applyErr error) error {
	attempt := max(job.Attempt-job.MaxAttempts, 0)
	if undoAttemptsSpent(attempt) {
		return giveUpPageDuplicationCleanup(app, job.ID, reference, code, applyErr)
	}
	return schedulePageDuplicationRetry(app, job.ID, reference, code, applyErr, retryRest(attempt), "cleanup-retry-scheduled")
}

// giveUpPageDuplicationCleanup ends a copy whose cleanup would not finish: it
// fails under the reference of its last failure and lets its page go, which
// stayed closed to edits for as long as the server ran. Its copies not yet
// taken away stay hidden, as a copy that didn't finish is (pageDuplicationSetTargetHidden).
func giveUpPageDuplicationCleanup(app core.App, jobID, reference, code string, applyErr error) error {
	logDurableJobDiagnostic(app, code, reference, jobID, "page-duplication.cleanup", "give-up", applyErr)
	return app.RunInTransaction(func(txApp core.App) error {
		detail, err := loadPageDuplicationJobByID(txApp, jobID, "")
		if errors.Is(err, sql.ErrNoRows) ||
			(err == nil && (detail.Status != durableJobStatusQueued || detail.Phase != pageDuplicationPhaseCleaning)) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}} SET [[diagnostic_reference]]={:reference}
			WHERE [[id]]={:jobId} AND [[status]]='queued'
		`).Bind(dbx.Params{"jobId": jobID, "reference": reference}).Execute(); err != nil {
			return err
		}
		return failPageDuplicationInTransaction(txApp, detail, detail.ErrorCode)
	})
}
