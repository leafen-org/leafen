package app

// A group the views API gives as another type than its property's (a select
// as a text, a status as a select, a text or a formula as a number;
// officialGroupType) leaves its sort off the screen: Notion's API reads the
// given sort back while its screen sorts the groups as a new group by the
// property does — a select's or a multi-select's by hand, in names'
// character codes, a status's ascending in its own order, a text's
// alphabetically, a number's ascending (seen 2026-12-08 through its views API
// and the screen's group panel: a select given as a text, a status or a number,
// ascending, descending or by hand; a multi-select as a text; a status as a
// select or a text; a text as a number; a number as a select; a formula as a
// number — each read back as given and shown as the property's own default).

// officialViewGivenSortingKey is where a group given as another type keeps the
// sort settings its read-back goes by, in the record of how it was given.
const officialViewGivenSortingKey = "sorting"

// officialViewGivenGroupScreenSort writes the order the screen shows a group
// by a property of groupType given as another type (settings: the view's own,
// a board's sub-groups' own): an option property's by hand in its names'
// order, none kept otherwise, as a new group by it starts.
func officialViewGivenGroupScreenSort(groupType string, property notionViewProperty, none string, settings map[string]any) {
	if groupType == "select" || groupType == "multi_select" {
		settings["groupOrder"] = notionViewGroupsByName(property.Options, none)
	}
}

// officialViewGivenSorting is the sort settings a group by the property
// reads back by: those kept with a group given as another type while it
// reads as given, else sorting.
func officialViewGivenSorting(settings map[string]any, propertyID string, asGiven bool, sorting map[string]any) map[string]any {
	given, _ := settings["officialGroupType"].(map[string]any)
	kept, ok := given[officialViewGivenSortingKey].(map[string]any)
	if !asGiven || !ok || officialViewGivenGroupType(settings, propertyID) == "" {
		return sorting
	}
	return kept
}
