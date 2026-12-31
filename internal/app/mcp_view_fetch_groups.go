package app

import "slices"

// What fetch reads back of a view's groups, as configure sets them
// (mcp_view_configure_groups.go): in groupBy, and a board's sub-groups in
// subGroupBy, the order given by hand (groupOrder) and the groups hidden
// (hiddenGroups); beside them what only Leafen's configure sets — whether the
// groups show their counts, or the calculation a board's heads show in their
// place, and whether those show large ones as 99+
// (mcp_view_group_calculation.go), and whether a board colors its columns,
// each named as the directive that sets it; and the properties a gallery wraps, as Notion's
// fetch lists them once WRAP PROPERTIES is on (seen 2026-11-16: every
// property of its list, the shown ones first). A view never given them reads
// as Notion's does (2026-11-16: an agent's GROUPS, HIDE GROUPS, GROUP COUNTS
// and COLOR COLUMNS answered success and read back nothing).

// mcpViewFetchGroupSettings adds a grouped view's group settings to fetched.
func mcpViewFetchGroupSettings(
	viewType string, config, fetched map[string]any, byID map[string]notionMCPDataSourceProperty,
) {
	mcpViewFetchGroupCalculation(viewType, config, fetched, byID)
	id, _ := config["groupBy"].(string)
	property, grouped := byID[id]
	if !grouped {
		return
	}
	if group, ok := fetched["groupBy"].(map[string]any); ok {
		mcpViewFetchGroupLists(config, group, property)
	}
	// A board's sub-groups keep the same under subGroup.
	if sub, found := byID[mcpString(config["subGroupBy"])]; found && viewType == graphViewTypeBoard {
		settings, _ := config["subGroup"].(map[string]any)
		group := map[string]any{
			"property": sub.Name, "propertyType": mcpNotionPropertyType(sub.Type),
			"hideEmptyGroups": viewHidesEmptyGroups(viewType, sub.Type, settings, true),
		}
		mcpViewFetchGroupLists(settings, group, sub)
		fetched["subGroupBy"] = group
	}
	switch {
	case viewType == graphViewTypeBoard && config["groupCountsHidden"] == true:
		fetched["groupCounts"] = false
	case viewType != graphViewTypeBoard && config["showGroupCounts"] == true:
		fetched["groupCounts"] = true
	}
	if viewType == graphViewTypeBoard && config["boardColumnColors"] == false {
		fetched["colorColumns"] = false
	}
}

// mcpViewFetchGroupLists adds to a grouping read back its groups' order given
// by hand and the ones it hides, by their names.
func mcpViewFetchGroupLists(settings, group map[string]any, property notionMCPDataSourceProperty) {
	names := mcpGroupNames(property)
	named := func(raw any) []string {
		listed := []string{}
		for _, item := range mcpAnySlice(raw) {
			key, _ := item.(string)
			if name, known := names[key]; known && !slices.Contains(listed, name) {
				listed = append(listed, name)
			}
		}
		return listed
	}
	if settings["groupSort"] == "manual" {
		if order := named(settings["groupOrder"]); len(order) > 0 {
			group["groupOrder"] = order
		}
	}
	if hidden := named(settings["hiddenGroups"]); len(hidden) > 0 {
		group["hiddenGroups"] = hidden
	}
}

// mcpGroupNames names a property's groups by their keys, as GROUPS takes
// them: its options, a status's groups too, and NO VALUE.
func mcpGroupNames(property notionMCPDataSourceProperty) map[string]string {
	names := map[string]string{mcpBoardNoValueGroup: "NO VALUE", mcpTableNoValueGroup: "NO VALUE"}
	for _, key := range []string{"options", "statusGroups"} {
		for _, raw := range mcpAnySlice(property.Config[key]) {
			entry, _ := raw.(map[string]any)
			id, _ := entry["id"].(string)
			name, _ := entry["name"].(string)
			if id != "" && name != "" {
				names[id] = name
			}
		}
	}
	return names
}

// mcpGalleryWrappedProperties are the properties a gallery wraps: every one
// it lists, the shown ones first, once WRAP PROPERTIES is on.
func mcpGalleryWrappedProperties(config map[string]any, shown []string, ids []string, byID map[string]notionMCPDataSourceProperty) []string {
	wrapped := []string{}
	if config["wrap"] != true {
		return wrapped
	}
	wrapped = append(wrapped, shown...)
	for _, id := range ids {
		property := byID[id]
		if mcpDatabasePropertyShown(property.Type) && !slices.Contains(wrapped, property.Name) {
			wrapped = append(wrapped, property.Name)
		}
	}
	return wrapped
}
