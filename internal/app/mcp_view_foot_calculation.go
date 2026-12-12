package app

import (
	"strings"
)

// A table's foot, and a timeline's table's, shows a calculation under each
// column a person picks one for, as Notion's does (tableCalculationModel.ts):
// the view's `calculations` {propertyId: calculation}, with none the column
// shows nothing. Each counting column's count menu has its own "큰 수를 99+로
// 표시" switch, as Notion keeps it on the column's calculation
// (tableLargeCounts.ts): the view's `limitLargeCountsBy` {propertyId: true};
// a view kept before the columns had theirs has one `limitLargeCounts` for
// every counting column, made into theirs at the next change. A configure
// string sets them with CALCULATION … ON "Property" and CALCULATION COUNTS
// 99+ (ON "Property"), and fetch reads them back as `calculations`
// [{property, calculation, counts99Plus}] in the columns' order. Notion's
// view language and views API have no word for either, as for a board's
// heads (mcp_view_group_calculation.go), whose calculation names these are.

// setting reads the directives kept in their own files: the groups'
// (mcp_view_configure_groups.go), ROW ORDER and the foot's CALCULATION; it
// says whether the directive was one of them.
func (change *mcpViewConfigure) setting(words *mcpViewWords) (bool, error) {
	if handled, err := change.groupSetting(words); handled {
		return true, err
	}
	if handled, err := change.pageSetting(words); handled {
		return true, err
	}
	switch {
	case words.keyword("ROW", "ORDER"):
		return true, change.rowOrder(words)
	case words.keyword("CALCULATION", "COUNTS", "99+"):
		return true, change.footCounts99Plus(words)
	case words.keyword("CALCULATION"):
		return true, change.footCalculation(words)
	}
	return false, nil
}

// footCalculationFits says whether a column of the type offers the
// calculation in its foot's menu: the count of all on every column, and
// the rest as a board's heads offer them (tableCalculationGroups).
func footCalculationFits(calculation, propertyType string) bool {
	return calculation == "count_all" || boardGroupCalculationFits(calculation, propertyType)
}

// footCalculationCounts says whether a calculation counts, one of the "수"
// group's, which the column's 99+ switch goes with.
func footCalculationCounts(calculation string) bool {
	switch calculation {
	case "count_all", "count_values", "unique", "empty", "not_empty", "checked", "unchecked":
		return true
	}
	return false
}

// footCalculationKept is a column's calculation as the view keeps it, by the
// screen's names: earlier tables kept "count" for the count of values and
// "checked_percent" for the percent checked (tableCalculation).
func footCalculationKept(raw any) string {
	switch kept := mcpString(raw); kept {
	case "count":
		return "count_values"
	case "checked_percent":
		return "percent_checked"
	default:
		return kept
	}
}

// footCalculation reads CALCULATION sum ON "Property", or CALCULATION none ON
// "Property": the column's foot shows that calculation, or none; the other
// columns keep theirs. "count" is the count of all rows, as on a board's
// heads and in Notion's charts.
func (change *mcpViewConfigure) footCalculation(words *mcpViewWords) error {
	const form = `CALCULATION sum ON "Property", or CALCULATION none ON "Property"`
	if err := change.only("CALCULATION", graphViewTypeTable, graphViewTypeTimeline); err != nil {
		return err
	}
	calculation, ok := words.value()
	name := ""
	if ok {
		ok = words.keyword("ON")
	}
	if ok {
		name, ok = words.quoted()
	}
	if !ok {
		return change.unreadable("CALCULATION", form)
	}
	property, err := change.property(name)
	if err != nil {
		return err
	}
	calculation = strings.ToLower(calculation)
	if calculation == "count" {
		calculation = "count_all"
	}
	if calculation != "none" && !footCalculationFits(calculation, property.NativeType) {
		offered, typed := boardGroupCalculationsByType[property.NativeType]
		if !typed {
			offered = boardGroupCalculationsByType[""]
		}
		return mcpInvalid("configure: CALCULATION %s isn't offered for %q; it takes none, count or %s",
			calculation, property.Name, strings.Join(offered, ", "))
	}
	calculations := map[string]any{}
	if kept, ok := change.config["calculations"].(map[string]any); ok {
		for id, value := range kept {
			calculations[id] = value
		}
	}
	delete(calculations, property.ID)
	if calculation != "none" {
		calculations[property.ID] = calculation
	}
	delete(change.config, "calculations")
	if len(calculations) > 0 {
		change.config["calculations"] = calculations
	}
	// A calculation picked, the same one again too, starts with its switch off.
	footSwitchesOwn(change.config)
	footSwitch(change.config, property.ID, false)
	return nil
}

