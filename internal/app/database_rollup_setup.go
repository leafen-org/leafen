package app

// rollupSetUp reads a rollup's relation, rolled-up property and calculation,
// and whether it can be computed. A rollup not set up yet, or whose relation
// or rolled-up property is gone, is empty on every row; a count needs no
// property. One whose rolled-up property has
// another type than the one it had when it was chosen (rollupTargetPropertyType,
// kept where it is chosen) is empty too until it is chosen again (a sum
// over a number made text, and a "원본 표시" over a text made a number, are
// empty on every row beside its warning). So is one through a relation to a
// database its reader can't open (rollsUpUnread): counted from the rows it
// can't read, it said 0 where there were some.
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
	if context.rollsUpUnread(relationID, targetID) {
		return relationID, targetID, function, false
	}
	return relationID, targetID, function, true
}

// rollsUpUnread is whether a rollup goes through a relation to a database
// its reader can't open: its own relation, or, where it rolls up a relation
// or another rollup, that one's, however far. It has no value then, neither
// a count nor what the pages of it open to them alone hold, so that no
// reader takes it for one of all its pages.
func (context databaseQueryContext) rollsUpUnread(relationID, targetID string) bool {
	if len(context.UnreadRelations) == 0 {
		return false
	}
	seen := map[string]bool{}
	for !seen[targetID] {
		if context.UnreadRelations[relationID] || context.UnreadRelations[targetID] {
			return true
		}
		seen[targetID] = true
		target := context.PropertiesByID[targetID]
		if target.Type != graphValueTypeRollup {
			return false
		}
		config, err := decodeDatabaseComputedConfig(target.Config)
		if err != nil {
			return false
		}
		relationID, targetID, _ = config.rollupFields()
	}
	return context.UnreadRelations[relationID]
}
