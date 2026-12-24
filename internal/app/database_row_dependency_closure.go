package app

import (
	"encoding/json"
	"math"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row read on its own — its page through the Public API, a page in a
// query's answer, an automation's webhook — computes its formulas and
// rollups from the related rows they read, loaded at once: the rows it
// relates to, and through them, remove by remove, the rows the computed
// values they roll up or name read (a rollup of a formula there that reads a
// rollup, a formula naming a related page's formula). A query's turn reads
// such rows as durable dependencies, turn by turn (database_query.go); a row
// on its own reads them in one go, so a rollup of a related formula, of a
// relation, beside an earliest date, all come with their values.

// databaseRowDependencyClosureRows is how many related rows the rows a query
// works out together read at once for their computed values, ten turns'
// worth of a query's (databaseQueryDependencyRowsPerTurn); past it each is
// worked out on its own. A row on its own reads them all, this many to a
// read (loadDatabaseRowWholeDependencyClosure).
const databaseRowDependencyClosureRows = 10 * databaseQueryDependencyRowsPerTurn

// databaseRowDependencyEveryRow is a closure's bound when it reads every row
// reached.
const databaseRowDependencyEveryRow = math.MaxInt

// databaseRowDependencyStep is a computed property worked out on a row.
type databaseRowDependencyStep struct{ rowID, propertyID string }

// loadDatabaseRowWholeDependencyClosure loads every related row row's
// computed values read, however many, databaseRowDependencyClosureRows to a
// read: a row read on its own, and a query's row worked out on its own, its
// rollups reduced turn by turn (seed), reads all its values read, as its
// page does (giveDatabaseRowPageRelated). Cut at the bound, a formula summing
// a relation of 3,000 pages read none of them and gave 0 to the query's
// values, sorts and filters while the row's page showed 3,000.
func loadDatabaseRowWholeDependencyClosure(
	app core.App, owner, pageID string, row storedDatabaseQueryRow, context databaseQueryContext,
	seed map[string]databaseComputedValue,
) (map[string]storedDatabaseQueryRow, error) {
	rows, _, err := loadDatabaseRowsDependencyClosureWithin(
		app, owner, pageID, []storedDatabaseQueryRow{row}, context, seed, databaseRowDependencyEveryRow,
	)
	return rows, err
}

// loadDatabaseRowFormulaDependencyClosure is loadDatabaseRowWholeDependencyClosure
// for formulas of the row besides its properties' — an automation's, a
// button's — which may read any page its relations hold, as a formula
// property may: in a data source without one, they read none of them.
func loadDatabaseRowFormulaDependencyClosure(
	app core.App, owner, pageID string, row storedDatabaseQueryRow, context databaseQueryContext,
) (map[string]storedDatabaseQueryRow, error) {
	closure := newDatabaseRowsDependencyClosure(context, []storedDatabaseQueryRow{row}, nil)
	closure.most = databaseRowDependencyEveryRow
	for _, property := range context.Properties {
		if property.Type == graphValueTypeRelation {
			closure.reach(databaseQueryStringSlice(row.Values[property.ID].Value))
		}
	}
	rows, _, err := closure.load(app, owner, pageID)
	return rows, err
}

// loadDatabaseRowsDependencyClosure loads the related rows the computed
// values of rows read, together, as each row's own closure reaches them;
// seed names the values already worked out on each. The rows themselves are
// not among those it gives.
func loadDatabaseRowsDependencyClosure(
	app core.App, owner, pageID string, rows []storedDatabaseQueryRow, context databaseQueryContext,
	seed map[string]databaseComputedValue,
) (map[string]storedDatabaseQueryRow, bool, error) {
	return loadDatabaseRowsDependencyClosureWithin(app, owner, pageID, rows, context, seed, databaseRowDependencyClosureRows)
}

// loadDatabaseRowsDependencyClosureWithin is loadDatabaseRowsDependencyClosure
// for up to most related rows.
func loadDatabaseRowsDependencyClosureWithin(
	app core.App, owner, pageID string, rows []storedDatabaseQueryRow, context databaseQueryContext,
	seed map[string]databaseComputedValue, most int,
) (map[string]storedDatabaseQueryRow, bool, error) {
	closure := newDatabaseRowsDependencyClosure(context, rows, seed)
	closure.most = most
	return closure.load(app, owner, pageID)
}

// newDatabaseRowsDependencyClosure is the closure of rows' computed values,
// reaching out from each row's relations and computed properties.
func newDatabaseRowsDependencyClosure(
	context databaseQueryContext, rows []storedDatabaseQueryRow, seed map[string]databaseComputedValue,
) *databaseRowDependencyClosure {
	own := make(map[string]storedDatabaseQueryRow, len(rows))
	for _, row := range rows {
		own[row.ID] = row
	}
	closure := newDatabaseRowDependencyClosure(context, own)
	formulas := false
	for _, property := range context.Properties {
		formulas = formulas || property.Type == graphValueTypeFormula
	}
	for _, row := range rows {
		for _, property := range context.Properties {
			switch property.Type {
			case graphValueTypeRelation:
				// The row's formulas may read any of its related pages. With
				// none, its rollups reach what they read (dependencySteps), or
				// read nothing once reduced (seed) — otherwise a query of 97 rows each
				// related to 100 read them all for each row.
				if formulas {
					closure.reach(databaseQueryStringSlice(row.Values[property.ID].Value))
				}
			case graphValueTypeFormula, graphValueTypeRollup:
				closure.steps = append(closure.steps, databaseRowDependencyStep{row.ID, property.ID})
			}
		}
		for propertyID := range seed {
			closure.done[databaseRowDependencyStep{row.ID, propertyID}] = true
		}
	}
	return closure
}

// loadDatabaseTargetDependencyClosure loads the related rows the computed
// property propertyID reads on each of rows, as a row's own closure reaches
// its related rows, false past databaseRowDependencyClosureRows.
func loadDatabaseTargetDependencyClosure(
	app core.App, owner, pageID string, rows map[string]storedDatabaseQueryRow, propertyID string,
	context databaseQueryContext,
) (map[string]storedDatabaseQueryRow, bool, error) {
	closure := newDatabaseRowDependencyClosure(context, rows)
	for id := range rows {
		closure.steps = append(closure.steps, databaseRowDependencyStep{id, propertyID})
	}
	return closure.load(app, owner, pageID)
}

// databaseRowDependencyClosure is the related rows reached from own, the
// rows whose computed values are worked out, step by computed step.
type databaseRowDependencyClosure struct {
	context databaseQueryContext
	own     map[string]storedDatabaseQueryRow
	rows    map[string]storedDatabaseQueryRow
	reached map[string]bool
	pending []string
	steps   []databaseRowDependencyStep
	done    map[databaseRowDependencyStep]bool
	// most is how many related rows the closure reads, giving up past them.
	most int
}

func newDatabaseRowDependencyClosure(
	context databaseQueryContext, own map[string]storedDatabaseQueryRow,
) *databaseRowDependencyClosure {
	reached := make(map[string]bool, len(own))
	for id := range own {
		reached[id] = true
	}
	return &databaseRowDependencyClosure{
		context: context, own: own, rows: map[string]storedDatabaseQueryRow{},
		reached: reached, done: map[databaseRowDependencyStep]bool{}, most: databaseRowDependencyClosureRows,
	}
}

func (closure *databaseRowDependencyClosure) reach(ids []string) {
	for _, id := range closure.context.visibleRowIDs(ids) {
		if !closure.reached[id] {
			closure.reached[id] = true
			closure.pending = append(closure.pending, id)
		}
	}
}

func (closure *databaseRowDependencyClosure) load(
	app core.App, owner, pageID string,
) (map[string]storedDatabaseQueryRow, bool, error) {
	for len(closure.steps) > 0 || len(closure.pending) > 0 {
		if len(closure.pending) > 0 {
			if len(closure.pending) > closure.most-len(closure.rows) {
				return nil, false, nil
			}
			// More than a read's worth, a run's transaction reads them ahead
			// of it (database_row_closure_ahead.go).
			if len(closure.pending) > databaseRowDependencyClosureRows {
				if rows, read, err := closure.readAhead(app, owner, pageID); read || err != nil {
					return rows, read, err
				}
			}
			for start := 0; start < len(closure.pending); start += databaseRowDependencyClosureRows {
				piece := closure.pending[start:min(len(closure.pending), start+databaseRowDependencyClosureRows)]
				loaded, err := loadDatabaseQueryRowsByID(app, owner, closure.context.readablePages(pageID), piece)
				if err != nil {
					return nil, false, err
				}
				for id, related := range loaded {
					closure.rows[id] = related
				}
			}
			closure.pending = closure.pending[:0]
		}
		next := []databaseRowDependencyStep{}
		for _, step := range closure.steps {
			if closure.done[step] {
				continue
			}
			closure.done[step] = true
			current, found := closure.own[step.rowID]
			if !found {
				current, found = closure.rows[step.rowID]
			}
			if found {
				next = append(next, closure.context.dependencySteps(current, step.propertyID, closure.reach)...)
			}
		}
		closure.steps = next
	}
	return closure.rows, true, nil
}

// dependencySteps reaches the related rows a computed property reads on row
// and names the computed values it reads on them.
func (context databaseQueryContext) dependencySteps(
	row storedDatabaseQueryRow, propertyID string, reach func([]string),
) []databaseRowDependencyStep {
	property, ok := context.PropertiesByID[propertyID]
	if !ok {
		return nil
	}
	if property.Type == graphValueTypeRelation {
		reach(databaseQueryStringSlice(row.Values[property.ID].Value))
		return nil
	}
	config, err := decodeDatabaseComputedConfig(property.Config)
	if err != nil {
		return nil
	}
	steps := []databaseRowDependencyStep{}
	onRelated := func(ids []string, target storedDatabaseQueryProperty) {
		if target.Type != graphValueTypeFormula && target.Type != graphValueTypeRollup {
			return
		}
		for _, id := range context.visibleRowIDs(ids) {
			steps = append(steps, databaseRowDependencyStep{id, target.ID})
		}
	}
	switch property.Type {
	case graphValueTypeRollup:
		relationID, targetID, function, setUp := context.rollupSetUp(config)
		if !setUp || context.UnavailableRelations[relationID] {
			return nil
		}
		ids := databaseQueryStringSlice(row.Values[relationID].Value)
		reach(ids)
		if function != "count" {
			onRelated(ids, context.PropertiesByID[targetID])
		}
		// A relation's pages it shows read by their titles
		// (relationTitles): their rows are read too.
		if context.PropertiesByID[targetID].Type == graphValueTypeRelation && databaseRollupShowsValues(function) {
			for _, id := range context.visibleRowIDs(ids) {
				steps = append(steps, databaseRowDependencyStep{id, targetID})
			}
		}
	case graphValueTypeFormula:
		expression := config.Formula
		if expression == "" {
			expression = config.Expression
		}
		names := databaseFormulaPropertyReferences(expression)
		for _, name := range names {
			named, found := context.propertyNamed(property.DataSourceID, name)
			if !found || named.DataSourceID != property.DataSourceID {
				continue
			}
			switch named.Type {
			case graphValueTypeFormula, graphValueTypeRollup:
				steps = append(steps, databaseRowDependencyStep{row.ID, named.ID})
			case graphValueTypeRelation:
				ids := databaseQueryStringSlice(row.Values[named.ID].Value)
				reach(ids)
				// The related pages' properties it names, as current.prop() in
				// a map over them reads them.
				source := databaseRelationTargetSource(named)
				for _, other := range names {
					if related, found := context.propertyNamed(source, other); found && related.DataSourceID == source {
						onRelated(ids, related)
					}
				}
			}
		}
	}
	return steps
}

// databaseRelationTargetSource is the data source a relation points to, its
// own for one within it.
func databaseRelationTargetSource(relation storedDatabaseQueryProperty) string {
	config := struct {
		Target string `json:"relationDatabaseId"`
	}{}
	if json.Unmarshal([]byte(relation.Config), &config) != nil || config.Target == "" {
		return relation.DataSourceID
	}
	return config.Target
}
