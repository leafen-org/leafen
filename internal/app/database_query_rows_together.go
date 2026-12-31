package app

import (
	"errors"
	"runtime"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseRowsTogether works the computed values of several rows out one
// after another over one set of related rows, keeping what it worked out on
// those for the rows after: rows relating to the same rows worked their
// values out again each (97 rows each relating to the same 1,500 rows, whose
// sums read rows of their own, 145,500 sums rather than 1,500).
type databaseRowsTogether struct {
	resolver *databaseComputedResolver
}

// compute works out row's values from base, the related rows.
func (together *databaseRowsTogether) compute(
	row storedDatabaseQueryRow, base map[string]storedDatabaseQueryRow, context databaseQueryContext,
) (map[string]databaseComputedValue, error) {
	resolver := together.resolver
	// What a value in a cycle reads as depends on where the reading began:
	// the next row begins afresh.
	if resolver == nil || len(resolver.cyclic) > 0 {
		resolver = &databaseComputedResolver{
			context: context, rows: map[string]storedDatabaseQueryRow{}, base: base, read: map[string]bool{},
			computed: map[string]map[string]databaseComputedValue{},
			visiting: map[string]bool{}, cyclic: map[string]bool{},
		}
		together.resolver = resolver
	}
	resolver.rows[row.ID], resolver.read[row.ID] = row, true
	if err := resolver.compute(row); err != nil {
		together.resolver = nil
		return nil, err
	}
	// Another row reads this one only where it is among the related rows.
	if _, related := base[row.ID]; !related {
		delete(resolver.rows, row.ID)
		delete(resolver.read, row.ID)
	}
	return resolver.computed[row.ID], nil
}

// databaseQueryTurnComputedBytes is how much computed text a query's turn
// holds: past it the turn stops after the row it is on and the next goes on
// from there (a formula's value may be 10,000,000 characters).
const databaseQueryTurnComputedBytes = 64 << 20

// databaseQueryStop is where rows worked out one after another end, always
// with one: at a time, once `least` of them are, or at an amount of computed
// text. Without a time they end after the formulas a turn evaluates
// (databaseQueryTurnRows) and the text it holds.
type databaseQueryStop struct {
	at    time.Time
	least int
	bytes int
}

// past reports rows worked out, holding so much text, end there.
func (stop databaseQueryStop) past(rows, held int) bool {
	if stop.at.IsZero() {
		return rows > 0 && held >= databaseQueryTurnComputedBytes
	}
	return rows > 0 && (held >= stop.bytes || rows >= stop.least && !time.Now().Before(stop.at))
}

// after is where the rows after count of them end, evaluated those the query
// keeps.
func (stop databaseQueryStop) after(count int, evaluated []databaseQueryEvaluatedRow) databaseQueryStop {
	stop.least -= count
	for _, row := range evaluated {
		stop.bytes -= databaseQueryRowBytes(row.Row)
	}
	return stop
}

// next is how many rows after those walked since started to read for at once,
// with the rows they relate to: as many as the time left is enough for at the
// pace of those, none where the rows end. Read for a window of a hundred at
// first, rows of slow formulas had theirs read again by each turn for some
// ten of them: 400 rows of ten formulas over ten long related texts each took
// 4.1 s to sort, not 2.7 s, and another person's change waited 0.38 s beside
// four such queries, not 0.25 s.
func (stop databaseQueryStop) next(walked int, started time.Time) int {
	if stop.at.IsZero() || stop.past(1, 0) {
		return 0
	}
	left, took := time.Until(stop.at), max(time.Since(started), 1)
	return max(1, stop.least, int(float64(walked)*float64(left)/float64(took)))
}

// evaluateDatabaseQueryRows evaluates the rows in order and says how many it
// did, up to where the context has them stop.
func evaluateDatabaseQueryRows(
	rows []storedDatabaseQueryRow,
	dependencyValues map[string]storedDatabaseQueryRow,
	context databaseQueryContext,
	plan databaseQueryPlan,
	principalID, pageID string,
) ([]databaseQueryEvaluatedRow, int, error) {
	result, held := make([]databaseQueryEvaluatedRow, 0, len(rows)), 0
	context.Together = &databaseRowsTogether{}
	context.primeRelationCells(databaseQueryWindowCells(rows, nil))
	for index, stored := range rows {
		if context.Stop.past(index, held) {
			return result, index, nil
		}
		evaluated, accepted, err := evaluateDatabaseQueryRow(
			stored, dependencyValues, nil, context, plan, principalID, pageID,
		)
		if err != nil {
			return nil, 0, err
		}
		if !accepted {
			continue
		}
		held += len(evaluated.SortKey)
		for _, value := range evaluated.Row.Computed {
			held += len(value.Value) + len(value.Text)
		}
		result = append(result, evaluated)
	}
	return result, len(rows), nil
}

// databaseQueryRelatedRowsAtOnce is how many related rows a query's rows
// worked out together outside the write connection read at once: a rollup
// whose related values read rows of their own is worked out from memory up
// to that many, and past it turn by turn (reducedRollups).
const databaseQueryRelatedRowsAtOnce = 50_000

// databaseQueryRunSlots is how many runs reading that many go at a time
// (workOutDatabaseQueryRun): one for each two processors and each GiB of the
// server's memory, one at least and four at most. They no longer wait for
// each other on the write connection, and four at once over 25,000 related
// rows each took 200 MB more than one.
var databaseQueryRunSlots = sync.OnceValue(func() chan struct{} {
	limit, _ := serverMemoryLimit()
	return make(chan struct{}, max(1, min(4, runtime.GOMAXPROCS(0)/2, int(limit>>30))))
})

// databaseQueryRowsWorkedOut are rows of a query's source, in its order, and
// those of them it keeps, worked out.
type databaseQueryRowsWorkedOut struct {
	rows      []storedDatabaseQueryRow
	evaluated []databaseQueryEvaluatedRow
}

// loadDatabaseQueryRowsToWorkOut reads the rows headers name as the durable
// path reads each (advanceDatabaseQueryDependencyEvaluation).
func loadDatabaseQueryRowsToWorkOut(
	app core.App, job storedDatabaseQueryJob, headers []storedDatabaseQueryRow,
) ([]storedDatabaseQueryRow, error) {
	loaded, err := loadDatabaseQuerySourceRowsByID(app, job, databaseQueryRowIDs(headers))
	if err != nil {
		return nil, err
	}
	rows := make([]storedDatabaseQueryRow, len(headers))
	for index, header := range headers {
		row, found := loaded[header.ID]
		if !found || row.Position != header.Position {
			return nil, errors.New(errorCodeDatabaseQueryCursorInvalid)
		}
		rows[index] = row
	}
	return rows, nil
}

// workOutDatabaseQueryRows works rows out from the related rows they read,
// loaded at once by the resolver a row read on its own computes with; false
// when those are more than most. The rows it gives end early where their
// values are as much as a turn holds (databaseQueryTurnComputedBytes).
func workOutDatabaseQueryRows(
	app core.App, job storedDatabaseQueryJob, rows []storedDatabaseQueryRow, context databaseQueryContext,
	plan databaseQueryPlan, most int,
) (databaseQueryRowsWorkedOut, bool, error) {
	related, within, err := loadDatabaseRowsDependencyClosureWithin(
		app, job.ContentOwnerID, job.PageID, rows, context, nil, most,
	)
	if err != nil || !within {
		return databaseQueryRowsWorkedOut{}, false, err
	}
	// A row of the run another one relates to is read from the run, as a
	// row on its own reads it among its related rows.
	for _, row := range rows {
		if _, found := related[row.ID]; !found {
			related[row.ID] = row
		}
	}
	cells := make(map[string]map[string]graphRowValue, len(related))
	for id, row := range related {
		cells[id] = row.Values
	}
	context.warmMentions(cells)
	evaluated, count, err := evaluateDatabaseQueryRows(rows, related, context, plan, job.PrincipalID, job.PageID)
	if err != nil {
		return databaseQueryRowsWorkedOut{}, false, err
	}
	return databaseQueryRowsWorkedOut{rows: rows[:count], evaluated: evaluated}, true, nil
}

// workOutDatabaseQueryRun works out as many rows from the first as read no
// more than databaseQueryRelatedRowsAtOnce related rows together, halving
// them until they do. A row alone reading more is worked out all the same
// when its values read no further than the rows it relates to, as its page
// is; otherwise its rollups are reduced turn by turn, and none is given.
func workOutDatabaseQueryRun(
	app core.App, job storedDatabaseQueryJob, rows []storedDatabaseQueryRow, context databaseQueryContext,
	plan databaseQueryPlan,
) (databaseQueryRowsWorkedOut, error) {
	for count := len(rows); count > 0; count /= 2 {
		worked, within, err := workOutDatabaseQueryRows(app, job, rows[:count], context, plan, databaseQueryRelatedRowsAtOnce)
		if err != nil || within {
			return worked, err
		}
	}
	for _, turnByTurn := range context.reducedRollups() {
		if turnByTurn {
			return databaseQueryRowsWorkedOut{}, nil
		}
	}
	worked, _, err := workOutDatabaseQueryRows(app, job, rows[:min(1, len(rows))], context, plan, databaseRowDependencyEveryRow)
	return worked, err
}
