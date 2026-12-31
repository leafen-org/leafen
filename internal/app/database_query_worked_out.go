package app

import (
	"net/http"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseQueryAnswerTime is how long one answer of a query in the source's
// order goes on working its rows out. It ended after the formulas a turn of a
// job evaluates, however soon that was: a table of twenty formulas gave five
// rows an answer, each answer reading the source anew, and an app 50 ms away
// had the first hundred rows after twenty of them (1.3 s; now one answer,
// 0.08 s). The rows are read in a snapshot, which no one's change waits for,
// and formulas slow enough to take this long end the answer early.
const databaseQueryAnswerTime = 200 * time.Millisecond

// workOutDatabaseQueryDirectRows works out a page's rows of a query answered
// in the source's order: those walked, from the first, as many as its time
// and a page's bytes let it, and those of them the query keeps. None is
// walked when the query takes its job (workOutDatabaseQueryRunNow).
func workOutDatabaseQueryDirectRows(
	app core.App, job storedDatabaseQueryJob, rows []storedDatabaseQueryRow, context databaseQueryContext, plan databaseQueryPlan,
) ([]storedDatabaseQueryRow, []databaseQueryEvaluatedRow, error) {
	if databaseQueryComputes(context) {
		shapes, err := loadDatabaseQueryRelationShapes(
			app, job.ContentOwnerID, job.PageID, databaseQueryRowIDs(rows), databaseQueryNestedRelationIDs(context),
		)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			if databaseQueryRequiresDurableDependencies(shapes[row.ID], context) {
				worked, err := workOutDatabaseQueryRunNow(app, job, rows, context, plan)
				return worked.rows, worked.evaluated, err
			}
		}
	}
	if err := hydrateDatabaseQueryRows(app, job.ContentOwnerID, job.PageID, rows); err != nil {
		return nil, nil, err
	}
	context.Stop = databaseQueryStop{
		at: time.Now().Add(databaseQueryAnswerTime), least: databaseQueryTurnRows(context), bytes: databaseQueryResultPageBytes,
	}
	walked, kept, err := workOutDatabaseQueryWindow(app, job, rows, context, plan)
	return rows[:walked], kept, err
}

// workOutDatabaseQueryWindow works out rows whose values are read, from the
// first, up to where the context has them stop: how many it walked, and
// those the query keeps. The rows they relate to are read first for those a
// turn works out however long they take, then for as many as the time left is
// enough for (databaseQueryStop.next).
func workOutDatabaseQueryWindow(
	app core.App, job storedDatabaseQueryJob, rows []storedDatabaseQueryRow, context databaseQueryContext, plan databaseQueryPlan,
) (int, []databaseQueryEvaluatedRow, error) {
	started, walked, kept := time.Now(), 0, make([]databaseQueryEvaluatedRow, 0, len(rows))
	run := len(rows)
	if databaseQueryReadsRelated(context) {
		run = databaseQueryTurnRows(context)
	}
	for walked < len(rows) && run > 0 {
		count, evaluated, err := workOutDatabaseQueryWindowRun(app, job, rows[walked:min(len(rows), walked+run)], context, plan)
		if err != nil {
			return 0, nil, err
		}
		walked, kept = walked+count, append(kept, evaluated...)
		context.Stop = context.Stop.after(count, evaluated)
		run = context.Stop.next(walked, started)
	}
	return walked, kept, nil
}

// workOutDatabaseQueryWindowRun works out the rows, from the first, whose
// related rows are read together: how many it walked, one at least, and those
// the query keeps.
func workOutDatabaseQueryWindowRun(
	app core.App, job storedDatabaseQueryJob, rows []storedDatabaseQueryRow, context databaseQueryContext, plan databaseQueryPlan,
) (int, []databaseQueryEvaluatedRow, error) {
	bounded, dependencyIDs, err := boundedDatabaseQueryWindowRows(rows, context)
	if err != nil {
		return 0, nil, err
	}
	dependencyIDs = context.visibleRowIDs(dependencyIDs)
	dependencyValues, err := loadDatabaseQueryValues(app, job.ContentOwnerID, context.readablePages(job.PageID), dependencyIDs)
	if err != nil {
		return 0, nil, err
	}
	dependencyRows, err := databaseQueryDependencyRows(
		app, job.ContentOwnerID, context.readablePages(job.PageID), dependencyIDs, dependencyValues,
	)
	if err != nil {
		return 0, nil, err
	}
	context.warmMentions(databaseQueryWindowCells(bounded, dependencyValues))
	evaluated, count, err := evaluateDatabaseQueryRows(bounded, dependencyRows, context, plan, job.PrincipalID, job.PageID)
	return count, evaluated, err
}

