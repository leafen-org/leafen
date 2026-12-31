package app

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// durableJobStoreRetryDelay is how long a job whose turn found the database
// busy or its storage unavailable waits before its next turn, as a batch
// import's document does (workspace_import_batch_runner.go).
const durableJobStoreRetryDelay = 5 * time.Second

// settleReadyJob settles a job's turn. One that went through forgets the
// Notion import's failures before it; one that failed is tried again or
// failed as its kind says.
//
// Which job failed is read, never looked up inside a write: the write
// connection is lent only with the database's write lock
// (sqlite_write_gate.go), and while another program holds that lock a write
// waits its time and is refused before it begins (2026-11-11: an import's
// failure handler opened its write to see whether the job was an import, was
// refused, so the import's own "busy, try again" was skipped and the runner
// went on to fail the import as any other job).
//
// A busy or unavailable store passes (sqlite_errors.go): the job tries again
// from where it was, a little later, whatever its kind, and is never failed
// for it. A write the store refuses here leaves the job queued as it was, and
// its next turn settles it again.
//
// An export or an import that the turn ended tells its person so
// (job_end_notices.go); a notice that couldn't be written is logged, and the
// job stays as it ended.
func (r *durableJobRunner) settleReadyJob(ctx context.Context, jobID string, applyErr error) error {
	err := r.settleReadyJobTurn(ctx, jobID, applyErr)
	if err == nil {
		if noticeErr := tellJobEnded(r.app, jobID); noticeErr != nil {
			r.app.Logger().Warn("a job's end notice wasn't written", "jobId", jobID, "error", noticeErr)
		}
	}
	return err
}

func (r *durableJobRunner) settleReadyJobTurn(ctx context.Context, jobID string, applyErr error) error {
	if applyErr == nil {
		r.storeRetriesOver(jobID)
		return r.settleNotionImportTurn(jobID)
	}
	if errors.Is(applyErr, context.Canceled) && ctx.Err() != nil {
		return ctx.Err()
	}
	// A turn a defect stopped fails under the reference its panic was
	// logged with, so the job's reference leads to its stack (jobs_defect.go).
	reference := panicReference(applyErr)
	if reference == "" {
		reference = newDiagnosticReference()
	}
	job, readErr := loadStoredJob(r.app, jobID, "")
	if readErr != nil && !errors.Is(readErr, sql.ErrNoRows) {
		return errors.Join(applyErr, readErr)
	}
	queued := readErr == nil && job.Status == durableJobStatusQueued
	if !queued {
		r.storeRetriesOver(jobID)
	}
	// A window refused for ending the server again and again isn't tried
	// again: its job has spent its attempts (jobs_window_marks.go).
	if queued && errors.Is(applyErr, errDurableJobWindowStoppedServer) {
		if err := spendDurableJobAttempts(r.app, jobID); err != nil {
			return errors.Join(applyErr, err)
		}
	}
	// Before any kind reads its own failure: page copies, block moves and
	// wiki changes counted a busy store among their attempts, and the third
	// undid the work — 1,001 lines moving into a database stopped with 256 of
	// them rows and the rest lines while another program took the write lock
	// three times for 15 s (NAS-class server).
	// For a while (jobs_settle_bounds.go).
	if queued && sqliteOperationalErrorClass(applyErr) != sqliteOperationalNone && r.storeRetryLeft(jobID) {
		return r.retryDurableJobAfterStore(job, reference, applyErr)
	}
	// What takes a page whole waits for text still coming in to it (page_text_coming_in.go).
	if queued {
		if waited, waitErr := r.waitsForText(jobID, applyErr); waitErr != nil {
			return errors.Join(applyErr, waitErr)
		} else if waited {
			return nil
		}
	}
	// One that brings in what a link gives ends the part it was at, and goes on with the rest (bring_in_jobs.go).
	if queued && job.Kind == bringInJobKind {
		return r.settleBringIn(job, applyErr)
	}
	// Page copies, block moves and wiki changes read their own kind and count
	// what else failed among their attempts.
	if handled, recoveryErr := scheduleReversibleStructuralFailure(
		r.app, jobID, reference, applyErr,
	); handled {
		return recoveryErr
	}
	if handled, recoveryErr := scheduleWikiMutationFailure(
		r.app, jobID, reference, applyErr,
	); handled {
		if recoveryErr != nil {
			return errors.Join(applyErr, recoveryErr)
		}
		return nil
	}
	// A handler that answers with an error didn't get its write: the job
	// stays queued as it was, never failed in its place.
	if queued && job.Kind == notionImportJobKind {
		if handled, retryErr := r.scheduleNotionProviderRateLimit(jobID, reference, applyErr); handled || retryErr != nil {
			if retryErr != nil {
				logDurableJobDiagnostic(
					r.app, errorCodeNotionImportProviderFailed, reference, jobID,
					"notion-import.apply", "rate-limit-scheduled", applyErr,
				)
			} else {
				logDurableJobScheduledAgain(
					r.app, notionProviderWaitLevel(applyErr), errorCodeNotionImportProviderFailed, reference, jobID,
					"notion-import.apply", "rate-limit-scheduled", "", applyErr,
				)
			}
			if retryErr != nil {
				return errors.Join(applyErr, retryErr)
			}
			return nil
		}
	}
	if queued && job.Kind == workspaceImportJobKind {
		// One meeting its page held for a while waits for it; one refused for
		// good ends in words, its publishing too (workspace_import_held.go).
		if waited, waitErr := r.waitWorkspaceImportHeld(job, reference, applyErr); waitErr != nil {
			return errors.Join(applyErr, waitErr)
		} else if waited {
			return nil
		}
		code := stableWorkspaceImportFailureCode(applyErr)
		// Its cleanup failing for good, or for the last time, ends it where
		// it is (workspace_import_failure.go).
		ended, counted, endErr := r.endSpentWorkspaceImportCleanup(job, applyErr)
		if endErr != nil {
			return errors.Join(applyErr, endErr)
		}
		if ended {
			logDurableJobDiagnostic(r.app, code, reference, jobID, "workspace-import.cleanup", "ended", applyErr)
			return nil
		}
		if handled, failureErr := r.scheduleWorkspaceImportFailure(
			r.app, jobID, reference, code, workspaceImportRefusalDetail(r.app, job, applyErr),
			retryWorkspaceImportPublication(applyErr) && !workspaceImportRefusedForGood(applyErr), counted,
		); handled || failureErr != nil {
			logDurableJobDiagnostic(
				r.app, code, reference, jobID,
				"workspace-import.apply", "recovery-scheduled", applyErr,
			)
			if failureErr != nil {
				return errors.Join(applyErr, failureErr)
			}
			return nil
		}
	}
	// An export whose page is held a while waits for it (workspace_export_held.go).
	if queued {
		if waited, waitErr := r.waitWorkspaceExportHeld(job, reference, applyErr); waitErr != nil {
			return errors.Join(applyErr, waitErr)
		} else if waited {
			return nil
		}
	}
	// A backup that found the database busy for all that while says why in
	// the system's words beside its code.
	if queued && job.Kind == administratorBackupJobKind && isSQLiteBusyError(applyErr) {
		return r.failAdministratorBackupJob(job, errorCodeAdministratorBackupCreateFailed, applyErr)
	}
	failureCode := ""
	var notionRateLimit *notionProviderRateLimitError
	if errors.As(applyErr, &notionRateLimit) {
		failureCode = errorCodeNotionImportProviderFailed
	}
	// A Notion import that ran out of attempts while Notion was away or busy
	// says Notion didn't answer, not that Leafen stopped (2026-11-06: Notion
	// unreachable for two minutes ended with "리펜이 가져오는 도중 멈췄습니다").
	// A window that ended the server again and again says so (jobs_window_marks.go).
	if failureCode == "" && errors.Is(applyErr, errDurableJobWindowStoppedServer) {
		failureCode = errorCodeJobServerStopped
	}
	if failureCode == "" && job.Kind == notionImportJobKind && notionProviderMayPass(applyErr) {
		failureCode = errorCodeNotionImportProviderFailed
	}
	if failureCode == "" {
		failureCode = stableNotionImportFailureCode(applyErr)
	}
	if failureCode == "" {
		failureCode = stableWorkspaceExportFailureCode(applyErr)
	}
	if failureCode == "" {
		failureCode = stableInstanceProductExportFailureCode(applyErr)
	}
	if failureCode == "" {
		failureCode = stableOrganizationStorageFailureCode(applyErr)
	}
	if job.Kind == administratorAccountCleanupJobKind {
		failureCode = errorCodeAdministratorAccountCleanupFailed
	}
	if failureCode == "" {
		failureCode = errorCodeJobRunnerFailed
	}
	logDurableJobDiagnostic(r.app, failureCode, reference, jobID, "job.apply", "execute", applyErr)
	if failErr := r.fail(jobID, reference, failureCode); failErr != nil {
		logDurableJobDiagnostic(r.app, failureCode, reference, jobID, "job.apply", "failure-record", failErr)
		return errors.Join(applyErr, failErr)
	}
	// A migration's run says where it stopped and why (notion_migration_failure.go).
	if job.Kind == notionImportJobKind {
		r.recordNotionImportFailure(ctx, jobID, reference, failureCode, applyErr)
	}
	return nil
}

