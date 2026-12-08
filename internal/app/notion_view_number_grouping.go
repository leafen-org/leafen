package app

import (
	"encoding/json"
	"slices"
)

// How a number group splits its values, as Notion's views API names it and
// reads it back — a table's and a board's groups and sub-groups, a chart's
// X axis and stacked groups, and a formula's group of numbers alike (seen
// 2026-12-08 in its views API and on its screen): its group_by, "unique"
// for each value its own group (the screen's "숫자별 고유") or "range" for
// values in ranges ("범위"), "range" until said and any other refused; and
// its ranges, each as given or as its way starts it — 0, 1000 and 100 for
// each value, which the screen's range screen then starts from; 0, 0 and 1
// in ranges. A number group the screen makes reads as the screen keeps it:
// a table's or board's by its own "숫자별" (unique until "범위" is picked)
// with the screen's ranges, 0 to 1000 by 100 until set; a chart's axis or
// stacked groups the screen started or picked along numbers, a formula's of
// numbers too, say "unique" alone (seen 2026-12-08 in Chrome: a table made a
// chart, a chart from "+", an X axis, a formula X axis and stacked groups
// picked), while a chart draws each value whatever its group says.

// notionViewNumberGroupings are a number group's group_by, in the order
// Notion's refusal lists them.
var notionViewNumberGroupings = []string{"unique", "range"}

// notionViewNumberGrouping is how a number group splits, as given: "range"
// until said.
func notionViewNumberGrouping(group map[string]any) string {
	if grouping, _ := group["group_by"].(string); grouping == "unique" {
		return grouping
	}
	return "range"
}

// notionViewNumberRangeStarts are a number group's ranges until given, by
// how it splits.
func notionViewNumberRangeStarts(grouping string) []float64 {
	if grouping == "unique" {
		return []float64{0, 1000, 100}
	}
	return []float64{0, 0, 1}
}

// withNotionViewNumberGrouping writes into a number group how it splits
// and its ranges, as given, each not given as its way starts it.
func withNotionViewNumberGrouping(group, given map[string]any) {
	grouping := notionViewNumberGrouping(given)
	ranges := make([]float64, len(notionViewNumberRangeFields))
	for index, field := range notionViewNumberRangeFields {
		ranges[index] = notionViewNumberRangeStarts(grouping)[index]
		if value, ok := given[field].(float64); ok {
			ranges[index] = value
		}
	}
	group["group_by"] = grouping
	for index, field := range notionViewNumberRangeFields {
		group[field] = ranges[index]
	}
}

// notionViewNumberGroupingRefusal is Notion's refusal of a number group's
// group_by (at the path its fields hang on, "…x_axis.", fields as given);
// "" for one it takes, left out too.
func notionViewNumberGroupingRefusal(at string, fields map[string]json.RawMessage) string {
	by, given := fields["group_by"]
	var grouping string
	if !given || json.Unmarshal(by, &grouping) == nil && slices.Contains(notionViewNumberGroupings, grouping) {
		return ""
	}
	return notionBodyFault(at+"group_by", "`\"unique\"`, `\"range\"`, or `undefined`", notionViewRefusedValue(by))
}

// withNumberRanges is a table's or board's number group read back (settings:
// the view's own, a board's sub-groups') by its screen's settings: in ranges
// once "범위" is picked or the API said so, else by each value, with the
// screen's ranges, 0 to 1000 by 100 until set.
func withNumberRanges(group map[string]any, settings map[string]any) {
	ends, _ := settings["numberGroupRange"].(map[string]any)
	group["group_by"] = map[bool]string{true: "range", false: "unique"}[settings["numberGroupBy"] == "range"]
	for index, key := range []string{"start", "end", "step"} {
		value, given := ends[key].(float64)
		if !given {
			value = notionViewNumberRangeStarts("unique")[index]
		}
		group[notionViewNumberRangeFields[index]] = value
	}
}

