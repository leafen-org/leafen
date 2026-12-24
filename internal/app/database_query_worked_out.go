package app

import (
	"net/http"
	"sort"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workOutDatabaseQueryDirectRows works out a page's rows of a query answered
// in the source's order: those walked, from the first, and those of them the
// query keeps. None is walked when the query takes its job
// (workOutDatabaseQueryRunNow).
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
	bounded, dependencyIDs, err := boundedDatabaseQueryWindowRows(rows, context)
	if err != nil {
		return nil, nil, err
	}
	dependencyIDs = context.visibleRowIDs(dependencyIDs)
	dependencyValues, err := loadDatabaseQueryValues(app, job.ContentOwnerID, context.readablePages(job.PageID), dependencyIDs)
	if err != nil {
		return nil, nil, err
	}
	dependencyRows, err := databaseQueryDependencyRows(
		app, job.ContentOwnerID, context.readablePages(job.PageID), dependencyIDs, dependencyValues,
	)
	if err != nil {
		return nil, nil, err
	}
	evaluated, count, err := evaluateDatabaseQueryRows(bounded, dependencyRows, context, plan, job.PrincipalID, job.PageID)
	return bounded[:count], evaluated, err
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
