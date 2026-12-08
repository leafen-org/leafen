package app

import "ganigeorgiev.com/pocketbase/dbx"

// A table's foot, and a timeline's table's, shows a calculation under each
// column a person picks one for, which Notion keeps as the view's
// aggregations, one a column (seen 2026-12-07 in Chrome, read in two tabs:
// {"property", "aggregator": "sum"}, {"aggregator": "count",
// "enforceMaxAggregationLimit": true}, a timeline's table's alike) and its
// views API doesn't give; the reading of the person's Notion hands them over
// (notion_migration_formats_reader.js). The run keeps each over its property
// as imported, by the foot's names, which are Notion's but the count of all's
// ("count", the foot's count_all), with that column's own "큰 수를 99+로 표시"
// switch where Notion's is on (tableLargeCounts.ts).

// footCalculations sets a table's or timeline's foot as the reading has it,
// in place of what the view showed. It gives "calculations" when one of them
// stays out — its property didn't come, or the foot doesn't offer it for the
// property's type — the rest kept.
func (matcher *notionMigrationFormatsMatcher) footCalculations(view databaseViewAuthority, format notionMigrationViewFormat, config map[string]any) []string {
	if view.Type != graphViewTypeTable && view.Type != graphViewTypeTimeline || format.Aggregations == nil {
		return nil
	}
	byNotion, err := matcher.properties(matcher.viewDatabase(format.Database, view.DataSourceID))
	calculations, switches, left := map[string]any{}, map[string]any{}, false
	for _, aggregation := range format.Aggregations {
		calculation := aggregation.Aggregator
		switch calculation {
		case "", "none":
			continue
		case "count":
			calculation = "count_all"
		}
		propertyID := byNotion[notionImportPropertyKey(aggregation.Property)]
		var propertyType string
		// dropped read: unread, the calculation stays out and the reading lists it as left
		if err != nil || propertyID == "" || matcher.app.DB().NewQuery(`SELECT [[type]] FROM {{leafen_database_properties}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": propertyID}).Row(&propertyType) != nil || !footCalculationFits(calculation, propertyType) {
			left = true
			continue
		}
		calculations[propertyID] = calculation
		if aggregation.Enforce && footCalculationCounts(calculation) {
			switches[propertyID] = true
		}
	}
	delete(config, "calculations")
	delete(config, "limitLargeCounts")
	delete(config, "limitLargeCountsBy")
	if len(calculations) > 0 {
		config["calculations"] = calculations
	}
	if len(switches) > 0 {
		config["limitLargeCountsBy"] = switches
	}
	if left {
		return []string{"calculations"}
	}
	return nil
}
