package app

import (
	"encoding/json"
	"slices"
	"strings"
)

// A dashboard shows its widgets, each a view of its own, and the
// dashboard's own filters over them all. An export of one writes what it
// shows: each widget's rows and columns, named as the widget is, in the
// dashboard's order. The dashboard's first source written as a plain table
// instead had every row and property go out, those its widgets leave out too.
//
// In Markdown & CSV a source's own CSV is its first widget's, and each
// further widget has a CSV beside it. A source none of the widgets shows has
// no rows.

const workspaceExportDashboardType = "dashboard"

// containerDashboard is the dashboard a database block shows, nil for a
// block showing any other view.
func (document *workspaceExportDocument) containerDashboard(container *workspaceExportDocContainer) *workspaceExportDocView {
	shown := document.Views[document.currentViewID(container)]
	if shown == nil || !slices.Contains(container.ViewIDs, shown.ID) || workspaceExportDashboardWidget(shown) {
		shown = nil
		for _, id := range container.ViewIDs {
			if view := document.Views[id]; view != nil && !workspaceExportDashboardWidget(view) {
				shown = view
				break
			}
		}
	}
	if shown == nil || shown.Type != workspaceExportDashboardType {
		return nil
	}
	return shown
}

// dashboardWidgets are a dashboard's widgets the export holds the source of,
// in its order.
func (document *workspaceExportDocument) dashboardWidgets(dashboard *workspaceExportDocView) []*workspaceExportDocView {
	widgets := []*workspaceExportDocView{}
	rows, _ := dashboard.Config["dashboardRows"].([]any)
	for _, raw := range rows {
		row, _ := raw.([]any)
		for _, id := range workspaceExportStrings(row) {
			view := document.Views[id]
			if view != nil && mapString(view.Config, "dashboardViewId") == dashboard.ID && document.DataSources[view.DataSourceID] != nil &&
				!slices.Contains(widgets, view) {
				widgets = append(widgets, view)
			}
		}
	}
	return widgets
}

// dashboardSourceView is the view a source goes out by where its database
// shows a dashboard: its first widget there, or one that shows nothing.
func (document *workspaceExportDocument) dashboardSourceView(dashboard *workspaceExportDocView, dataSourceID string) *workspaceExportDocView {
	for _, widget := range document.dashboardWidgets(dashboard) {
		if widget.DataSourceID == dataSourceID {
			return widget
		}
	}
	return &workspaceExportDocView{ID: dashboard.ID + "/" + dataSourceID, DataSourceID: dataSourceID, Closed: true, Config: map[string]any{}}
}

// dashboardKeeps are the rows a widget shows that its dashboard's own filters
// keep: a filter over several sources is read by the source's own property
// (web dashboardFilter.ts dashboardKeptRowIds).
func (document *workspaceExportDocument) dashboardKeeps(widget *workspaceExportDocView, rows []*workspaceExportDocRow) []*workspaceExportDocRow {
	dashboard := document.Views[mapString(widget.Config, "dashboardViewId")]
	if dashboard == nil || len(rows) == 0 {
		return rows
	}
	if dashboard.Closed {
		return nil
	}
	config := map[string]any{}
	for _, key := range []string{"filterGroup", "filters", "filterConjunction"} {
		if value, held := dashboard.Config[key]; held {
			config[key] = value
		}
	}
	quick, saved := []any{}, []any(nil)
	saved, _ = dashboard.Config["quickFilters"].([]any)
	for _, filter := range saved {
		if own := document.filterForSource(filter, widget.DataSourceID); own != nil {
			quick = append(quick, own)
		}
	}
	if config["quickFilters"] = quick; len(quick) == 0 {
		delete(config, "quickFilters")
	}
	if len(config) == 0 {
		return rows
	}
	kept := map[string]bool{}
	for _, row := range document.rowsKept(widget.DataSourceID, widget, config, rows) {
		kept[row.ID] = true
	}
	return slices.DeleteFunc(slices.Clone(rows), func(row *workspaceExportDocRow) bool { return !kept[row.ID] })
}

// filterForSource is a dashboard's filter as one source reads it: by the
// property of its own the filter names, a choice's options by their names,
// as its first property's go by other ids; nil where it names none of the
// source's.
func (document *workspaceExportDocument) filterForSource(raw any, dataSourceID string) any {
	filter, _ := raw.(map[string]any)
	several, _ := filter["multiSource"].(map[string]any)
	ids, listed := several["propertyIds"].([]any)
	if !listed {
		return raw
	}
	first := mapString(filter, "propertyId")
	if len(ids) == 0 {
		return nil
	}
	for _, id := range append([]string{first}, workspaceExportStrings(ids)...) {
		for _, property := range document.Properties[dataSourceID] {
			if property.ID != id {
				continue
			}
			if id == first {
				return raw
			}
			own := map[string]any{}
			for key, value := range filter {
				own[key] = value
			}
			own["propertyId"] = id
			if named := document.property(first); named != nil {
				// One whose option is gone isn't there for any of its sources.
				value, _ := json.Marshal(filter["value"])
				config, _ := json.Marshal(named.Config)
				if !databaseViewRuleThere(databaseQueryFilter{Operator: mapString(filter, "operator"), Value: value},
					storedDatabaseQueryProperty{Type: named.Type, Config: string(config)}) {
					return nil
				}
				own["value"] = document.optionsOfSameName(filter["value"], named, property)
			}
			return own
		}
	}
	return nil
}

