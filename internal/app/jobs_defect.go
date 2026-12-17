package app

import (
	"context"
	"errors"
)

// A job whose turn panics — a defect in its kind's work or in settling
// it — ends alone, and the runner goes on with the others. Before, the panic
// ended the server, and the job, still queued, was picked again at the next
// start and ended it again, at every start.
//
// A panic in the kind's work is the window's error (apply), so the job fails
// as its kind fails any window (jobs_settle.go) — an export or import at
// once, a page copy, block move or wiki change after its attempts, its work
// undone — under the reference its panic was logged with, which leads to
// its stack. One past the work, in settling the window, fails the job here
// (guardedJobTurn) — but for the kinds that hold pages till they end, which
// go on, go back or let their pages go as their kind does
// (jobs_defect_held.go).

// apply runs one window of a job's work (applyKind), a panic in it given as
// the window's error.
func (r *durableJobRunner) apply(ctx context.Context, id string) error {
	return guardedError(r.app, "durable job", func() error { return r.applyKind(ctx, id) })
}

// guardedJobTurn is the scheduler's turn of one job (applyDurableJobTurn).
// A panic past the job's work fails the job, if it is still queued, under
// that panic's reference; it reports what the failure's write met.
func (r *durableJobRunner) guardedJobTurn(ctx context.Context, jobID string) error {
	returned, err := guardedReturn(r.app, "durable job turn", func() error { return r.applyDurableJobTurn(ctx, jobID) })
	if returned {
		return err
	}
	reference := panicReference(err)
	logDurableJobDiagnostic(r.app, errorCodeJobRunnerFailed, reference, jobID, "job.apply", "settle", err)
	if holds, heldErr := r.settleHeldJobDefect(ctx, jobID, reference, err); holds || heldErr != nil {
		return heldErr
	}
	if failErr := r.fail(jobID, reference, errorCodeJobRunnerFailed); failErr != nil {
		return errors.Join(err, failErr)
	}
	// One this failed — not one its turn had ended already — says so as a
	// failed window says it: a migration's run, and an export's or import's
	// person.
	job, readErr := loadStoredJob(r.app, jobID, "")
	// dropped read: unread, the job's failure stands and only its telling is left out
	if readErr != nil || job.Status != durableJobStatusFailed || job.DiagnosticReference != reference {
		return nil
	}
	runGuarded(r.app, "durable job failure record", func() {
		r.recordNotionImportFailure(ctx, jobID, reference, errorCodeJobRunnerFailed, err)
		if noticeErr := tellJobEnded(r.app, jobID); noticeErr != nil {
			r.app.Logger().Warn("a job's end notice wasn't written", "jobId", jobID, "error", noticeErr)
		}
	})
	return nil
}
