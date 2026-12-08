package app

import "maps"

// A group the views API gave in a shape the screen keeps no setting for (a
// number's ranges given to a formula or a rollup, a select given as a text;
// officialGroupType, applyOfficialViewGrouping) is read back as given only
// until a screen changes how the view looks: from then on the view reads as
// the screen groups it, as Notion's (seen 2026-12-08 through its views API in
// two tabs: a formula's and a rollup's number ranges and a select given as a
// text each gone once the screen changed the group's sort, its empty groups
// or the columns shown — a formula's then read as the screen's own, a
// rollup's as no group, a select's as a select's — and kept through a filter
// or a sort saved for everyone or taken away, and a page reload).

// viewQueryKeys are a view's settings that leave its look alone: which rows
// it shows and the order they come in.
var viewQueryKeys = map[string]bool{
	"filterGroup": true, "filters": true, "quickFilters": true, "sorts": true, "rowOrder": true,
}

// viewLookKey is whether a screen's change to the setting changes how the
// view looks.
func viewLookKey(key string) bool {
	return key != "officialGroupType" && !viewQueryKeys[key]
}

// dropOfficialViewGivenGroups lets a view's group and a board's sub-group
// read as the screen keeps them (config is the merged settings, changed in place).
func dropOfficialViewGivenGroups(config map[string]any) {
	delete(config, "officialGroupType")
	if sub, ok := config["subGroup"].(map[string]any); ok {
		if _, given := sub["officialGroupType"]; given {
			sub = maps.Clone(sub)
			delete(sub, "officialGroupType")
			config["subGroup"] = sub
		}
	}
}
