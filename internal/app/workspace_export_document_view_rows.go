package app

import (
	"encoding/json"
	"slices"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A view's table in an export holds the rows its screen shows the person
// exporting, in the order it shows them: what a filter, a hidden group or a
// search leaves out there is left out of the file, which goes to people who
// never see the screen. So the rules are the screen's, where they are looser
// than a query's too: a filter or a sort by a property that is gone, or that
// its kind doesn't take, is passed over (web queryFilterMatch.ts), rather
// than the whole view with it, which had every row go out.

// loadViewSettings reads what the database views of the export show the
// person exporting them: a linked database's own view asked for alone, what
// the person changed of a view for themselves, the views closed to them, and
// what their screen's filters and orders go by.
func (document *workspaceExportDocument) loadViewSettings(app core.App) error {
	if err := document.loadLinkedDatabaseViews(app); err != nil {
		return err
	}
	if views := document.Payload.Views; views != nil {
		for id, own := range views.Own {
			if view := document.Views[id]; view != nil {
				view.Config = viewConfigWithOwn(view.Config, own)
			}
		}
	}
	sight, err := settingsSightFor(app, document.Principal)
	if err != nil {
		return err
	}
	for _, id := range workspaceExportSortedKeys(document.Views) {
		view := document.Views[id]
		config, uses, _, err := sight.viewConfig(view.DataSourceID, view.Config)
		if err != nil {
			return err
		}
		view.Config, view.Closed = config, uses
	}
	sources, err := json.Marshal(workspaceExportSortedKeys(document.DataSources))
	if err != nil {
		return err
	}
	nested := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[data_source_id]] FROM {{leafen_database_task_features}}
		WHERE [[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))
			AND COALESCE(json_extract([[subitems_json]], '$.enabled'), 0) = 1
	`).Bind(dbx.Params{"sources": string(sources)}).Column(&nested); err != nil {
		return err
	}
	document.Subitems = map[string]bool{}
	for _, id := range nested {
		document.Subitems[id] = true
	}
	preferences, err := loadAccountDisplayPreferences(app, document.Principal)
	if err != nil {
		return err
	}
	if preferences.WeekStartsOnMonday {
		document.WeekStart = time.Monday
	}
	document.Sprints = newDatabaseRelativeSprints(app)
	document.TextOrder = newDatabaseReaderTextOrder(document.Language)
	return nil
}

// loadLinkedDatabaseViews reads the views of a linked database exported on
// its own, which stand on a page the export doesn't hold.
func (document *workspaceExportDocument) loadLinkedDatabaseViews(app core.App) error {
	linked := document.Payload.LinkedView
	if linked == nil || linked.ViewID == "" {
		return nil
	}
	views := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		ContainerID  string `db:"container_id"`
		Type         string `db:"type"`
		Name         string `db:"name"`
		Position     string `db:"position"`
		Config       string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[data_source_id]], [[container_id]], [[type]], [[name]], [[position]], [[config]]
		FROM {{leafen_database_views}}
		WHERE [[container_id]] = (SELECT [[container_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:view})
			AND [[workspace_id]] = {:workspace} AND [[page_id]] = {:page}
		ORDER BY [[position]], [[id]]
	`).Bind(dbx.Params{"view": linked.ViewID, "workspace": document.WorkspaceID, "page": linked.PageID}).All(&views); err != nil {
		return err
	}
	if len(views) == 0 {
		return nil
	}
	document.Linked = &workspaceExportDocContainer{ID: views[0].ContainerID, PageID: linked.PageID, Kind: databaseContainerKindLinked}
	for _, stored := range views {
		view := &workspaceExportDocView{
			ID: stored.ID, DataSourceID: stored.DataSourceID, ContainerID: stored.ContainerID, Type: stored.Type,
			Name: stored.Name, Position: stored.Position, Config: map[string]any{},
		}
		if err := json.Unmarshal([]byte(stored.Config), &view.Config); err != nil {
			return err
		}
		document.Views[view.ID] = view
		document.Linked.ViewIDs = append(document.Linked.ViewIDs, view.ID)
		if !slices.Contains(document.Linked.DataSourceIDs, view.DataSourceID) {
			document.Linked.DataSourceIDs = append(document.Linked.DataSourceIDs, view.DataSourceID)
		}
	}
	return nil
}

