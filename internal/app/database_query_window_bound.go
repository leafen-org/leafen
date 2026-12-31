package app

import (
	"errors"
	"slices"
)

// A query's window of rows — a turn of its job (database_query.go), a page
// answered in the source's order (database_query_direct.go) — reads the rows
// its rows relate to together, as many as a row read on its own reads at once
// (databaseRowDependencyClosureRows), not a turn's bound for one row
// (databaseQueryDependencyRowsPerTurn). Under that bound a window of rows
// with ten related rows each took ten of them and left the rest: the next
// turn read the same rows again from there, their values, and whether each
// relates past the bound, so every row was read some ten times (2026-12-16:
// a sort of 4,000 rows by a count of ten related rows each took 421 steps,
// half their time reading the source's rows again). A row with more related
// rows than a turn's bound still takes the durable path, a step at a time
// (databaseQueryRequiresDurableDependencies), and a window with no time to
// stop at (databaseQueryStop) stops at the formulas a turn evaluates.
const databaseQueryWindowDependencyRows = databaseRowDependencyClosureRows

// boundedDatabaseQueryRows is the run of rows, from the first, whose related
// rows fit a turn's bound for one row, and those related rows' IDs.
func boundedDatabaseQueryRows(
	rows []storedDatabaseQueryRow,
	context databaseQueryContext,
) ([]storedDatabaseQueryRow, []string, error) {
	return boundedDatabaseQueryRowsWithin(rows, context, databaseQueryDependencyRowsPerTurn)
}

// boundedDatabaseQueryWindowRows is boundedDatabaseQueryRows for a query's
// window of rows, their related rows read together.
func boundedDatabaseQueryWindowRows(
	rows []storedDatabaseQueryRow,
	context databaseQueryContext,
) ([]storedDatabaseQueryRow, []string, error) {
	return boundedDatabaseQueryRowsWithin(rows, context, databaseQueryWindowDependencyRows)
}

// databaseQueryTurnRows is how many rows a turn of a query's job works out
// however long they take: as many as the formulas it evaluates are.
func databaseQueryTurnRows(context databaseQueryContext) int {
	formulas := 0
	for _, property := range context.Properties {
		if property.Type == graphValueTypeFormula {
			formulas++
		}
	}
	if formulas == 0 {
		return databaseQuerySourceRowsPerTurn
	}
	return max(1, databaseQueryFormulaEvaluationsPerTurn/formulas)
}

// databaseQueryReadsRelated reports rows whose computed values may read the
// rows they relate to, which are read for them then.
func databaseQueryReadsRelated(context databaseQueryContext) bool {
	return databaseQueryComputes(context) && slices.ContainsFunc(context.Properties, func(property storedDatabaseQueryProperty) bool {
		return property.Type == graphValueTypeRelation
	})
}

func boundedDatabaseQueryRowsWithin(
	rows []storedDatabaseQueryRow,
	context databaseQueryContext,
	bound int,
) ([]storedDatabaseQueryRow, []string, error) {
	relationProperties := map[string]struct{}{}
	// Related rows are read only for formulas and rollups to compute from.
	computes := databaseQueryComputes(context)
	for _, property := range context.Properties {
		if property.Type == graphValueTypeRelation && computes {
			relationProperties[property.ID] = struct{}{}
		}
	}
	rowLimit := databaseQuerySourceRowsPerTurn
	if context.Stop.at.IsZero() {
		rowLimit = databaseQueryTurnRows(context)
	}
	dependencies := map[string]struct{}{}
	accepted := make([]storedDatabaseQueryRow, 0, len(rows))
	for _, row := range rows {
		if len(accepted) >= rowLimit {
			break
		}
		added := []string{}
		for propertyID := range relationProperties {
			for _, id := range databaseQueryStringSlice(row.Values[propertyID].Value) {
				if _, held := dependencies[id]; !held && !containsString(added, id) {
					added = append(added, id)
				}
			}
		}
		if len(dependencies)+len(added) > bound {
			if len(accepted) == 0 {
				return nil, nil, errors.New(errorCodeDatabaseQueryDependencyLimit)
			}
			break
		}
		for _, id := range added {
			dependencies[id] = struct{}{}
		}
		accepted = append(accepted, row)
	}
	ids := make([]string, 0, len(dependencies))
	for id := range dependencies {
		ids = append(ids, id)
	}
	return accepted, ids, nil
}
