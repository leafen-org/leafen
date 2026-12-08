package app

import (
	"slices"
	"strings"
)

// A board's group heads show one calculation for the view in their counts'
// place, as Notion's board does (boardGroupCalculation.tsx): the view's
// `groupCalculation` {calculation, propertyId}, with none the count. A
// configure string sets it with GROUP CALCULATION, fetch reads it back as
// `groupCalculation`, and a Notion import carries it over from the board's
// aggregation (notion_migration_formats_group_counts.go). The same menu's
// switch for large counts is GROUP COUNTS 99+, read back as
// `groupCounts99Plus`; Notion's record doesn't hold it, so an import leaves
// it on. Its calculations are the table foot's, each over the property
// types the screen offers it for (tableCalculationModel.ts
// tableCalculationGroups).

// boardGroupCalculationsByType are the calculations a property's type offers
// beside the count of all.
var boardGroupCalculationsByType = func() map[string][]string {
	counts := []string{"count_values", "unique", "empty", "not_empty", "percent_empty", "percent_not_empty"}
	numbers := append(slices.Clone(counts), "sum", "average", "median", "min", "max", "range")
	dates := append(slices.Clone(counts), "earliest_date", "latest_date", "date_range")
	return map[string][]string{
		graphValueTypeCheckbox: {"checked", "unchecked", "percent_checked", "percent_unchecked"},
		graphValueTypeNumber:   numbers, graphValueTypeFormula: numbers, graphValueTypeRollup: numbers,
		graphValueTypeDate: dates, graphValueTypeCreatedTime: dates, graphValueTypeLastEditedTime: dates,
		"": counts,
	}
}()

// boardGroupCalculationFits says whether a property of the type offers the calculation.
func boardGroupCalculationFits(calculation, propertyType string) bool {
	offered, typed := boardGroupCalculationsByType[propertyType]
	if !typed {
		offered = boardGroupCalculationsByType[""]
	}
	return slices.Contains(offered, calculation)
}

// boardGroupCalculation is the calculation a board's heads show and the
// property it is over, as the screen reads its settings: none for the count,
// or one its property's type doesn't offer.
func boardGroupCalculation(config map[string]any, typeOf func(string) (string, bool)) (string, string) {
	kept, _ := config["groupCalculation"].(map[string]any)
	calculation, propertyID := mcpString(kept["calculation"]), mcpString(kept["propertyId"])
	propertyType, found := typeOf(propertyID)
	if !found || !boardGroupCalculationFits(calculation, propertyType) {
		return "", ""
	}
	return calculation, propertyID
}

// groupCalculation reads GROUP CALCULATION count, or GROUP CALCULATION sum
// ON "Property": a board's heads show the count, or that calculation in its
// place; their counts hidden, they show again with it.
func (change *mcpViewConfigure) groupCalculation(words *mcpViewWords) error {
	const form = `GROUP CALCULATION count, or GROUP CALCULATION sum ON "Property"`
	if err := change.only("GROUP CALCULATION", graphViewTypeBoard); err != nil {
		return err
	}
	calculation, ok := words.value()
	if !ok {
		return change.unreadable("GROUP CALCULATION", form)
	}
	calculation = strings.ToLower(calculation)
	var chosen map[string]any
	if calculation != "count" && calculation != "count_all" {
		name, ok := "", words.keyword("ON")
		if ok {
			name, ok = words.quoted()
		}
		if !ok {
			return change.unreadable("GROUP CALCULATION", form)
		}
		property, err := change.property(name)
		if err != nil {
			return err
		}
		if !boardGroupCalculationFits(calculation, property.NativeType) {
			offered, typed := boardGroupCalculationsByType[property.NativeType]
			if !typed {
				offered = boardGroupCalculationsByType[""]
			}
			return mcpInvalid("configure: GROUP CALCULATION %s isn't offered for %q; it takes count or %s",
				calculation, property.Name, strings.Join(offered, ", "))
		}
		chosen = map[string]any{"calculation": calculation, "propertyId": property.ID}
	}
	delete(change.config, "groupCountsHidden")
	delete(change.config, "hiddenGroupCounts")
	delete(change.config, "groupCalculation")
	if chosen != nil {
		change.config["groupCalculation"] = chosen
	}
	return nil
}

// groupCounts99Plus reads GROUP COUNTS 99+ true or false: a board's heads
// show a count or calculation over 99 as 99+, as a new board does, or whole,
// as the count menu's "큰 수를 99+로 표시" switch sets them (groupCountsWhole).
// Hidden counts stay hidden; the switch holds for when they show again.
func (change *mcpViewConfigure) groupCounts99Plus(words *mcpViewWords) error {
	if err := change.only("GROUP COUNTS 99+", graphViewTypeBoard); err != nil {
		return err
	}
	value, ok := words.oneOf("true", "false")
	if !ok {
		return change.unreadable("GROUP COUNTS 99+", "GROUP COUNTS 99+ true or false")
	}
	delete(change.config, "groupCountsWhole")
	if value == "false" {
		change.config["groupCountsWhole"] = true
	}
	return nil
}

// mcpViewFetchGroupCalculation adds the calculation a board's heads show to
// fetched, and groupCounts99Plus false once they show large ones whole.
func mcpViewFetchGroupCalculation(viewType string, config, fetched map[string]any, byID map[string]notionMCPDataSourceProperty) {
	if viewType != graphViewTypeBoard {
		return
	}
	if config["groupCountsWhole"] == true {
		fetched["groupCounts99Plus"] = false
	}
	if config["groupCountsHidden"] == true {
		return
	}
	calculation, propertyID := boardGroupCalculation(config, func(id string) (string, bool) {
		property, found := byID[id]
		return property.Type, found
	})
	if calculation != "" {
		fetched["groupCalculation"] = map[string]any{"calculation": calculation, "property": byID[propertyID].Name}
	}
}
