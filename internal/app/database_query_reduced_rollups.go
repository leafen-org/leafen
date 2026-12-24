package app

import "encoding/json"

// A row whose related rows are more than a window reads takes the durable
// path (databaseQueryRequiresDurableDependencies): its rollups admitted their
// related rows, reduced them and cleared them again a turn's worth at a time,
// a rollup after another, and its formulas then read every related row at
// once (loadDatabaseRowWholeDependencyClosure). A rollup of a value the
// related rows hold, or work out from what they hold, is worked out with the
// formulas from the related rows read at once, by the same resolver, as the
// row's page reads them: reduced on its own it went through its related rows
// three more times, a hundred to a step — a sum over a relation of 3,000
// pages took some ninety steps and most of the query's time, eight such
// rollups ten seconds on a NAS-class server.

// reducedRollups are the rollups a row on the durable path reduces turn by
// turn: those whose related values reach rows further away — a relation, a
// rollup, a formula reading either — worked out a related row at a time
// (advanceDatabaseQueryComputedTarget). A rollup that can't be read is
// reduced, as it could follow any relation.
func (context databaseQueryContext) reducedRollups() map[string]bool {
	reduced := map[string]bool{}
	for _, property := range context.Properties {
		if property.Type != graphValueTypeRollup {
			continue
		}
		config, err := decodeDatabaseComputedConfig(property.Config)
		if err != nil {
			reduced[property.ID] = true
			continue
		}
		_, targetID, _, setUp := context.rollupSetUp(config)
		reduced[property.ID] = !setUp || !context.readsOwnRow(targetID)
	}
	return reduced
}

// readsOwnRow reports a property a row works out from its own values alone:
// one it holds, or a formula naming only such properties, through other
// formulas too; not a relation, which shows its rows by their titles, nor a
// rollup, nor a formula naming either.
func (context databaseQueryContext) readsOwnRow(propertyID string) bool {
	visiting := map[string]bool{}
	var own func(string) bool
	own = func(id string) bool {
		property, found := context.PropertiesByID[id]
		if !found || property.Type == graphValueTypeRelation || property.Type == graphValueTypeRollup {
			return false
		}
		if property.Type != graphValueTypeFormula || visiting[id] {
			return true
		}
		visiting[id] = true
		config, err := decodeDatabaseComputedConfig(property.Config)
		if err != nil {
			return false
		}
		for _, name := range databaseFormulaPropertyReferences(cmpOr(config.Formula, config.Expression)) {
			if named, found := context.propertyNamed(property.DataSourceID, name); found && !own(named.ID) {
				return false
			}
		}
		return true
	}
	return own(propertyID)
}

// rolledUpRelations are the relations a reduced rollup of the source
// follows: only those rollups read the related rows a row's durable path
// admits (advanceDatabaseQueryDependencyEvaluation). A relation of 3,000
// pages only a formula read was admitted all the same, 3,000 rows written
// and cleared again a hundred to a turn. A rollup that can't be read could
// follow any relation.
func (context databaseQueryContext) rolledUpRelations() map[string]bool {
	relations := map[string]bool{}
	reduced := context.reducedRollups()
	for _, property := range context.Properties {
		if !reduced[property.ID] {
			continue
		}
		config, err := decodeDatabaseComputedConfig(property.Config)
		if err != nil {
			for _, relation := range context.Properties {
				if relation.Type == graphValueTypeRelation {
					relations[relation.ID] = true
				}
			}
			continue
		}
		if relationID, _, _, setUp := context.rollupSetUp(config); setUp {
			relations[relationID] = true
		}
	}
	return relations
}

// passDatabaseQueryRollup goes past a property the durable path doesn't
// reduce: a rollup the formulas' rows work out keeps no value of its own
// here, and one an earlier version had begun to reduce is begun again with
// them.
func passDatabaseQueryRollup(state *databaseQueryDependencyEvaluationState, job *storedDatabaseQueryJob) {
	state.Accumulator, state.Target = databaseQueryRollupAccumulator{}, nil
	job.DependencyEvaluationProperty++
	job.DependencyEvaluationCursor = -1
}

// finishDatabaseQueryUnsetRollup records a rollup that can't be computed
// (databaseQueryContext.rollupSetUp) as empty.
func finishDatabaseQueryUnsetRollup(
	state *databaseQueryDependencyEvaluationState,
	property storedDatabaseQueryProperty,
	job *storedDatabaseQueryJob,
) {
	state.Results[property.ID] = databaseComputedValue{Type: property.Type, Value: json.RawMessage("null")}
	passDatabaseQueryRollup(state, job)
}