// viewPageID is the page a view stands on, which a filter by "this page"
// means.
func (document *workspaceExportDocument) viewPageID(view *workspaceExportDocView) string {
	if container := document.Containers[view.ContainerID]; container != nil {
		return container.PageID
	}
	if document.Linked != nil && document.Linked.ID == view.ContainerID {
		return document.Linked.PageID
	}
	if source := document.DataSources[view.DataSourceID]; source != nil {
		return source.PageID
	}
	return ""
}

// viewRows are the rows a view shows, in its order: those of its source its
// filters and search keep, with the sub-items around them it shows, less
// those whose every group it hides. A view closed to the person exporting
// shows none, as its screen tells them.
func (document *workspaceExportDocument) viewRows(dataSourceID string, view *workspaceExportDocView) []*workspaceExportDocRow {
	if view.Closed {
		return []*workspaceExportDocRow{}
	}
	active := []*workspaceExportDocRow{}
	for _, row := range document.Rows[dataSourceID] {
		if !row.Archived {
			active = append(active, row)
		}
	}
	rows := document.subitemsShown(view, active, func(config map[string]any) []*workspaceExportDocRow {
		return document.rowsKept(dataSourceID, view, config, active)
	})
	return document.withoutHiddenGroups(view, document.dashboardKeeps(view, rows))
}

// rowsKept are the rows a view's settings keep of those given, in the order
// they put them. Formulas and rollups are the values the export computed.
// Settings that can't be read keep none: a row nobody can say the view shows
// stays out of the file.
func (document *workspaceExportDocument) rowsKept(
	dataSourceID string, view *workspaceExportDocView, config map[string]any, rows []*workspaceExportDocRow,
) []*workspaceExportDocRow {
	context, ok := document.queryContext(dataSourceID)
	encoded, err := json.Marshal(config)
	if !ok || err != nil {
		return nil
	}
	pageID := document.viewPageID(view)
	raw := databaseViewConfigOnPage(string(encoded), pageID)
	request, ok := databaseViewRequestAsShown(raw, context)
	if !ok {
		return nil
	}
	request.DataSourceID, request.TimeZone = dataSourceID, document.exportLocation().String()
	context.NaturalOrder, context.Sprints, context.TextOrder = parseDatabaseNaturalOrder(raw), document.Sprints, document.TextOrder
	// A view's days ("오늘", "지난 주") are the exporter's, as its cells' are
	// their viewer's in the app.
	plan, err := compileDatabaseQueryPlan(request, context)
	if err != nil {
		return nil
	}
	plan.WeekStart = document.WeekStart
	dependencies := document.queryRows()
	type ranked struct {
		row *workspaceExportDocRow
		key string
	}
	accepted := []ranked{}
	for _, row := range rows {
		evaluated, ok, err := evaluateDatabaseQueryRow(
			dependencies[row.ID], dependencies, document.computedValues(row), context, plan, document.Principal, pageID,
		)
		if err == nil && ok {
			accepted = append(accepted, ranked{row: row, key: evaluated.SortKey})
		}
	}
	sort.SliceStable(accepted, func(left, right int) bool {
		if accepted[left].key != accepted[right].key {
			return accepted[left].key < accepted[right].key
		}
		return accepted[left].row.ID < accepted[right].row.ID
	})
	kept := make([]*workspaceExportDocRow, len(accepted))
	for index, item := range accepted {
		kept[index] = item.row
	}
	return kept
}

