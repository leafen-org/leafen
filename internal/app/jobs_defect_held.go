package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block move, a page copy, a page's workspace move and a wiki change hold
// their pages for as long as the phase they keep says they are under way,
// whatever became of their job. One whose job alone failed left them held
// for good: no turn came again to finish it or take it back, and an
// administrator lets go only of one still queued (undo_hold_let_go.go). So a
// defect in settling a window of one of these is that window's failure, as
// its kind settles any other (undo_retry.go): tried again after a rest, gone
// back after its attempts, let go in the end. Should what settles it be what
// is defective, the job rests and stays queued, and once as many attempts
// have gone as a way back has, its kind's next step is taken here.

// pageHoldingJobs are those kinds, with the table that keeps their phase.
var pageHoldingJobs = map[string]string{
	blockMoveJobKind:         "leafen_block_move_jobs",
	pageDuplicationJobKind:   "leafen_page_duplication_jobs",
	pageWorkspaceMoveJobKind: "leafen_page_workspace_moves",
	wikiMutationJobKind:      "leafen_wiki_mutations",
}

// settleHeldJobDefect settles a defect past the work of a job that holds
// pages; false for any other job.
func (r *durableJobRunner) settleHeldJobDefect(ctx context.Context, jobID, reference string, defect error) (bool, error) {
	job, err := loadStoredJob(r.app, jobID, "")
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if _, holds := pageHoldingJobs[job.Kind]; err != nil || !holds {
		return false, err
	}
	if job.Status != durableJobStatusQueued {
		return true, nil
	}
	if returned, err := guardedReturn(r.app, "durable job failure", func() error {
		return r.settleReadyJobTurn(ctx, jobID, defect)
	}); returned {
		return true, err
	}
	if job, err = loadStoredJob(r.app, jobID, ""); err != nil || job.Status != durableJobStatusQueued {
		return true, err
	}
	if undoAttemptsSpent(job.Attempt) {
		moved := false
		if err := guardedError(r.app, "durable job held pages", func() (err error) {
			moved, err = moveHeldJobOn(r.app, job, reference, defect)
			return err
		}); err != nil {
			logDurableJobDiagnostic(r.app, errorCodeJobRunnerFailed, reference, jobID, "job.apply", "held-pages", err)
		} else if moved {
			return true, nil
		}
	}
	now := r.clock.now().UnixMilli()
	_, err = r.app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[attempt]]=[[attempt]]+1,[[diagnostic_reference]]={:reference},[[not_before]]={:notBefore},[[updated]]={:now}
		WHERE [[id]]={:jobId} AND [[status]]='queued'
	`).Bind(dbx.Params{
		"jobId": jobID, "reference": reference, "now": now, "notBefore": now + retryRest(job.Attempt).Milliseconds(),
	}).Execute()
	return true, err
}

// moveHeldJobOn takes the step a job that holds pages takes once its
// attempts are spent: one going forward turns back, one going back gives up
// where it stands and lets its pages go, and a move with only its landing
// left ends without it. False for one that never stops part way
// (undo_retry.go), which its administrators are told of (undo_holds.go).
func moveHeldJobOn(app core.App, job storedJob, reference string, defect error) (bool, error) {
	switch job.Kind {
	case blockMoveJobKind:
		move, err := loadBlockMoveJobByID(app, job.ID, "")
		if err != nil {
			return false, err
		}
		if move.Phase == blockMovePhaseCompleted {
			return true, endBlockMoveLanding(app, move, reference, errorCodeBlockMoveUnavailable, defect)
		}
		if move.Phase != blockMovePhaseRollingBack {
			return true, turnBlockMoveBack(app, move, errorCodeBlockMoveUnavailable, reference)
		}
		if away, err := blockMoveDatabasePartsAway(app, move); err != nil {
			return false, err
		} else if away {
			noteBlockMoveUndoHeld(app, move, reference)
			return false, nil
		}
		return true, giveUpBlockMoveRollback(app, job.ID, reference, errorCodeBlockMoveUnavailable, defect)
	case pageDuplicationJobKind:
		duplication, err := loadPageDuplicationJobByID(app, job.ID, "")
		if err != nil {
			return false, err
		}
		if duplication.Phase != pageDuplicationPhaseCleaning {
			return true, turnPageDuplicationToCleanup(app, duplication, errorCodePageDuplicationUnavailable, reference)
		}
		return true, giveUpPageDuplicationCleanup(app, job.ID, reference, errorCodePageDuplicationUnavailable, defect)
	case pageWorkspaceMoveJobKind:
		move, err := loadPageWorkspaceMove(app, job.ID)
		if err != nil {
			return false, err
		}
		if move.Phase == pageWorkspaceMovePhaseMoving {
			return true, turnPageWorkspaceMoveBack(app, move, errorCodePageWorkspaceMoveUnavailable, reference)
		}
		notePageWorkspaceMoveUndoHeld(app, move, reference)
		return false, nil
	case wikiMutationJobKind:
		change, err := loadWikiMutationByID(app, job.ID, "")
		if err != nil {
			return false, err
		}
		if change.Phase != wikiMutationPhaseCleaning {
			return true, turnWikiMutationToCleaning(app, job.ID, errorCodeWikiConflict, reference)
		}
		return true, giveUpWikiCleaning(app, job.ID, reference, defect)
	}
	return false, nil
}

// takeUpHeldJobs queues again each job that failed with its phase still
// under way, its pages held by nothing that would ever end: it goes on from
// where it stands, or back.
func (r *durableJobRunner) takeUpHeldJobs() error {
	for kind, table := range pageHoldingJobs {
		jobs := []string{}
		if err := r.app.DB().NewQuery(`
			SELECT [[job]].[[id]] FROM {{` + table + `}} [[held]]
			JOIN {{leafen_jobs}} [[job]] ON [[job]].[[id]]=[[held]].[[job_id]]
			WHERE [[held]].[[phase]] NOT IN ('completed','failed') AND [[job]].[[status]]='failed' AND [[job]].[[kind]]={:kind}
		`).Bind(dbx.Params{"kind": kind}).Column(&jobs); err != nil {
			return err
		}
		for _, jobID := range jobs {
			if _, err := r.app.DB().NewQuery(`
				UPDATE {{leafen_jobs}} SET [[status]]='queued',[[attempt]]=0,[[not_before]]={:now},[[updated]]={:now}
				WHERE [[id]]={:jobId} AND [[status]]='failed'
			`).Bind(dbx.Params{"jobId": jobID, "now": r.clock.now().UnixMilli()}).Execute(); err != nil {
				return err
			}
			r.app.Logger().Warn("a failed job still held its pages and goes on", "jobId", jobID, "kind", kind)
		}
	}
	return nil
}
