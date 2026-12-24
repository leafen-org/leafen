package app

// A rollup that shows its related values is read by a formula as a list of
// those values — numbers, checkboxes, selects, multi-selects, dates, titles
// and unique numbers alike:
// each related page's value of the rolled-up property in the relation's
// order, read there as prop() reads it — a number a number, a checkbox true
// or false, an option its name, a date a date, a page or a person itself —
// so prop("R").sum() adds the numbers and map() and first() take them one by
// one. A value that is a list (a multi-select, people, pages) puts its items
// in the list, an empty one none; a single value left empty is an empty item
// ("k1,k2," of three pages, the last with no option). "고유한 값 표시" keeps
// each item once. The cell still shows the values joined, which filters,
// sorts and the rollup's text read as before (evaluateDatabaseRollup); the
// editor reads it the same way (formulaRollupOriginals.ts).

// rollupOriginals is a rollup's related values as a formula reads them, and
// whether the rollup shows its related values; any other rollup is read as
// it works out.
func (resolver *databaseComputedResolver) rollupOriginals(
	row storedDatabaseQueryRow, property storedDatabaseQueryProperty,
) ([]any, bool, error) {
	config, err := decodeDatabaseComputedConfig(property.Config)
	if err != nil {
		return nil, false, nil
	}
	calculation := config.rollupCalculation()
	switch calculation {
	case "show_original", "show_unique", "count_per_group", "percent_per_group":
	default:
		return nil, false, nil
	}
	relationID, targetID, _, setUp := resolver.context.rollupSetUp(config)
	target, known := resolver.context.PropertiesByID[targetID]
	items := []any{}
	// Of a database the reader can't open there is nothing to list.
	if !setUp && resolver.context.rollsUpUnread(relationID, targetID) {
		return items, true, nil
	}
	if !setUp || !known {
		return nil, false, nil
	}
	if resolver.context.UnavailableRelations[relationID] {
		return items, true, nil
	}
	// A rollup reaching itself through its related pages reads as no values there.
	key := row.ID + "\x00" + property.ID + "\x00originals"
	if resolver.visiting[key] {
		return items, true, nil
	}
	resolver.visiting[key] = true
	defer delete(resolver.visiting, key)
	seen := map[string]bool{}
	add := func(item any) {
		if calculation == "show_unique" {
			text := databaseFormulaFormat(item)
			if seen[text] {
				return
			}
			seen[text] = true
		}
		items = append(items, item)
	}
	for _, id := range resolver.context.visibleRowIDs(databaseQueryStringSlice(row.Values[relationID].Value)) {
		related, ok := resolver.row(id)
		if !ok {
			continue
		}
		value, err := resolver.formulaProperty(related, target)
		if err != nil {
			return nil, true, err
		}
		if kept, ok := value.(databaseFormulaKeptResult); ok {
			value = kept.value
		}
		if list, ok := value.([]any); ok {
			for _, item := range list {
				add(item)
			}
			continue
		}
		if value == nil {
			value = ""
		}
		add(value)
	}
	return items, true, nil
}
