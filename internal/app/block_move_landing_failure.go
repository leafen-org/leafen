package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move whose blocks are all there has only to land: to make the change it
// lands with, or put its blocks in as a database's rows (arriveBlockMove),
// and to end. A landing that fails is tried again as often as a move's
// windows are, counted anew, and never takes the blocks back, which stand
// where they were asked to: the move is then done without it, as one whose
// page refuses the change is, and its pages are let go. Sent back instead, as
// a move still going, it had no way back to take and began its tries anew for
// as long as the server ran, its pages closed to everyone. A move into a
// database's rows, whose blocks haven't left their page, fails, the pages
// made there of those not in yet turned back into what they were.

// settleBlockMoveLandingFailure settles a failed try of a move's landing.
func settleBlockMoveLandingFailure(
	app core.App, job storedJob, move storedBlockMoveJob, reference, code string, applyErr error, now int64,
) error {
	if job.Attempt+1 >= job.MaxAttempts {
		return endBlockMoveLanding(app, move, reference, code, applyErr)
	}
	err := rescheduleBlockMoveFailure(app, job.ID, reference, now, retryRest(job.Attempt))
	if err == nil {
		logDurableJobDiagnostic(app, code, reference, job.ID, "block-move.land", "retry-scheduled", applyErr)
	}
	return err
}

// endBlockMoveLanding ends a move whose landing failed each time. It ends as
// any move does, what follows a move started; should that not go through, it
// ends alone, so its pages are let go whatever.
func endBlockMoveLanding(app core.App, move storedBlockMoveJob, reference, code string, applyErr error) error {
	logDurableJobDiagnostic(app, code, reference, move.ID, "block-move.land", "give-up", applyErr)
	// dropped read: unread, it is no move into rows that this ends, whose landing is done without
	if placement, err := loadBlockMovePlacement(app, move.ID); err == nil && placement.Rows != nil {
		if err := turnBlockMoveRowsLeftBack(app, move, placement); err != nil {
			logDurableJobDiagnostic(app, code, reference, move.ID, "block-move.land", "give-up-rows", err)
		}
		return turnBlockMoveBack(app, move, code, reference)
	}
	ends := func(end func(core.App, storedBlockMoveJob) error) func() error {
		return func() error {
			return app.RunInTransaction(func(txApp core.App) error {
				job, err := loadBlockMoveJobByID(txApp, move.ID, "")
				if errors.Is(err, sql.ErrNoRows) ||
					(err == nil && (job.Status != durableJobStatusQueued || job.Phase != blockMovePhaseCompleted)) {
					return nil
				}
				if err != nil {
					return err
				}
				if err := noteBlockMoveGivenUp(txApp, job.ID, reference); err != nil {
					return err
				}
				return end(txApp, job)
			})
		}
	}
	err := guardedError(app, "block move landing", ends(finishBlockMoveJob))
	if err == nil || storePassing(err) {
		return err
	}
	logDurableJobDiagnostic(app, code, reference, move.ID, "block-move.land", "give-up-end", err)
	return ends(endBlockMoveDoneAlone)()
}

// turnBlockMoveRowsLeftBack turns the blocks a move into a database's rows
// hasn't put in back into what they were.
func turnBlockMoveRowsLeftBack(app core.App, move storedBlockMoveJob, placement blockMovePlacement) error {
	persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok || placement.Rows.Back || placement.Arrived {
		return nil
	}
	var left error
	for _, row := range placement.Rows.Blocks[min(placement.RowsDone, len(placement.Rows.Blocks)):] {
		left = errors.Join(left, guardedError(app, "block move landing", func() error {
			return persistence.turnBlockMoveRowBack(persistence.shutdownContext, move, row)
		}))
	}
	return left
}

// beginBlockMoveLanding has a move's next turn land it, its tries counted
// anew.
func beginBlockMoveLanding(app core.App, job storedBlockMoveJob) error {
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[attempt]]=0 WHERE [[id]]={:jobId} AND [[attempt]]>0`).
		Bind(dbx.Params{"jobId": job.ID}).Execute(); err != nil {
		return err
	}
	return rescheduleBlockMove(app, job)
}

// endBlockMoveDoneAlone answers a move done with nothing started after it.
func endBlockMoveDoneAlone(app core.App, job storedBlockMoveJob) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[status]]='completed',[[processed_items]]={:processed},[[total_items]]={:processed},
			[[updated]]={:updatedAt},[[chunk_count]]=[[chunk_count]]+1
		WHERE [[id]]={:jobId} AND [[status]]='queued'
	`).Bind(dbx.Params{
		"processed": job.DiscoveredCount, "updatedAt": time.Now().UTC().UnixMilli(), "jobId": job.ID,
	}).Execute()
	return err
}
