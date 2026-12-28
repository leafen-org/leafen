package app

import "slices"

// Readable exports show a database through one of its views: the one the
// person exporting has on their screen, else the one its block keeps (the
// current view), or its first view (the default view). The view's filter,
// search and sorts choose and order the table's rows as the screen does
// (workspace_export_document_view_rows.go), and its visible properties choose
// and order the columns. Row pages are still written for every row. A database whose view is outside the export keeps every row and
// property in database order; a linked source outside the export shows no
// rows without its view.

type workspaceExportViewTable struct {
	Properties []*workspaceExportDocProperty
	Rows       []*workspaceExportDocRow
	// Widths are the columns' widths on screen, in the properties' order.
	Widths []float64
}

// workspaceExportColumnWidth is a column's width on screen: the one it was
// given, else the title 280 and any other 200, as the table draws it.
func workspaceExportColumnWidth(view *workspaceExportDocView, property *workspaceExportDocProperty) float64 {
	if view != nil {
		if widths, ok := view.Config["propertyWidths"].(map[string]any); ok {
			if width, ok := widths[property.ID].(float64); ok && width > 0 {
				return width
			}
		}
	}
	if property.Type == graphValueTypeTitle {
		return 280
	}
	return 200
}

func workspaceExportColumnWidths(view *workspaceExportDocView, properties []*workspaceExportDocProperty) []float64 {
	widths := make([]float64, len(properties))
	for index, property := range properties {
		widths[index] = workspaceExportColumnWidth(view, property)
	}
	return widths
}

func workspaceExportDashboardWidget(view *workspaceExportDocView) bool {
	id, _ := view.Config["dashboardViewId"].(string)
	return id != ""
}

// currentViewID is the view a database block shows, whatever its source: the
// one the person exporting has on their screen while it is still one of the
// block's, else the one the block keeps; "" for none, and for an export of
// the default views.
func (document *workspaceExportDocument) currentViewID(container *workspaceExportDocContainer) string {
	if document.Payload.Options.DefaultDatabaseViews {
		return ""
	}
	if container == document.Linked {
		return document.Payload.LinkedView.ViewID
	}
	if views := document.Payload.Views; views != nil {
		if view := document.Views[views.Chosen[container.BlockID]]; view != nil && slices.Contains(container.ViewIDs, view.ID) &&
			!workspaceExportDashboardWidget(view) {
			return view.ID
		}
	}
	if block := document.containerBlock(container); block != nil {
		return mapString(block.Content, "viewId")
	}
	return ""
}

// containerBlock is a database's block, on a page or a database page.
func (document *workspaceExportDocument) containerBlock(container *workspaceExportDocContainer) *workspaceExportDocBlock {
	if block := document.BlockByID[container.BlockID]; block != nil {
		return block
	}
	for _, block := range document.RowBlocks[container.PageID] {
		if block.ID == container.BlockID {
			return block
		}
	}
	return nil
}

// containerView returns the view a database block shows for one of its
// sources: the block's current view when it shows that source, otherwise
// the source's first view in the block; where the block shows a dashboard,
// what the dashboard shows of the source.
func (document *workspaceExportDocument) containerView(
	container *workspaceExportDocContainer, dataSourceID string,
) *workspaceExportDocView {
	if dashboard := document.containerDashboard(container); dashboard != nil {
		return document.dashboardSourceView(dashboard, dataSourceID)
	}
	current := document.currentViewID(container)
	var first *workspaceExportDocView
	for _, id := range container.ViewIDs {
		view := document.Views[id]
		if view == nil || view.DataSourceID != dataSourceID || workspaceExportDashboardWidget(view) {
			continue
		}
		if id == current {
			return view
		}
		if first == nil {
			first = view
		}
	}
	return first
}

// sourceContainer is the database block a database's own table and CSV show
// it as: its own block's, the linked database's that placed a source outside
// the export, or the linked database the export was asked for by; nil for
// none.
func (document *workspaceExportDocument) sourceContainer(dataSourceID string) *workspaceExportDocContainer {
	if document.Linked != nil && document.Payload.Scope.TargetID == dataSourceID {
		return document.Linked
	}
	if source := document.DataSources[dataSourceID]; source != nil && source.External {
		return source.Container
	}
	for _, id := range workspaceExportSortedKeys(document.Containers) {
		container := document.Containers[id]
		if container.Kind == "source" && slices.Contains(container.DataSourceIDs, dataSourceID) &&
			document.containerView(container, dataSourceID) != nil {
			return container
		}
	}
	return nil
}