// applyOfficialViewNumberGrouping writes how a table's or board's number
// group (settings: the view's own, a board's sub-groups' own) splits and its
// ranges, as given (withNotionViewNumberGrouping): "범위" on its screen for
// ranges, by each value else.
func applyOfficialViewNumberGrouping(group, settings map[string]any) {
	resolved := map[string]any{}
	withNotionViewNumberGrouping(resolved, group)
	if resolved["group_by"] == "range" {
		settings["numberGroupBy"] = "range"
	}
	settings["numberGroupRange"] = map[string]any{"start": resolved["range_start"], "end": resolved["range_end"], "step": resolved["range_size"]}
}

// notionViewChartRangesKey is where a chart's number axis (key
// chartGroupBy) or stacked groups (chartStackBy) keep how they split and
// their ranges, for the property they were given or picked for: as given
// through the API, with group_by and every range (a record kept before
// group_by was read has its ranges alone, in ranges); "unique" alone where
// the screen picked or started them (chartGroupingConfiguration.ts,
// viewLayoutDefaults.ts), a formula's of numbers too.
func notionViewChartRangesKey(key string) string {
	return map[string]string{"chartGroupBy": "chartAxisRanges", "chartStackBy": "chartStackRanges"}[key]
}

// applyOfficialChartNumberRanges keeps how a chart's number group by the
// property was given to split, and its ranges, forgetting any kept before.
func applyOfficialChartNumberRanges(key, id string, group, config map[string]any) {
	delete(config, notionViewChartRangesKey(key))
	if group["type"] != "number" {
		return
	}
	record := map[string]any{"property": id}
	withNotionViewNumberGrouping(record, group)
	config[notionViewChartRangesKey(key)] = record
}

// notionViewChartScreenGrouping is how a chart's axis or stacked groups by
// the property split where the screen picked or started them, which their
// group says alone; "" where the API gave them, or none is kept.
func notionViewChartScreenGrouping(config map[string]any, key, propertyID string) string {
	record, _ := config[notionViewChartRangesKey(key)].(map[string]any)
	if record["property"] != propertyID || record["group_by"] == nil {
		return ""
	}
	for _, field := range notionViewNumberRangeFields {
		if _, ranged := record[field]; ranged {
			return ""
		}
	}
	return notionViewNumberGrouping(record)
}

// withChartNumberRanges is a chart's number group by the property read
// back: as the screen picked it, or as given with its ranges, in ranges 0,
// 0 and 1 where none is kept.
func withChartNumberRanges(group map[string]any, config map[string]any, key, propertyID string) {
	if grouping := notionViewChartScreenGrouping(config, key, propertyID); grouping != "" {
		group["group_by"] = grouping
		return
	}
	record, _ := config[notionViewChartRangesKey(key)].(map[string]any)
	if record["property"] != propertyID {
		record = nil
	}
	withNotionViewNumberGrouping(group, record)
}

// officialViewGivenOtherType is the record of a table's or board's group by
// the property given as another type (typeName), kept to read it back as
// given: a number group's with how it splits and its ranges, which the
// screen's own "숫자별" leaves alone (notionViewRollupUnits).
func officialViewGivenOtherType(propertyID, typeName string, group map[string]any) map[string]any {
	given := map[string]any{"property": propertyID, "type": typeName}
	if typeName == "number" {
		withNotionViewNumberGrouping(given, group)
	}
	return given
}

// officialViewNumberSettings is what a table's or board's number group by the
// property reads back by (withNumberRanges): the split and ranges given with
// a number group given to a property of another kind, else the screen's own.
func officialViewNumberSettings(settings map[string]any, propertyID string) map[string]any {
	given, _ := settings["officialGroupType"].(map[string]any)
	if given["property"] != propertyID || given["type"] != "number" || given["group_by"] == nil {
		return settings
	}
	return map[string]any{"numberGroupBy": given["group_by"],
		"numberGroupRange": map[string]any{"start": given["range_start"], "end": given["range_end"], "step": given["range_size"]}}
}
