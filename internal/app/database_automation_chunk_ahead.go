package app

import (
	"context"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

func (r *durableJobRunner) applyDatabaseAutomationEventChunk(ctx context.Context, job storedJob) error {
	if r.ygo == nil {
		return errDatabaseAutomationUnavailable
	}
	// What of it is about a database on another page by now goes on there (database_automation_run_page.go).
	if err := followMovedAutomationRun(r.app, job.ID); err != nil {
		return err
	}
	var graphChange *databaseAutomationGraphChange
	// The related rows its views and formulas read whole are read outside
	// the write connection first, and the chunk run again with them
	// (database_row_closure_ahead.go). A chunk rolled back for them, or
	// that ended before them, goes on with them read.
	ahead := newDatabaseClosureAhead()
	apply := func() error {
		return r.ygo.mutateRoomDocumentContext(
			withDatabaseClosureAhead(ctx, ahead),
			job.PageID,
			func(_ context.Context, txApp core.App, doc *crdt.Doc) (bool, error) {
				graphChange = &databaseAutomationGraphChange{}
				return evaluateDatabaseAutomationJobChunk(txApp, doc, job.ID, graphChange)
			},
			// What the automations changed reaches the page's open readers as a
			// person's change does (2026-10-30: it showed only on reload), saying
			// what it changed so they read that alone.
			func(_ context.Context, txApp core.App, update, _ []byte) error {
				return recordDatabaseAutomationGraphChange(txApp, job.Owner, job.PageID,
					"database-automation:"+job.ID+":"+newDiagnosticReference(), update, graphChange)
			},
		)
	}
	err := apply()
	for ahead.asked() && ctx.Err() == nil {
		// A chunk that ended before an automation stopping for them, once
		// an earlier one wrote, goes on with it now: the job's automations
		// keep their order, other jobs' coming after.
		if err == nil {
			ahead.goesOn()
		}
		if err = ahead.read(ctx, r.app); err != nil {
			break
		}
		// People's edits first (write_lane.go).
		yieldToPeople(ctx)
		err = apply()
	}
	if err == nil {
		r.notify()
	}
	return err
}

// evaluateDatabaseAutomationCandidateAhead evaluates a candidate while its
// chunk may stop for the related rows it reads whole, which are read outside
// the write connection (database_row_closure_ahead.go). A candidate that
// stopped for them wrote nothing (writing, and the check before it pauses
// its automation): when an earlier automation of the chunk wrote rows, the
// chunk ends before it, stop, and it begins the next chunk; otherwise the
// chunk is rolled back to read them.
func evaluateDatabaseAutomationCandidateAhead(
	app core.App, doc *crdt.Doc, state *databaseAutomationEvaluationState,
	candidate databaseAutomationEvaluationCandidate,
) (bool, bool, error) {
	ahead := databaseClosureAheadOf(app)
	closing := ahead.opening()
	applied, err := evaluateDatabaseAutomationCandidate(app, doc, state, candidate)
	closing()
	switch {
	case !ahead.asked():
		return applied, false, err
	case errors.Is(err, errDatabaseClosureAhead) && ahead.written:
		return false, true, nil
	}
	return false, false, errDatabaseClosureAhead
}