// sourceView returns the view a database's own table and CSV use: the one
// its block shows (sourceContainer), or its first own view.
func (document *workspaceExportDocument) sourceView(dataSourceID string) *workspaceExportDocView {
	if container := document.sourceContainer(dataSourceID); container != nil {
		return document.containerView(container, dataSourceID)
	}
	if source := document.DataSources[dataSourceID]; source != nil && source.External {
		return nil
	}
	var first *workspaceExportDocView
	for _, view := range document.Views {
		if view.DataSourceID != dataSourceID || view.ContainerID != "" || workspaceExportDashboardWidget(view) {
			continue
		}
		if first == nil || workspaceExportPositionLess(view.Position, view.ID, first.Position, first.ID) {
			first = view
		}
	}
	return first
}

// viewTable returns the columns and rows a view shows, computed once per
// view.
func (document *workspaceExportDocument) viewTable(dataSourceID string, view *workspaceExportDocView) workspaceExportViewTable {
	if view == nil {
		// A source outside the export shows only through a view.
		if source := document.DataSources[dataSourceID]; source != nil && source.External {
			return workspaceExportViewTable{Properties: document.orderedProperties(dataSourceID)}
		}
		return workspaceExportViewTable{Properties: document.orderedProperties(dataSourceID), Rows: document.Rows[dataSourceID]}
	}
	if table, ok := document.ViewTables[view.ID]; ok {
		return table
	}
	if document.ViewTables == nil {
		document.ViewTables = map[string]workspaceExportViewTable{}
	}
	properties := workspaceExportViewProperties(document.Properties[dataSourceID], view)
	table := workspaceExportViewTable{
		Properties: properties,
		Rows:       document.viewRows(dataSourceID, view),
		Widths:     workspaceExportColumnWidths(view, properties),
	}
	document.ViewTables[view.ID] = table
	return table
}

// workspaceExportViewProperties orders and filters properties as the view
// shows them (visibleViewProperties): in the view's property order, its title
// where that order puts it and always shown, and then its visible list or
// hidden set. An older imported Notion view lists its visible properties in
// Notion's order, and an older imported gallery without the list shows only
// its title; one keeping no order of its own shows its title ahead of them.
func workspaceExportViewProperties(properties []*workspaceExportDocProperty, view *workspaceExportDocView) []*workspaceExportDocProperty {
	visible, hasVisible := view.Config["visibleProperties"].([]any)
	_, listsVisible := view.Config["visibleProperties"]
	_, hasSettings := view.Config["notionPropertySettings"]
	if !listsVisible && hasSettings && view.Type == "gallery" {
		visible, hasVisible = []any{}, true
	}
	visibleIDs := notionViewStringSet(visible)
	hidden := notionViewStringSet(view.Config["hiddenProperties"])
	_, settingsList := view.Config["notionPropertySettings"].([]any)
	_, notionViewID := view.Config["notionViewId"].(string)
	order, kept := view.Config["propertyOrder"].([]any)
	if !kept && hasVisible && (settingsList || notionViewID) {
		order = []any{}
		for _, property := range properties {
			if property.Type == graphValueTypeTitle {
				order = append(order, property.ID)
			}
		}
		order = append(order, visible...)
	}
	result := []*workspaceExportDocProperty{}
	for _, property := range workspaceExportOrdered(properties, order) {
		_, listed := visibleIDs[property.ID]
		_, isHidden := hidden[property.ID]
		if property.Type == graphValueTypeTitle || (hasVisible && listed) || (!hasVisible && !isHidden) {
			result = append(result, property)
		}
	}
	return result
}

// workspaceExportViewOrder is every property in the view's order, those it
// hides included: the view's property order first, the title and the rest
// after by name, as the view shows them (database_view_property_order.go).
func workspaceExportViewOrder(properties []*workspaceExportDocProperty, view *workspaceExportDocView) []*workspaceExportDocProperty {
	order := []any(nil)
	if view != nil {
		order, _ = view.Config["propertyOrder"].([]any)
	}
	return workspaceExportOrdered(properties, order)
}

// workspaceExportOrdered is every property, those order lists first as
// listed, the title and the rest after by name.
func workspaceExportOrdered(properties []*workspaceExportDocProperty, order []any) []*workspaceExportDocProperty {
	properties = databaseViewDefaultOrder(properties,
		func(property *workspaceExportDocProperty) string { return property.Name },
		func(property *workspaceExportDocProperty) bool { return property.Type == graphValueTypeTitle },
		databaseViewPair[*workspaceExportDocProperty]{
			id: func(property *workspaceExportDocProperty) string { return property.ID },
			owner: func(property *workspaceExportDocProperty) string {
				return databaseViewConfigOwner(property.Type, property.Config)
			},
		})
	byID := map[string]*workspaceExportDocProperty{}
	for _, property := range properties {
		byID[property.ID] = property
	}
	ordered := []*workspaceExportDocProperty{}
	seen := map[string]bool{}
	for _, raw := range order {
		id, _ := raw.(string)
		if property := byID[id]; property != nil && !seen[id] {
			ordered = append(ordered, property)
			seen[id] = true
		}
	}
	for _, property := range properties {
		if !seen[property.ID] {
			ordered = append(ordered, property)
		}
	}
	return ordered
}
