package app

import "encoding/json"

// chartRows takes out of a Notion chart's settings the two properties it
// draws each row by (notion_view_chart_results.go), x_axis_property_id and
// y_axis_property_id, and gives them back as the one request that keeps
// them together, pointed at the imported properties: either one alone means
// nothing. A pair naming a property the import didn't bring is reported,
// and the chart then draws its rows by groups as Leafen starts one.
func (converter *notionImportViewConverter) chartRows(
	viewType string, settings map[string]any, reasons notionImportViewReasons,
) []json.RawMessage {
	if viewType != graphViewTypeChart {
		return []json.RawMessage{}
	}
	x, xGiven := settings["x_axis_property_id"]
	y, yGiven := settings["y_axis_property_id"]
	delete(settings, "x_axis_property_id")
	delete(settings, "y_axis_property_id")
	if converter.lacks(1) {
		for field, value := range map[string]any{"x_axis_property_id": x, "y_axis_property_id": y} {
			if notionImportMeaningful(field, value) {
				reasons.drop(field, notionImportIssueViewSettingOmitted, value)
			}
		}
		return []json.RawMessage{}
	}
	if _, _, rows := notionChartRowsGiven(map[string]any{"x_axis_property_id": x, "y_axis_property_id": y}); !rows {
		if xGiven && notionImportMeaningful("x_axis_property_id", x) || yGiven && notionImportMeaningful("y_axis_property_id", y) {
			reasons.add(notionImportIssueViewSettingOmitted)
		}
		return []json.RawMessage{}
	}
	request := map[string]any{"type": viewType}
	for field, value := range map[string]any{"x_axis_property_id": x, "y_axis_property_id": y} {
		own := notionImportViewReasons{}
		id, keep := converter.propertySetting(value, own, nil)
		for _, reason := range own.sorted() {
			reasons.drop(field, reason, value)
		}
		if !keep {
			return []json.RawMessage{}
		}
		request[field] = id
	}
	return []json.RawMessage{notionImportJSON(request)}
}