// optionsOfSameName is a filter's value with the options and status groups of
// one property as those of the same names another has.
func (document *workspaceExportDocument) optionsOfSameName(value any, from, to *workspaceExportDocProperty) any {
	switch from.Type {
	case graphValueTypeSelect, graphValueTypeMultiSelect, graphValueTypeStatus:
	default:
		return value
	}
	named := func(property *workspaceExportDocProperty, by, want, give string) string {
		for _, list := range []string{"options", "statusGroups"} {
			items, _ := property.Config[list].([]any)
			for _, item := range items {
				fields, _ := item.(map[string]any)
				if strings.EqualFold(mapString(fields, by), want) && want != "" {
					return mapString(fields, give)
				}
			}
		}
		return ""
	}
	one := func(item any) any {
		id, ok := item.(string)
		name := named(from, "id", id, "name")
		if gone, was := goneOptionNamed(from.Config, id); was && name == "" {
			name = gone
		}
		if !ok || name == "" {
			return item
		}
		if own := named(to, "name", name, "id"); own != "" {
			return own
		}
		return name
	}
	items, several := value.([]any)
	if !several {
		return one(value)
	}
	mapped := make([]any, len(items))
	for index, item := range items {
		mapped[index] = one(item)
	}
	return mapped
}

// dashboardHTML writes a dashboard as its widgets' tables, each under its own
// name.
func (renderer *workspaceExportRenderer) dashboardHTML(dashboard *workspaceExportDocView, id string) string {
	var builder strings.Builder
	document := renderer.document
	for _, widget := range document.dashboardWidgets(dashboard) {
		title := strings.TrimSpace(widget.Name)
		if source := document.DataSources[widget.DataSourceID]; title == "" && source != nil {
			title = source.Title
		}
		builder.WriteString(`<div ` + id + `class="collection-content" dir="ltr"><h4 class="collection-title">` + workspaceExportEscape(title) + `</h4>` +
			renderer.databaseHTML(widget.DataSourceID, "", document.viewTable(widget.DataSourceID, widget), false) + "</div>")
		// One block is named once.
		id = ""
	}
	return builder.String()
}

// placeWidgets gives each widget of a dashboard a CSV of its own beside its
// database's, but for each source's first, whose CSV is the source's.
func (document *workspaceExportDocument) placeWidgets(container *workspaceExportDocContainer, folder, extension, untitled string) {
	dashboard := document.containerDashboard(container)
	if dashboard == nil || extension != ".md" {
		return
	}
	written := map[string]bool{}
	if container.CSVPath != "" {
		// A linked database writes one source's CSV as its own.
		for _, dataSourceID := range container.DataSourceIDs {
			written[dataSourceID] = dataSourceID != document.linkedViewSource(container)
		}
	}
	for _, widget := range document.dashboardWidgets(dashboard) {
		if !written[widget.DataSourceID] {
			written[widget.DataSourceID] = true
			continue
		}
		widget.CSVPath = workspaceExportFileFolder(folder, widget.Name) + workspaceExportFileStem(widget.Name, widget.ID, untitled) + ".csv"
	}
}

// writeWidgets writes those CSVs.
func (writer *workspaceExportDocumentWriter) writeWidgets() error {
	for _, id := range workspaceExportSortedKeys(writer.document.Views) {
		widget := writer.document.Views[id]
		if widget.CSVPath == "" {
			continue
		}
		csv, err := writer.document.databaseViewCSV(widget.DataSourceID, widget, false, writer.files)
		if err != nil {
			return err
		}
		if err := writer.writeEntry(widget.CSVPath, csv); err != nil {
			return err
		}
	}
	return nil
}

// widgetLinks are the links to a dashboard's further widgets' CSVs.
func (renderer *workspaceExportRenderer) widgetLinks(container *workspaceExportDocContainer) []string {
	links := []string{}
	if dashboard := renderer.document.containerDashboard(container); dashboard != nil {
		for _, widget := range renderer.document.dashboardWidgets(dashboard) {
			if widget.CSVPath != "" {
				links = append(links, "["+workspaceExportMarkdownWords(workspaceExportTitle(widget.Name, renderer.untitled))+"]("+
					workspaceExportRelativeHref(renderer.from, widget.CSVPath)+")")
			}
		}
	}
	return links
}
