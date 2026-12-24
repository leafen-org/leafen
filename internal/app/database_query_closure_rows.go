package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A row whose computed values take the durable dependency path
// (databaseQueryRequiresDurableDependencies) went through it a step a turn,
// the job's state saved at each: its dependencies admitted, each rollup
// reduced, its result stored, its dependencies cleared — some thirty
// statements a row in five or more turns (2026-11-12: an agent's read of 300
// invoices, each showing its contract's status, a formula over rollups of
// them, ran 11,000 statements; 40 contracts with ten rollups and eight
// formulas, 3,000). When the rows the window starts with that take it read
// no more related rows, through every remove, than a row read on its own
// does at once (database_row_dependency_closure.go), they are worked out in
// one turn from those rows, by the same resolver a row read on its own
// computes with. Past that bound a request reads them outside the write
// connection (database_query_off_lane.go); a job advanced in a transaction of
// its caller's, and a row whose rollups read more rows of theirs than are
// read at once there, take the durable path.

// advanceDatabaseQueryClosureRows works out the run of rows at the start of
// sourceRows that take the durable path, up to a turn's rows, from the
// related rows they read loaded at once, and stores them as the turn's, or
// stores those the request worked out ahead; false when those related rows
// are too many, the job left as it was — pending still, where the request
// reads them outside the write connection.
func advanceDatabaseQueryClosureRows(
	app core.App,
	job storedDatabaseQueryJob,
	cursor databaseQueryCursorState,
	input databaseQueryRequest,
	sourceRows []storedDatabaseQueryRow,
	walk databaseQueryWalk,
	shapes map[string]databaseQueryRelationShape,
	context databaseQueryContext,
	plan databaseQueryPlan,
) (databaseQueryResponse, int, bool, error) {
	if ahead := context.OffLane.workedOutFor(job); ahead != nil && len(ahead.rows) > 0 {
		return storeDatabaseQueryClosureRows(app, job, cursor, input, ahead.databaseQueryRowsWorkedOut, ahead.window, ahead.walk)
	}
	limit := databaseQuerySourceRowsPerTurn
	formulas := 0
	for _, property := range context.Properties {
		if property.Type == graphValueTypeFormula {
			formulas++
		}
	}
	if formulas > 0 {
		limit = max(1, databaseQueryFormulaEvaluationsPerTurn/formulas)
	}
	run := 0
	for run < len(sourceRows) && run < limit &&
		databaseQueryRequiresDurableDependencies(shapes[sourceRows[run].ID], context) {
		run++
	}
	if run == 0 {
		return databaseQueryResponse{}, 0, false, nil
	}
	rows, err := loadDatabaseQueryRowsToWorkOut(app, job, sourceRows[:run])
	if err != nil {
		return databaseQueryResponse{}, 0, false, err
	}
	worked, within, err := workOutDatabaseQueryRows(app, job, rows, context, plan, databaseRowDependencyClosureRows)
	if err != nil {
		return databaseQueryResponse{}, 0, false, err
	}
	if !within && context.OffLane.ask(job) {
		response, status, err := pendingDatabaseQueryResponse(job, cursor)
		return response, status, true, err
	}
	if !within && context.OffLane.missed() {
		if rows, err = loadDatabaseQueryRowsToWorkOut(app, job, sourceRows); err == nil {
			worked, err = workOutDatabaseQueryRun(app, job, rows, context, plan)
		}
	}
	if err != nil || len(worked.rows) == 0 {
		return databaseQueryResponse{}, 0, false, err
	}
	return storeDatabaseQueryClosureRows(app, job, cursor, input, worked, len(sourceRows), walk)
}

// storeDatabaseQueryClosureRows stores worked as the turn's rows, of the
// window rows the turn walked to walk.
func storeDatabaseQueryClosureRows(
	app core.App, job storedDatabaseQueryJob, cursor databaseQueryCursorState, input databaseQueryRequest,
	worked databaseQueryRowsWorkedOut, window int, walk databaseQueryWalk,
) (databaseQueryResponse, int, bool, error) {
	finished := len(worked.rows) == window
	if !finished {
		walk = databaseQueryWalk{}
	}
	complete := finished && walk.end
	job, err := storeDatabaseQueryTurn(app, job, worked.rows, worked.evaluated, complete, walk)
	if err != nil {
		return databaseQueryResponse{}, 0, false, err
	}
	if !complete {
		response, status, err := pendingDatabaseQueryResponse(job, cursor)
		return response, status, true, err
	}
	response, status, err := readyDatabaseQueryResponse(app, job, cursor, input)
	return response, status, true, err
}
