package app

// rollupSetUp reads a rollup's relation, rolled-up property and calculation,
// and whether it can be computed. A rollup not set up yet, or whose relation
// or rolled-up property is gone, is empty on every row; a count needs no
// property. One whose rolled-up property has
// another type than the one it had when it was chosen (rollupTargetPropertyType,
// kept where it is chosen) is empty too until it is chosen again (a sum
// over a number made text, and a "원본 표시" over a text made a number, are
// empty on every row beside its warning).
func (context databaseQueryContext) rollupSetUp(config databaseComputedConfig) (string, string, string, bool) {
	relationID, targetID, _ := config.rollupFields()
	function := config.rollupCalculation()
	if relationID == "" || targetID == "" || function == "" {
		return relationID, targetID, function, false
	}
	if relation, ok := context.PropertiesByID[relationID]; !ok || relation.Type != graphValueTypeRelation {
		return relationID, targetID, function, false
	}
	target, targetExists := context.PropertiesByID[targetID]
	if function != "count" && !targetExists && !context.UnavailableRelations[relationID] {
		return relationID, targetID, function, false
	}
	if targetExists && config.RollupTargetPropertyType != "" && target.Type != config.RollupTargetPropertyType {
		return relationID, targetID, function, false
	}
	return relationID, targetID, function, true
}
