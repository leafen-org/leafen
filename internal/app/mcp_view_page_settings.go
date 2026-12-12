package app

import (
	"slices"
	"strconv"
)

// The settings a view's menus keep beside its filters, sorts and groups,
// which an agent sets as a person does on the screen: whether its pages show
// their icons (the layout menu's and a table's title column's "페이지 아이콘
// 표시"), how many it first loads ("처음 불러오기"), and a table's status
// columns shown as checkboxes (a status column's "다음과 같이 표시", the
// API's status_show_as). Each reads back on fetch, named as the directive
// that sets it, once it isn't the view's own default.

// mcpViewPageIconTypes are the layouts whose pages show their icons, as
// their layout menus offer the switch (a chart, form or dashboard shows no
// pages).
var mcpViewPageIconTypes = []string{graphViewTypeTable, graphViewTypeBoard, graphViewTypeGallery, graphViewTypeList,
	graphViewTypeCalendar, graphViewTypeFeed, graphViewTypeTimeline, graphViewTypeMap}

// mcpViewLoadLimitTypes are the layouts that load their pages a batch at a
// time, and mcpViewLoadLimits the batches their menus offer.
var (
	mcpViewLoadLimitTypes = []string{graphViewTypeTable, graphViewTypeBoard, graphViewTypeGallery, graphViewTypeList,
		graphViewTypeCalendar, graphViewTypeFeed, graphViewTypeTimeline, graphViewTypeChart, graphViewTypeMap}
	mcpViewLoadLimits = []string{"10", "25", "50", "100"}
)

// pageSetting reads PAGE ICONS true|false, LOAD LIMIT 10|25|50|100 and
// STATUS "Property" AS CHECKBOX|SELECT.
func (change *mcpViewConfigure) pageSetting(words *mcpViewWords) (bool, error) {
	switch {
	case words.keyword("PAGE", "ICONS"):
		if err := change.only("PAGE ICONS", mcpViewPageIconTypes...); err != nil {
			return true, err
		}
		shown, ok := words.oneOf("true", "false")
		if !ok {
			return true, change.unreadable("PAGE ICONS", "PAGE ICONS true or false")
		}
		// Hidden is the setting; shown is the view's default, kept as nothing.
		delete(change.config, "showPageIcons")
		if shown == "false" {
			change.config["showPageIcons"] = false
		}
		return true, nil
	case words.keyword("LOAD", "LIMIT"):
		if err := change.only("LOAD LIMIT", mcpViewLoadLimitTypes...); err != nil {
			return true, err
		}
		raw, ok := words.oneOf(mcpViewLoadLimits...)
		if !ok {
			return true, change.unreadable("LOAD LIMIT", "LOAD LIMIT 10, 25, 50 or 100")
		}
		limit, _ := strconv.Atoi(raw)
		change.config["initialLoadLimit"] = limit
		return true, nil
	case words.keyword("STATUS"):
		return true, change.statusShownAs(words)
	}
	return false, nil
}

// statusShownAs shows a table's status columns as checkboxes, or as their
// options again; the other columns keep theirs.
func (change *mcpViewConfigure) statusShownAs(words *mcpViewWords) error {
	const form = `STATUS "Property" AS CHECKBOX or SELECT`
	if err := change.only("STATUS … AS", graphViewTypeTable); err != nil {
		return err
	}
	names, ok := words.names()
	if ok {
		ok = words.keyword("AS")
	}
	shown := ""
	if ok {
		shown, ok = words.oneOf("checkbox", "select")
	}
	if !ok {
		return change.unreadable("STATUS", form)
	}
	checkboxes := []string{}
	for _, raw := range mcpAnySlice(change.config["statusCheckboxColumns"]) {
		if id, _ := raw.(string); id != "" && !slices.Contains(checkboxes, id) {
			checkboxes = append(checkboxes, id)
		}
	}
	for _, name := range names {
		property, err := change.property(name)
		if err != nil {
			return err
		}
		if property.NativeType != graphValueTypeStatus {
			return mcpInvalid("configure: STATUS … AS shows a status property as a checkbox or its options; %q is %s", name, property.OfficialType)
		}
		checkboxes = slices.DeleteFunc(checkboxes, func(id string) bool { return id == property.ID })
		if shown == "checkbox" {
			checkboxes = append(checkboxes, property.ID)
		}
	}
	delete(change.config, "statusCheckboxColumns")
	if len(checkboxes) > 0 {
		change.config["statusCheckboxColumns"] = checkboxes
	}
	return nil
}

// mcpViewFetchPageSettings adds to fetched what pageSetting sets, where it
// isn't the view's default: pageIcons false, loadLimit and statusShowAs
// {"Property": "checkbox"}.
func mcpViewFetchPageSettings(
	viewType string, config, fetched map[string]any, byID map[string]notionMCPDataSourceProperty,
) {
	if config["showPageIcons"] == false && slices.Contains(mcpViewPageIconTypes, viewType) {
		fetched["pageIcons"] = false
	}
	limit := -1
	switch kept := config["initialLoadLimit"].(type) {
	case float64:
		if kept == float64(int(kept)) {
			limit = int(kept)
		}
	case int:
		limit = kept
	}
	if slices.Contains(mcpViewLoadLimitTypes, viewType) && slices.Contains(mcpViewLoadLimits, strconv.Itoa(limit)) {
		fetched["loadLimit"] = limit
	}
	if viewType != graphViewTypeTable {
		return
	}
	shown := map[string]any{}
	for _, raw := range mcpAnySlice(config["statusCheckboxColumns"]) {
		id, _ := raw.(string)
		if property, known := byID[id]; known && property.Type == graphValueTypeStatus {
			shown[property.Name] = "checkbox"
		}
	}
	if len(shown) > 0 {
		fetched["statusShowAs"] = shown
	}
}
