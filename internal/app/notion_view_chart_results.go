package app

// A chart can draw each row on its own instead of its rows by groups: a bar,
// a point or a slice a row, named by the row's value of one property and as
// tall as its value of another. The official configuration names the two
// properties, x_axis_property_id and y_axis_property_id, with no x_axis or
// y_axis; given both, a bar, line or donut chart charts its rows so, whatever
// x_axis or y_axis comes beside them, and a number chart takes neither and
// counts its rows (seen 2026-12-22). One given alone is a grouped chart's,
// which needs its x_axis. Natively the chart keeps the first property as
// what its X axis goes by (chartGroupBy) and the second as what it shows
// (chartAggregateBy), its calculation "value": each row's own value, as its
// settings name it.

// notionChartRowValue is the native calculation of a chart that draws each
// row's own value.
const notionChartRowValue = "value"

// notionChartGroupKeys are the settings of a chart's X axis that only its
// groups have, which a chart drawing each row leaves.
var notionChartGroupKeys = []string{
	"chartDateBy", "chartStatusBy", "chartGivenStartDayOfWeek", "chartFormulaGroup", "chartAxisRanges",
	"chartGroupOrder", "chartHiddenGroups", "chartGroupSort", notionChartAxisHidingKey,
}

// notionChartRowsGiven reads the two properties of a chart that draws each
// row, when a configuration gives both as words; a number chart takes none.
func notionChartRowsGiven(input map[string]any) (string, string, bool) {
	x, xGiven := input["x_axis_property_id"].(string)
	y, yGiven := input["y_axis_property_id"].(string)
	return x, y, xGiven && yGiven && x != "" && y != "" && input["chart_type"] != "number"
}

// applyOfficialChartRows writes a chart given its two properties to draw each
// row, and returns the configuration less what that leaves: its x_axis,
// y_axis and value and the two properties themselves. A configuration that
// draws its rows by groups comes back less the two properties alone.
func (scope notionViewFilterScope) applyOfficialChartRows(viewType string, input, config map[string]any) (map[string]any, error) {
	if viewType != graphViewTypeChart {
		return input, nil
	}
	rest := map[string]any{}
	for field, value := range input {
		if field != "x_axis_property_id" && field != "y_axis_property_id" {
			rest[field] = value
		}
	}
	x, y, rows := notionChartRowsGiven(input)
	if !rows {
		return rest, nil
	}
	// Each by its ID or its name, as Notion's takes either (seen 2026-12-22);
	// words naming no property are refused, where Notion's keeps them as given.
	named := func(reference string) (string, error) {
		if property, found := scope.named(reference); found {
			return property.ID, nil
		}
		return "", notionViewFilterInvalid("the view configuration property %q is invalid", reference)
	}
	xID, err := named(x)
	if err != nil {
		return nil, err
	}
	yID, err := named(y)
	if err != nil {
		return nil, err
	}
	for _, key := range notionChartGroupKeys {
		delete(config, key)
	}
	config["chartGroupBy"], config["chartAggregate"], config["chartAggregateBy"] = xID, notionChartRowValue, yID
	delete(rest, "x_axis")
	delete(rest, "y_axis")
	delete(rest, "value")
	return rest, nil
}

// officialViewChartAxes reads a chart's axes into its official
// configuration: a chart drawing each row names its two properties; a
// number chart shows one aggregate, its value, the count of its rows until
// another is chosen, as Notion's gives it; any other chart its x_axis group
// and its y_axis aggregate.
func (scope notionViewFilterScope) officialViewChartAxes(config, configuration map[string]any) {
	text := func(key string) (string, bool) {
		value, ok := config[key].(string)
		return value, ok && value != ""
	}
	groupBy, grouped := text("chartGroupBy")
	aggregator, aggregated := text("chartAggregate")
	aggregateBy, by := text("chartAggregateBy")
	if aggregator == notionChartRowValue && config["chartType"] != "number" {
		if grouped && by && scope.lists(groupBy) && scope.lists(aggregateBy) {
			configuration["x_axis_property_id"], configuration["y_axis_property_id"] = scope.viewID(groupBy), scope.viewID(aggregateBy)
		}
		return
	}
	axisKey := "y_axis"
	if config["chartType"] == "number" {
		axisKey = "value"
		configuration["value"] = map[string]any{"aggregator": "count"}
	} else if grouped {
		if group := scope.officialViewGroupBy(groupBy, config, "chartGroupBy"); group != nil {
			configuration["x_axis"] = group
		}
	}
	if aggregated && aggregator != notionChartRowValue {
		axis := map[string]any{"aggregator": aggregator}
		if by && scope.lists(aggregateBy) {
			axis["property_id"] = scope.viewID(aggregateBy)
		}
		configuration[axisKey] = axis
	}
}

// notionChartDrawsRows is whether an official chart configuration draws
// each row, naming its two properties.
func notionChartDrawsRows(configuration map[string]any) bool {
	_, rows := configuration["x_axis_property_id"]
	return rows
}
