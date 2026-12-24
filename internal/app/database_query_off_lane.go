package app

import (
	"context"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A query's job advances on the database's one write connection, which every
// person's change waits for. A row related to more rows than a turn reads
// there (databaseRowDependencyClosureRows) had them all read and its values
// worked out in one step of it: a rollup over 25,000 related pages held the
// connection 1.5 to 1.9 s on a NAS-class server, and another person's edit
// waited that long. A request now ends its turn before such a row, reads and
// works it and the rows after it out in a read snapshot, which holds up no
// one, and stores them in its next turn.
//
// What was worked out is stored only on the source as it was read: the
// snapshot works out for the job at the revision it reads the source, its
// related pages and what the person may open there by, and the turn that
// stores it checks the job is at that revision still
// (advanceDatabaseQueryJobTurn, databaseQueryJobRevision) and the rows
// hidden from the person the same (loadDatabaseQueryScope). A change in
// between makes the job anew; after databaseQueryOffLaneMisses of those the
// turn works the rows out itself on the write connection, where no change
// comes in between, and stores them with the job it began: a source of a
// turn's rows written to all the time is answered all the same.

// databaseQueryOffLaneMisses is how many times what a request worked out
// ahead may come to nothing before a turn works rows out itself.
const databaseQueryOffLaneMisses = 2

// databaseQueryRowsAhead are rows of a pending job worked out outside the
// write connection: the run at the start of its next window, or the row its
// durable path has reduced the rollups of. None of a window's is one whose
// first row has rollups to be reduced turn by turn (workOutDatabaseQueryRun).
type databaseQueryRowsAhead struct {
	// The job as it stood: its rows and what the person may read of them at
	// revision, gone through to sourceID, reducing durableID or no row.
	jobID     string
	revision  int
	sourceID  string
	durableID string
	databaseQueryRowsWorkedOut
	// window and walk are the rows the run was taken from (loadDatabaseQuerySourceWindow).
	window int
	walk   databaseQueryWalk
	taken  bool
}

// databaseQueryOffLane is a request's reading for its query's job outside
// the write connection; nil, a job advanced in its caller's transaction, has
// none.
type databaseQueryOffLane struct {
	asked  bool
	stored bool
	misses int
	ahead  *databaseQueryRowsAhead
}

// workedOutFor is what was worked out ahead for the job as it stands, nil
// for none.
func (lane *databaseQueryOffLane) workedOutFor(job storedDatabaseQueryJob) *databaseQueryRowsAhead {
	if lane == nil || lane.ahead == nil {
		return nil
	}
	ahead := lane.ahead
	if ahead.jobID != job.ID || ahead.revision != job.SourceRevision || ahead.sourceID != job.SourceID ||
		ahead.durableID != job.DependencySourceID {
		return nil
	}
	ahead.taken, lane.stored = true, true
	return ahead
}

// ask has the request work the job's next rows out before its next turn;
// false when the turn is to go on with them itself: turn by turn when they
// were read and are to be, or at once when what was read ahead came to
// nothing too often (missed).
func (lane *databaseQueryOffLane) ask(job storedDatabaseQueryJob) bool {
	if lane == nil || lane.workedOutFor(job) != nil {
		return false
	}
	lane.miss()
	if lane.missed() {
		return false
	}
	lane.asked = true
	return true
}

// miss counts rows worked out ahead that no turn took.
func (lane *databaseQueryOffLane) miss() {
	if lane.ahead != nil && !lane.ahead.taken {
		lane.misses++
	}
	lane.ahead = nil
}

func (lane *databaseQueryOffLane) missed() bool {
	return lane != nil && lane.misses >= databaseQueryOffLaneMisses
}

func (lane *databaseQueryOffLane) isAsked() bool { return lane != nil && lane.asked }

// asksFirst reports a request asked for rows that has stored none it read
// yet: it goes on past its budget for those, so that every request of a job
// gets further.
func (lane *databaseQueryOffLane) asksFirst() bool { return lane.asked && !lane.stored }

// read works out what the last turn asked for, for the job cursor names.
// Nothing is worked out for a job a change has made stale: the next turn
// finds it so.
func (lane *databaseQueryOffLane) read(
	ctx context.Context, app core.App, principalID, pageID string,
	canonical databaseQueryRequest, cursor, queryHash string, mentions databaseQueryMentions,
) error {
	lane.miss()
	lane.asked = false
	// Its turn to run is waited for before a snapshot's connection is taken.
	select {
	case databaseQueryRunSlots() <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-databaseQueryRunSlots() }()
	err := runReadSnapshot(ctx, app, func(readApp core.App) error {
		var err error
		lane.ahead, err = workOutDatabaseQueryRowsAhead(readApp, principalID, pageID, canonical, cursor, queryHash, mentions)
		return err
	})
	if isDatabaseQueryCursorInvalid(err) {
		lane.misses++
		return nil
	}
	return err
}

func isDatabaseQueryCursorInvalid(err error) bool {
	return err != nil && err.Error() == errorCodeDatabaseQueryCursorInvalid
}

// workOutDatabaseQueryRowsAhead works out the rows a pending job stopped
// before, in the read snapshot app reads.
func workOutDatabaseQueryRowsAhead(
	app core.App, principalID, pageID string,
	canonical databaseQueryRequest, rawCursor, queryHash string, mentions databaseQueryMentions,
) (*databaseQueryRowsAhead, error) {
	scope, err := loadDatabaseQueryScope(app, principalID, pageID, canonical, queryHash, mentions.inWeekOf(app, principalID))
	if err != nil {
		return nil, err
	}
	cursor, err := decodeDatabaseQueryCursor(rawCursor)
	if err != nil || cursor.PrincipalID != principalID || cursor.PageID != pageID || cursor.QueryHash != scope.queryHash {
		return nil, errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	job, err := loadDatabaseQueryJob(app, cursor)
	if err != nil {
		return nil, err
	}
	job.hiddenRows, job.mentions = scope.hiddenRows, scope.mentions
	revision, err := databaseQueryJobRevision(app, job)
	if err != nil {
		return nil, err
	}
	if revision != job.SourceRevision || job.State != databaseQueryStatePending {
		return nil, errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	queryContext, err := loadDatabaseQueryContext(app, job)
	if err != nil {
		return nil, err
	}
	if err := queryContext.People.showEmailsTo(app, principalID, job.WorkspaceID); err != nil {
		return nil, err
	}
	plan, err := compileDatabaseQueryPlan(databaseQueryJobPlanInput(job, canonical), queryContext)
	if err != nil {
		return nil, err
	}
	ahead := &databaseQueryRowsAhead{
		jobID: job.ID, revision: revision, sourceID: job.SourceID, durableID: job.DependencySourceID,
	}
	if job.DependencySourceID != "" {
		row, err := loadPendingDatabaseQuerySourceRow(app, job)
		if err != nil {
			return nil, err
		}
		state, err := decodeDatabaseQueryDependencyEvaluation(job.DependencyEvaluationJSON)
		if err != nil {
			return nil, err
		}
		ahead.databaseQueryRowsWorkedOut, _, err = workOutDatabaseQueryDurableRow(
			app, job, row, queryContext, plan, state, databaseRowDependencyEveryRow,
		)
		return ahead, err
	}
	headers, walk, err := loadDatabaseQuerySourceWindow(
		app, job, canonical, planDatabaseQueryPrefilter(plan, queryContext, principalID, pageID),
	)
	if err != nil || len(headers) == 0 {
		return ahead, err
	}
	rows, err := loadDatabaseQueryRowsToWorkOut(app, job, headers)
	if err != nil {
		return nil, err
	}
	ahead.window, ahead.walk = len(headers), walk
	ahead.databaseQueryRowsWorkedOut, err = workOutDatabaseQueryRun(app, job, rows, queryContext, plan)
	return ahead, err
}

// finishDatabaseQueryDurableRow evaluates a row whose rollups that are
// reduced turn by turn are: its formulas read the related pages, and through
// them the rows their computed values read, every one of them however many
// (database_row_dependency_closure.go), and the other rollups with them
// (database_query_reduced_rollups.go) — outside the write connection when
// they are more than a turn reads there.
func finishDatabaseQueryDurableRow(
	app core.App,
	job storedDatabaseQueryJob,
	row storedDatabaseQueryRow,
	context databaseQueryContext,
	plan databaseQueryPlan,
	state databaseQueryDependencyEvaluationState,
) (storedDatabaseQueryJob, *databaseQueryEvaluatedRow, error) {
	if ahead := context.OffLane.workedOutFor(job); ahead != nil && len(ahead.rows) > 0 {
		return job, ahead.kept(), nil
	}
	worked, within, err := workOutDatabaseQueryDurableRow(app, job, row, context, plan, state, databaseRowDependencyClosureRows)
	if err == nil && !within {
		if context.OffLane.ask(job) {
			return persistDatabaseQueryEvaluationState(app, job, state, nil)
		}
		worked, _, err = workOutDatabaseQueryDurableRow(app, job, row, context, plan, state, databaseRowDependencyEveryRow)
	}
	if err != nil {
		return job, nil, err
	}
	return job, worked.kept(), nil
}

// kept is the one row worked out as the query keeps it, empty when its
// conditions leave it out.
func (worked databaseQueryRowsWorkedOut) kept() *databaseQueryEvaluatedRow {
	if len(worked.evaluated) == 0 {
		return &databaseQueryEvaluatedRow{}
	}
	return &worked.evaluated[0]
}

// workOutDatabaseQueryDurableRow evaluates row with the rollups state has
// reduced, false when the related rows the rest reads are more than most.
func workOutDatabaseQueryDurableRow(
	app core.App,
	job storedDatabaseQueryJob,
	row storedDatabaseQueryRow,
	context databaseQueryContext,
	plan databaseQueryPlan,
	state databaseQueryDependencyEvaluationState,
	most int,
) (databaseQueryRowsWorkedOut, bool, error) {
	rows, err := loadDatabaseQueryRowsToWorkOut(app, job, []storedDatabaseQueryRow{row})
	if err != nil {
		return databaseQueryRowsWorkedOut{}, false, err
	}
	related, within, err := loadDatabaseRowsDependencyClosureWithin(
		app, job.ContentOwnerID, job.PageID, rows, context, state.Results, most,
	)
	if err != nil || !within {
		return databaseQueryRowsWorkedOut{}, false, err
	}
	evaluated, accepted, err := evaluateDatabaseQueryRow(
		rows[0], related, state.Results, context, plan, job.PrincipalID, job.PageID,
	)
	worked := databaseQueryRowsWorkedOut{rows: rows}
	if accepted {
		worked.evaluated = []databaseQueryEvaluatedRow{evaluated}
	}
	return worked, err == nil, err
}
