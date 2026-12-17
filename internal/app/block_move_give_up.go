package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// giveUpBlockMoveRollback ends a move or copy whose way back would not finish
// (undo_retry.go): it fails where it stands, under the reference of its last
// failure. Each block it took back stays back and each other one stays where
// the move put it, on one page or the other — one whose parent went back
// standing last on its page (keepGivenUpBlockMoveInSight) — and both pages
// are let go: held, they stayed closed to everyone for as long as the server
// ran. Their histories keep them as they are, when that can be written, and
// where its blocks ended is kept and said (block_move_left_split.go).
func giveUpBlockMoveRollback(app core.App, jobID, reference, code string, applyErr error) error {
	logDurableJobDiagnostic(app, code, reference, jobID, "block-move.rollback", "give-up", applyErr)
	// dropped write: a hold's note only (undo_holds.go); one left is never listed, its move ended
	_ = forgetUndoHeld(app, jobID)
	if err := guardedError(app, "block move give-up", func() error {
		return app.RunInTransaction(func(txApp core.App) error {
			job, err := givingUpBlockMove(txApp, jobID)
			if err != nil || job == nil {
				return err
			}
			return keepGivenUpBlockMoveInSight(txApp, *job)
		})
	}); err != nil {
		logDurableJobDiagnostic(app, code, reference, jobID, "block-move.rollback", "give-up-in-sight", err)
	}
	if err := guardedError(app, "block move give-up", func() error {
		return app.RunInTransaction(func(txApp core.App) error {
			job, err := givingUpBlockMove(txApp, jobID)
			if err != nil || job == nil {
				return err
			}
			return recordBlockMoveHistory(txApp, *job)
		})
	}); err != nil {
		logDurableJobDiagnostic(app, code, reference, jobID, "block-move.rollback", "give-up-history", err)
	}
	// It ends as any failed move ends, what follows a failure started; should
	// that not go through, it ends alone, so its pages are let go whatever.
	err := guardedError(app, "block move give-up", func() error {
		return app.RunInTransaction(func(txApp core.App) error {
			job, err := givingUpBlockMove(txApp, jobID)
			if err != nil || job == nil {
				return err
			}
			if err := noteBlockMoveGivenUp(txApp, jobID, reference); err != nil {
				return err
			}
			if err := keepBlockMoveLeftSplit(txApp, *job); err != nil {
				return err
			}
			return failBlockMove(txApp, *job)
		})
	})
	if err == nil || sqliteOperationalErrorClass(err) != sqliteOperationalNone {
		return err
	}
	logDurableJobDiagnostic(app, code, reference, jobID, "block-move.rollback", "give-up-end", err)
	var ended *storedBlockMoveJob
	if err := app.RunInTransaction(func(txApp core.App) error {
		job, err := givingUpBlockMove(txApp, jobID)
		if err != nil || job == nil {
			return err
		}
		if err := noteBlockMoveGivenUp(txApp, jobID, reference); err != nil {
			return err
		}
		ended = job
		return endBlockMoveFailedAlone(txApp, *job)
	}); err != nil || ended == nil {
		return err
	}
	// Where its blocks ended is said all the same, when that can be written.
	if err := guardedError(app, "block move give-up", func() error {
		return app.RunInTransaction(func(txApp core.App) error { return keepBlockMoveLeftSplit(txApp, *ended) })
	}); err != nil {
		logDurableJobDiagnostic(app, code, reference, jobID, "block-move.rollback", "give-up-split", err)
	}
	return nil
}

// blockMoveDatabasePartsAway says a move going back still has parts of a
// database it moved — its data source, views, properties or rows — on the
// page it went to. It doesn't stop then: let go, a database would be left
// split between the two pages, so it holds them and goes on going back at
// the longest rest, as a workspace move does (schedulePageWorkspaceMoveFailure).
// A copy's databases are its own and only go unseen.
func blockMoveDatabasePartsAway(app core.App, job storedBlockMoveJob) (bool, error) {
	if job.Operation == blockMoveOperationCopy {
		return false, nil
	}
	var away int
	err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_block_move_database_items}} WHERE [[job_id]]={:jobId} AND [[moved]]=1)
	`).Bind(dbx.Params{"jobId": job.ID}).Row(&away)
	return away != 0, err
}

// givingUpBlockMove is the move still going back, nil once it is not.
func givingUpBlockMove(app core.App, jobID string) (*storedBlockMoveJob, error) {
	job, err := loadBlockMoveJobByID(app, jobID, "")
	if errors.Is(err, sql.ErrNoRows) ||
		(err == nil && (job.Status != durableJobStatusQueued || job.Phase != blockMovePhaseRollingBack)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func noteBlockMoveGivenUp(app core.App, jobID, reference string) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[attempt]]=[[attempt]]+1,[[diagnostic_reference]]={:reference}
		WHERE [[id]]={:jobId} AND [[status]]='queued'
	`).Bind(dbx.Params{"jobId": jobID, "reference": reference}).Execute()
	return err
}

// endBlockMoveFailedAlone fails a move with nothing started after it.
func endBlockMoveFailedAlone(app core.App, job storedBlockMoveJob) error {
	now := time.Now().UTC().UnixMilli()
	errorCode := job.ErrorCode
	if errorCode == "" {
		errorCode = errorCodeBlockMoveUnavailable
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_block_move_jobs}}
		SET [[phase]]='failed',[[moved_count]]=` + blockMoveStillThereSQL + `,[[error_code]]={:errorCode},
			[[revision]]=[[revision]]+1,[[updated_at]]={:updatedAt},[[completed_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[phase]]='rolling_back'
	`).Bind(dbx.Params{"errorCode": errorCode, "updatedAt": now, "jobId": job.ID}).Execute(); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[status]]='failed',[[error_code]]={:errorCode},[[updated]]={:updatedAt},
			[[chunk_count]]=[[chunk_count]]+1
		WHERE [[id]]={:jobId} AND [[status]]='queued'
	`).Bind(dbx.Params{"errorCode": errorCode, "updatedAt": now, "jobId": job.ID}).Execute()
	return err
}
