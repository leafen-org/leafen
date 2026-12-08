package app

import "ganigeorgiev.com/pocketbase/dbx"

// Whether a view's groups show their counts, which Notion's API doesn't give
// (seen 2026-11-30: a board's views API read was the same with its counts
// shown and hidden): the reader reads it in the person's Notion
// (notion_migration_formats_reader.js) — a board's one count for the view,
// which a person's new board shows and one made through the API doesn't,
// and another view's, which a person turns on (seen 2026-11-30).

// notionMigrationBoardAggregation is what a board's heads show, as its view
// keeps it in Notion (seen 2026-12-07 in Chrome, read in two tabs: a sum
// over a number property {"property", "aggregator": "sum"}, the earliest of
// a date's {"aggregator": "earliest_date"}, the count of all
// {"aggregator": "count"}): the calculation of the board's heads
// (mcp_view_group_calculation.go), by the table foot's names, which are
// Notion's but the count of all's. Its "enforceMaxAggregationLimit" read
// false with the count menu's "큰 수를 99+로 표시" on and off alike, so
// it says nothing of that switch, which the board keeps as it starts. A
// table's and a timeline's are their foot's, one a column, each with that
// column's own switch (notion_migration_formats_foot_calculations.go).
type notionMigrationBoardAggregation struct {
	Property   string `json:"property"`
	Aggregator string `json:"aggregator"`
	// Large counts show as 99+ under a table's or timeline's column.
	Enforce bool `json:"enforceMaxAggregationLimit"`
}

// notionMigrationApplyGroupCounts shows or hides a view's group counts as
// Notion's: a board's all at once (boardGroupSettings.tsx), another view's
// where it groups its rows; a view the reading said nothing of keeps them.
func notionMigrationApplyGroupCounts(viewType string, counts *bool, config map[string]any) {
	if counts == nil {
		return
	}
	if viewType == graphViewTypeBoard {
		delete(config, "groupCountsHidden")
		delete(config, "hiddenGroupCounts")
		delete(config, "groupCalculation")
		if !*counts {
			config["groupCountsHidden"] = true
		}
		return
	}
	delete(config, "showGroupCounts")
	if *counts {
		config["showGroupCounts"] = true
	}
}

// groupCounts shows or hides a view's group counts as Notion's, and a
// board's heads the calculation Notion's show in their place, over its
// property as imported. It gives "group_counts" for a calculation whose
// property didn't come or whose type doesn't offer it, its heads left on
// the count.
func (matcher *notionMigrationFormatsMatcher) groupCounts(view databaseViewAuthority, format notionMigrationViewFormat, config map[string]any) []string {
	notionMigrationApplyGroupCounts(view.Type, format.Counts, config)
	aggregation := format.Aggregation
	if aggregation == nil && len(format.Aggregations) > 0 {
		aggregation = &format.Aggregations[0]
	}
	if view.Type != graphViewTypeBoard || format.Counts == nil || !*format.Counts || aggregation == nil {
		return nil
	}
	if aggregation.Aggregator == "count" || aggregation.Aggregator == "" {
		return nil
	}
	byNotion, err := matcher.properties(matcher.viewDatabase(format.Database, view.DataSourceID))
	propertyID := byNotion[notionImportPropertyKey(aggregation.Property)]
	var propertyType string
	// dropped read: unread, the calculation is told as not matched and the reading lists it as left
	if err != nil || propertyID == "" || matcher.app.DB().NewQuery(`SELECT [[type]] FROM {{leafen_database_properties}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": propertyID}).Row(&propertyType) != nil || !boardGroupCalculationFits(aggregation.Aggregator, propertyType) {
		return []string{"group_counts"}
	}
	config["groupCalculation"] = map[string]any{"calculation": aggregation.Aggregator, "propertyId": propertyID}
	return nil
}
