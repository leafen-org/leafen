package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person picks a database's view for themselves, on their own browser, and
// filters, sorts and searches it for themselves until they save it for
// everyone: none of that is in the database's settings. An export of the
// current views asked for on a screen therefore names what the screen shows
// (workspaceExportViews): the view picked of each database, and what the
// person changed of a view. Without it the export took each database's first
// view: rows the person had filtered out, and properties they had hidden, went
// out with the file. An export that names none (an API's caller has no
// screen) shows each database by the view its block keeps, else its first.

// normalizeWorkspaceExportViews checks the views an export's request names.
// Views its format shows no database through, and those of an export of the
// default views, are not asked for by any screen: the first are refused, the
// second left out.
func normalizeWorkspaceExportViews(
	format string, options workspaceExportOptions, views *workspaceExportViews,
) (*workspaceExportViews, []apiErrorField) {
	if views == nil {
		return nil, nil
	}
	if !workspaceExportRendersDocuments(format) {
		return nil, []apiErrorField{{Name: "views", Problem: "not taken with format " + format}}
	}
	fields := []apiErrorField{}
	if len(views.Chosen) > maxWorkspaceExportChosenViews {
		fields = append(fields, apiErrorField{Name: "views.chosen", Problem: fmt.Sprintf("names over %d databases", maxWorkspaceExportChosenViews)})
	}
	if len(views.Own) > maxWorkspaceExportOwnViews {
		fields = append(fields, apiErrorField{Name: "views.own", Problem: fmt.Sprintf("names over %d views", maxWorkspaceExportOwnViews)})
	}
	bytes := 0
	for _, id := range slices.Sorted(maps.Keys(views.Own)) {
		own := views.Own[id]
		bytes += len(own.Sorts) + len(own.Advanced) + len(own.Quick) + len(own.QuickOrder) + len(own.Search)
		name := "views.own." + id
		for _, part := range []struct {
			name    string
			raw     json.RawMessage
			into    any
			problem string
		}{
			{"sorts", own.Sorts, &[]databaseQuerySort{}, `is a list of {"propertyId", "direction"}`},
			{"advanced", own.Advanced, &map[string]any{}, `is a view's "filterGroup", or its "filters" and "filterConjunction"`},
			{"quick", own.Quick, &map[string][]any{}, "is lists of filters by property"},
			{"quickOrder", own.QuickOrder, &[]string{}, "is a list of properties"},
		} {
			if part.raw != nil && json.Unmarshal(part.raw, part.into) != nil {
				fields = append(fields, apiErrorField{Name: name + "." + part.name, Problem: part.problem})
			}
		}
		if len([]rune(own.Search)) > maxDatabaseQuerySearchRunes {
			fields = append(fields, apiErrorField{Name: name + ".search", Problem: fmt.Sprintf("is over %d characters", maxDatabaseQuerySearchRunes)})
		}
	}
	if bytes > maxWorkspaceExportOwnViewBytes {
		fields = append(fields, apiErrorField{Name: "views.own", Problem: fmt.Sprintf("is over %d bytes", maxWorkspaceExportOwnViewBytes)})
	}
	if len(fields) > 0 || options.DefaultDatabaseViews {
		return nil, fields
	}
	return views, nil
}