// databaseViewRequestAsShown is a view's filters, sorts and search as a
// query that keeps the rows its screen does: what the screen passes over —
// a rule by a property its database doesn't have, or one its kind doesn't
// take — is left out, where a query is refused for it. False for settings
// that can't be read.
func databaseViewRequestAsShown(raw string, context databaseQueryContext) (databaseQueryRequest, bool) {
	known, checkboxes := make([]string, 0, len(context.Properties)), map[string]bool{}
	for _, property := range context.Properties {
		known = append(known, property.ID)
		checkboxes[property.ID] = property.Type == graphValueTypeCheckbox
	}
	group, sorts, search, err := databaseViewQueryTerms(raw, known, checkboxes)
	if err != nil {
		return databaseQueryRequest{}, false
	}
	group = pruneDatabaseQueryFilterGroup(databaseQueryFilterGroupWithin(group, 1), func(filter databaseQueryFilter) bool {
		one := &databaseQueryFilterGroup{Conjunction: databaseQueryConjunctionAnd, Filters: []databaseQueryFilter{filter}}
		if !databaseViewRuleThere(filter, context.PropertiesByID[filter.PropertyID]) {
			return false
		}
		return databaseQueryFilterAwaitsValue(filter) || validateDatabaseQueryFilterGroup(one, context.PropertiesByID) == nil
	})
	sorts = slices.DeleteFunc(slices.Clone(sorts), func(sort databaseQuerySort) bool {
		_, ok := context.PropertiesByID[sort.PropertyID]
		return !ok || !slices.Contains([]string{"asc", "desc", databaseQuerySortAscending, databaseQuerySortDescending}, sort.Direction)
	})
	return databaseQueryRequest{FilterGroup: group, Sorts: sorts, Search: search}, true
}

// viewSubitems is a view's sub-item option: how they show, and what its
// filters are read by (web subitemFilterScope.ts).
func viewSubitems(config map[string]any) (mode, scope string) {
	mode, scope = "show", "parents"
	option, _ := config["subtasks"].(map[string]any)
	if given := mapString(option, "displayMode"); slices.Contains([]string{"disabled", "flattened", "hidden"}, given) {
		mode = given
	}
	if given := mapString(option, "filterScope"); given == "parents_and_subitems" || given == "subitems" {
		scope = given
	}
	return mode, scope
}

// subitemsShown are the rows a view shows of a database whose sub-items are
// on, as read gives them with its settings: nested, a filtered view shows
// each kept top row with all its sub-items, or each kept row or sub-item with
// those holding it; flattened, the kept rows its option names; and a board's,
// gallery's or calendar's cards are the top rows unless flattened.
func (document *workspaceExportDocument) subitemsShown(
	view *workspaceExportDocView, rows []*workspaceExportDocRow, read func(map[string]any) []*workspaceExportDocRow,
) []*workspaceExportDocRow {
	held := slices.ContainsFunc(rows, func(row *workspaceExportDocRow) bool { return row.ParentRowID != "" })
	if !held || !document.Subitems[view.DataSourceID] {
		return read(view.Config)
	}
	mode, scope := viewSubitems(view.Config)
	cards := slices.Contains([]string{"board", "gallery", "calendar"}, view.Type)
	shown := subitemsInScope(read, view.Config, mode, scope)
	if !cards && mode == "show" {
		return subitemsUnderParents(shown)
	}
	if !cards || mode == "disabled" || mode == "flattened" && scope == "parents_and_subitems" {
		return shown
	}
	subitemsAlone := mode == "flattened" && scope == "subitems"
	return slices.DeleteFunc(shown, func(row *workspaceExportDocRow) bool { return (row.ParentRowID != "") != subitemsAlone })
}

// subitemsUnderParents puts each sub-item right after the row holding it, as
// a table that nests them shows them opened: the place a sub-item keeps is
// one among its parent's, not among the view's rows.
func subitemsUnderParents(rows []*workspaceExportDocRow) []*workspaceExportDocRow {
	here, under := map[string]bool{}, map[string][]*workspaceExportDocRow{}
	for _, row := range rows {
		here[row.ID] = true
	}
	waiting := []*workspaceExportDocRow{}
	for _, row := range slices.Backward(rows) {
		if here[row.ParentRowID] {
			under[row.ParentRowID] = append(under[row.ParentRowID], row)
		} else {
			waiting = append(waiting, row)
		}
	}
	nested, placed := make([]*workspaceExportDocRow, 0, len(rows)), map[string]bool{}
	for len(waiting) > 0 {
		row := waiting[len(waiting)-1]
		waiting = waiting[:len(waiting)-1]
		if placed[row.ID] {
			continue
		}
		placed[row.ID] = true
		nested = append(nested, row)
		waiting = append(waiting, under[row.ID]...)
	}
	// Rows holding one another in a ring have no top row; they still show.
	for _, row := range rows {
		if !placed[row.ID] {
			nested = append(nested, row)
		}
	}
	return nested
}