// footCounts99Plus reads CALCULATION COUNTS 99+ true or false, for every
// counting column, or with ON "Property" for that column: its counts over 99
// show as 99+, or whole, as a new table shows them. Turned on under a column
// counting nothing, the column counts all its rows, as the screen's switch
// does; a column showing another calculation has no switch to turn.
func (change *mcpViewConfigure) footCounts99Plus(words *mcpViewWords) error {
	const form = `CALCULATION COUNTS 99+ true or false, with ON "Property" for one column`
	if err := change.only("CALCULATION COUNTS 99+", graphViewTypeTable, graphViewTypeTimeline); err != nil {
		return err
	}
	value, ok := words.oneOf("true", "false")
	if !ok {
		return change.unreadable("CALCULATION COUNTS 99+", form)
	}
	on := value == "true"
	if !words.keyword("ON") {
		footSwitchesOwn(change.config)
		delete(change.config, "limitLargeCountsBy")
		if on {
			kept, _ := change.config["calculations"].(map[string]any)
			for id, calculation := range kept {
				if footCalculationCounts(footCalculationKept(calculation)) {
					footSwitch(change.config, id, true)
				}
			}
		}
		return nil
	}
	name, ok := words.quoted()
	if !ok {
		return change.unreadable("CALCULATION COUNTS 99+", form)
	}
	property, err := change.property(name)
	if err != nil {
		return err
	}
	kept, _ := change.config["calculations"].(map[string]any)
	calculation := footCalculationKept(kept[property.ID])
	if calculation != "" && !footCalculationCounts(calculation) {
		return mcpInvalid("configure: CALCULATION COUNTS 99+ is for a column that counts; %q shows %s", property.Name, calculation)
	}
	footSwitchesOwn(change.config)
	if on && calculation == "" {
		calculations := map[string]any{property.ID: "count_all"}
		for id, value := range kept {
			calculations[id] = value
		}
		change.config["calculations"] = calculations
	}
	footSwitch(change.config, property.ID, on)
	return nil
}

// footSwitchesOwn makes the one switch of a view kept before its columns had
// theirs into each counting column's own.
func footSwitchesOwn(config map[string]any) {
	if config["limitLargeCounts"] != true {
		delete(config, "limitLargeCounts")
		return
	}
	delete(config, "limitLargeCounts")
	kept, _ := config["calculations"].(map[string]any)
	for id, calculation := range kept {
		if footCalculationCounts(footCalculationKept(calculation)) {
			footSwitch(config, id, true)
		}
	}
}

// footSwitch turns a column's 99+ switch on or off.
func footSwitch(config map[string]any, propertyID string, on bool) {
	switches := map[string]any{}
	if kept, ok := config["limitLargeCountsBy"].(map[string]any); ok {
		for id, value := range kept {
			switches[id] = value
		}
	}
	delete(switches, propertyID)
	if on {
		switches[propertyID] = true
	}
	delete(config, "limitLargeCountsBy")
	if len(switches) > 0 {
		config["limitLargeCountsBy"] = switches
	}
}

// footCounts99PlusOn says whether a counting column's counts over 99 show as
// 99+: its own switch, or a view's one switch from before the columns had
// theirs.
func footCounts99PlusOn(config map[string]any, propertyID string) bool {
	switches, _ := config["limitLargeCountsBy"].(map[string]any)
	return switches[propertyID] == true || config["limitLargeCounts"] == true
}

// mcpViewFetchFootCalculations adds a table's or timeline's foot to fetched:
// its columns' calculations in the view's order of properties (ids), each
// over a property it has and its type offers, as the foot draws them, a
// counting one with counts99Plus true once its switch shows its counts over
// 99 as 99+.
func mcpViewFetchFootCalculations(viewType string, config, fetched map[string]any, ids []string, byID map[string]notionMCPDataSourceProperty) {
	if viewType != graphViewTypeTable && viewType != graphViewTypeTimeline {
		return
	}
	kept, _ := config["calculations"].(map[string]any)
	calculations := []any{}
	for _, id := range ids {
		property, found := byID[id]
		calculation := footCalculationKept(kept[id])
		if !found || !footCalculationFits(calculation, property.Type) {
			continue
		}
		entry := map[string]any{"property": property.Name, "calculation": calculation}
		if footCalculationCounts(calculation) && footCounts99PlusOn(config, id) {
			entry["counts99Plus"] = true
		}
		if calculation == "count_all" {
			entry["calculation"] = "count"
		}
		calculations = append(calculations, entry)
	}
	if len(calculations) > 0 {
		fetched["calculations"] = calculations
	}
}