// retryDurableJobAfterStore has a job whose turn found the store busy or
// unavailable try again from where it was: its phase, attempts and error stay
// as they were, and only its next turn moves a little later — when the store
// lets that be written at all. An import says so in its own words.
func (r *durableJobRunner) retryDurableJobAfterStore(job storedJob, reference string, applyErr error) error {
	busy := isSQLiteBusyError(applyErr)
	// Scheduled again, it is said as a warning (diagnostic_job_again.go).
	if job.Kind == workspaceImportJobKind {
		code := errorCodeWorkspaceImportStorageUnavailable
		if busy {
			code = errorCodeWorkspaceImportDatabaseBusy
		}
		logDurableJobScheduledAgain(
			r.app, slog.LevelWarn, code, reference, job.ID, "workspace-import.apply", "recovery-scheduled", "", applyErr,
		)
	} else {
		causeCode := persistentWriteStorageUnavailableCauseCode
		if busy {
			causeCode = persistentWriteDatabaseBusyCauseCode
		}
		logDurableJobScheduledAgain(
			r.app, slog.LevelWarn, errorCodeJobRunnerFailed, reference, job.ID, "job.apply", "retry-scheduled", causeCode, applyErr,
		)
	}
	now := r.clock.now().UnixMilli()
	notBefore := now + durableJobStoreRetryDelay.Milliseconds()
	if _, err := r.app.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[not_before]] = {:notBefore}, [[updated]] = {:updated}
		WHERE [[id]] = {:id} AND [[status]] = 'queued' AND [[not_before]] < {:notBefore}
	`).Bind(dbx.Params{"id": job.ID, "notBefore": notBefore, "updated": now}).Execute(); err != nil {
		return errors.Join(applyErr, err)
	}
	return nil
}