// subitemsInScope is readScopedRows (web subitemFilterScope.ts).
func subitemsInScope(
	read func(map[string]any) []*workspaceExportDocRow, config map[string]any, mode, scope string,
) []*workspaceExportDocRow {
	without := func(keys ...string) map[string]any {
		rest := make(map[string]any, len(config))
		for key, value := range config {
			if !slices.Contains(keys, key) {
				rest[key] = value
			}
		}
		return rest
	}
	ordered := read(without("filterGroup", "filters", "quickFilters", "search"))
	if mapString(config, "search") == "" || mode != "show" || scope != "parents_and_subitems" {
		return subitemsAround(ordered, read(config), mode, scope)
	}
	// Each top row the search finds a row under, or finds itself, with the
	// rows the filter shows under it.
	filtered := subitemsAround(ordered, read(without("search")), mode, scope)
	byID := map[string]*workspaceExportDocRow{}
	for _, row := range filtered {
		byID[row.ID] = row
	}
	topOf := func(row *workspaceExportDocRow) string {
		for steps := 0; byID[row.ParentRowID] != nil && steps <= len(filtered); steps++ {
			row = byID[row.ParentRowID]
		}
		return row.ID
	}
	found := map[string]bool{}
	for _, row := range read(config) {
		if byID[row.ID] != nil {
			found[topOf(row)] = true
		}
	}
	return slices.DeleteFunc(filtered, func(row *workspaceExportDocRow) bool { return !found[topOf(row)] })
}

// subitemsAround is scopeFilteredSubitems (web subitemFilterScope.ts).
func subitemsAround(ordered, kept []*workspaceExportDocRow, mode, scope string) []*workspaceExportDocRow {
	byID, children := map[string]*workspaceExportDocRow{}, map[string][]*workspaceExportDocRow{}
	for _, row := range ordered {
		byID[row.ID] = row
	}
	top := func(row *workspaceExportDocRow) bool { return byID[row.ParentRowID] == nil }
	for _, row := range ordered {
		if !top(row) {
			children[row.ParentRowID] = append(children[row.ParentRowID], row)
		}
	}
	shown := map[string]bool{}
	for _, row := range kept {
		if byID[row.ID] == nil {
			continue
		}
		switch {
		case mode == "show" && scope == "parents":
			if !top(row) {
				continue
			}
			for queue := []*workspaceExportDocRow{row}; len(queue) > 0; queue = queue[1:] {
				if !shown[queue[0].ID] {
					shown[queue[0].ID] = true
					queue = append(queue, children[queue[0].ID]...)
				}
			}
		case mode == "show":
			if scope == "subitems" && top(row) {
				continue
			}
			for above := row; above != nil && !shown[above.ID]; above = byID[above.ParentRowID] {
				shown[above.ID] = true
			}
		case mode == "hidden", mode == "flattened" && scope == "parents":
			shown[row.ID] = shown[row.ID] || top(row)
		case mode == "flattened" && scope == "subitems":
			shown[row.ID] = shown[row.ID] || !top(row)
		default:
			shown[row.ID] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(ordered), func(row *workspaceExportDocRow) bool { return !shown[row.ID] })
}

// queryRows gives every exported row in the shape the query rules read,
// built once.
func (document *workspaceExportDocument) queryRows() map[string]storedDatabaseQueryRow {
	if document.QueryRows != nil {
		return document.QueryRows
	}
	document.QueryRows = make(map[string]storedDatabaseQueryRow, len(document.RowByID))
	for id, row := range document.RowByID {
		values := make(map[string]graphRowValue, len(row.Values))
		for propertyID, raw := range row.Values {
			wrapper, _ := raw.(map[string]any)
			encoded, err := json.Marshal(wrapper["value"])
			if err != nil {
				continue
			}
			valueType, _ := wrapper["type"].(string)
			values[propertyID] = graphRowValue{Type: valueType, Value: encoded}
		}
		document.QueryRows[id] = storedDatabaseQueryRow{
			ID: id, Position: row.Position, Values: values, Computed: map[string]databaseComputedValue{},
			RowCreated: row.RowCreated, Created: row.Created, Updated: row.Updated,
			CreatedBy: row.CreatedBy, LastEditedBy: row.LastEditedBy,
		}
	}
	return document.QueryRows
}