// workspaceExportViewsHere are the views of an export's request that are this
// workspace's: a browser keeps the views picked in every workspace together.
// Nil when none are, so that an export naming none here is the same export
// as one naming none.
func workspaceExportViewsHere(app core.App, workspaceID string, views *workspaceExportViews) (*workspaceExportViews, error) {
	if views == nil {
		return nil, nil
	}
	ids := slices.Concat(slices.Collect(maps.Values(views.Chosen)), slices.Collect(maps.Keys(views.Own)))
	slices.Sort(ids)
	ids = slices.Compact(ids)
	here := map[string]bool{}
	for window := range slices.Chunk(ids, 500) {
		encoded, err := json.Marshal(window)
		if err != nil {
			return nil, err
		}
		found := []string{}
		if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_views}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[workspace_id]] = {:workspace}`).
			Bind(dbx.Params{"ids": string(encoded), "workspace": workspaceID}).Column(&found); err != nil {
			return nil, err
		}
		for _, id := range found {
			here[id] = true
		}
	}
	kept := &workspaceExportViews{Chosen: maps.Clone(views.Chosen), Own: maps.Clone(views.Own)}
	maps.DeleteFunc(kept.Chosen, func(blockID, viewID string) bool { return blockID == "" || !here[viewID] })
	maps.DeleteFunc(kept.Own, func(viewID string, _ workspaceExportOwnView) bool { return !here[viewID] })
	if len(kept.Chosen) == 0 && len(kept.Own) == 0 {
		return nil, nil
	}
	return kept, nil
}

// workspaceExportViewsKey is what an export's views add to the words its
// request is told apart by: nothing when it names none, as one from before
// they were asked for.
func workspaceExportViewsKey(views *workspaceExportViews) string {
	if views == nil {
		return ""
	}
	encoded, _ := json.Marshal(views)
	return "\x00" + string(encoded)
}

// sameWorkspaceExportViews is whether two exports show their databases
// alike.
func sameWorkspaceExportViews(left, right *workspaceExportViews) bool {
	return workspaceExportViewsKey(left) == workspaceExportViewsKey(right)
}

// viewConfigWithOwn is a view's settings with what one person changed of its
// filters and sorts in place of its own, part by part, as their screen shows
// them (web databasePersonalQuery.ts withOwnQuery): a part they left alone
// stays as the view keeps it now, and one they emptied is off. The search is
// the one their screen holds; a view keeps none.
func viewConfigWithOwn(config map[string]any, own workspaceExportOwnView) map[string]any {
	shown := maps.Clone(config)
	if shown == nil {
		shown = map[string]any{}
	}
	delete(shown, "search")
	if own.Search != "" {
		shown["search"] = own.Search
	}
	sorts, advanced := []any{}, map[string]any{}
	if own.Sorts != nil && json.Unmarshal(own.Sorts, &sorts) == nil {
		shown["sorts"] = sorts
	}
	if own.Advanced != nil && json.Unmarshal(own.Advanced, &advanced) == nil {
		for _, key := range []string{"filterGroup", "filters", "filterConjunction"} {
			delete(shown, key)
			if value, held := advanced[key]; held {
				shown[key] = value
			}
		}
	}
	if own.Quick != nil || own.QuickOrder != nil {
		quick := quickFiltersWithOwn(shown["quickFilters"], own)
		delete(shown, "quickFilters")
		if len(quick) > 0 {
			shown["quickFilters"] = quick
		}
	}
	return shown
}

// quickFilterKey is what a quick filter is told apart by: its property, a
// dashboard's over several sources apart from the one on its first property
// alone; a whole group kept as one, by none.
func quickFilterKey(filter any) string {
	fields, _ := filter.(map[string]any)
	propertyID, named := fields["propertyId"].(string)
	if !named {
		return ""
	}
	if _, several := fields["multiSource"].(map[string]any); several {
		return "sources:" + propertyID
	}
	return propertyID
}

func quickFiltersWithOwn(saved any, own workspaceExportOwnView) []any {
	byKey, keys := map[string][]any{}, []string{}
	put := func(key string, filters []any) {
		if _, held := byKey[key]; !held {
			keys = append(keys, key)
		}
		byKey[key] = filters
	}
	filters, _ := saved.([]any)
	for _, filter := range filters {
		key := quickFilterKey(filter)
		put(key, append(byKey[key], filter))
	}
	mine, order := map[string][]any{}, []string{}
	_ = json.Unmarshal(own.Quick, &mine)
	for _, key := range slices.Sorted(maps.Keys(mine)) {
		put(key, mine[key])
	}
	if json.Unmarshal(own.QuickOrder, &order) == nil {
		// Those saved since they moved one come after them.
		place := func(key string) int {
			if at := slices.Index(order, key); at >= 0 {
				return at
			}
			return len(order)
		}
		slices.SortStableFunc(keys, func(left, right string) int { return place(left) - place(right) })
	}
	shown := []any{}
	for _, key := range keys {
		shown = append(shown, byKey[key]...)
	}
	return shown
}