// workOutDatabaseQueryRunNow is workOutDatabaseQueryRun in the read snapshot
// a query is answered in. Rows reading no more related rows than a turn of
// its job reads (databaseRowDependencyClosureRows) are worked out at once;
// others as one of the runs that go at a time, and none when those are
// going: waiting would hold the snapshot's connection, and the query's job
// waits its turn without one (databaseQueryOffLane.read).
func workOutDatabaseQueryRunNow(
	app core.App, job storedDatabaseQueryJob, headers []storedDatabaseQueryRow, context databaseQueryContext, plan databaseQueryPlan,
) (databaseQueryRowsWorkedOut, error) {
	rows, err := loadDatabaseQueryRowsToWorkOut(app, job, headers)
	if err != nil {
		return databaseQueryRowsWorkedOut{}, err
	}
	worked, within, err := workOutDatabaseQueryRows(app, job, rows, context, plan, databaseRowDependencyClosureRows)
	if err != nil || within {
		return worked, err
	}
	select {
	case databaseQueryRunSlots() <- struct{}{}:
	default:
		return databaseQueryRowsWorkedOut{}, nil
	}
	defer func() { <-databaseQueryRunSlots() }()
	return workOutDatabaseQueryRun(app, job, rows, context, plan)
}

// answerDatabaseQueryWorkedOut answers a sorted query, one with a search or
// one whose conditions its rows' values decide, on a source with formulas or
// rollups: its rows worked out whole in the read snapshot, writing nothing.
// A job of its rows wrote each turn's on the write connection, and one whose
// source was changed between two turns was refused and begun again. False
// when the query takes its job: it only counts, it reads more rows than a
// turn does or than its answer holds, which the job's results page through,
// or its rows read more related rows than are read at once.
func answerDatabaseQueryWorkedOut(
	app core.App, scope databaseQueryScope, job storedDatabaseQueryJob, input databaseQueryRequest,
	context databaseQueryContext, plan databaseQueryPlan, prefilter databaseQueryPrefilter,
) (databaseQueryTurn, bool, error) {
	if input.CountOnly {
		return databaseQueryTurn{}, false, nil
	}
	headers, walk, err := loadDatabaseQuerySourceWindow(app, job, input, prefilter)
	if err != nil || !walk.end || len(headers) > input.Limit {
		return databaseQueryTurn{}, false, err
	}
	worked := databaseQueryRowsWorkedOut{}
	if len(headers) > 0 {
		worked, err = workOutDatabaseQueryRunNow(app, job, headers, context, plan)
		if err != nil || len(worked.rows) < len(headers) {
			return databaseQueryTurn{}, false, err
		}
	}
	// In the order a finished job's results are read: by sort key, then by row.
	sort.Slice(worked.evaluated, func(left, right int) bool {
		a, b := worked.evaluated[left], worked.evaluated[right]
		return a.SortKey < b.SortKey || a.SortKey == b.SortKey && a.Row.ID < b.Row.ID
	})
	total, held := len(worked.evaluated), 0
	response := databaseQueryResponse{
		PageID: job.PageID, DataSourceID: job.DataSourceID, State: databaseQueryStateReady,
		Rows: make([]databaseQueryRow, 0, total), Scanned: len(headers), Total: &total,
	}
	if walk.set {
		response.Scanned = walk.count
	}
	for _, evaluated := range worked.evaluated {
		// More than a page holds is the job's to give in pages.
		if held += databaseQueryRowBytes(evaluated.Row); held > databaseQueryResultPageBytes && total > 1 {
			return databaseQueryTurn{}, false, nil
		}
		response.Rows = append(response.Rows, evaluated.Row)
	}
	return databaseQueryTurn{
		Response: response, Status: http.StatusOK, Authorization: scope.authorization, Job: job,
	}, true, nil
}
