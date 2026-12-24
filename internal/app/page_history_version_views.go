package app

import (
	"slices"
	"strings"
)

// pageHistoryVersionViews are a database block's view tabs as a version kept
// them, in their order, each with its settings then: the views the block owns
// and, for a database of its own, its sources' views on the page that no
// block owns, as the block shows its tabs
// (refreshDatabaseContainerViewsForDataSource): a list showing two values
// then shows them in that version and none in the one before, and a view
// added later is no tab of the versions before it; a restore with the
// databases brings them back (planPageHistoryDatabaseRestore). Their IDs are
// the views' own, so a tab chosen there is the person's view of the
// database. A version that kept no views of the block (one from before the
// history kept views) reads none. The order each gives its rows is noted in
// orders, by its ID.
func pageHistoryVersionViews(
	blockID string, entry structuralBlockMetadata, states map[string]pageHistoryDatabaseState,
	orders map[string]databaseNaturalOrder,
) ([]pageHistoryDatabaseViewWire, bool) {
	content, read := pageHistoryDatabaseContent(entry)
	if !read {
		return nil, false
	}
	own := map[string]bool{}
	for _, sourceID := range content.ownDataSourceIDs() {
		own[sourceID] = true
	}
	type keptView struct {
		view     pageHistoryDatabaseView
		sourceID string
	}
	kept := []keptView{}
	for sourceID, state := range states {
		for _, view := range state.Views {
			if view.ContainerID == blockID || view.ContainerID == "" && own[sourceID] {
				kept = append(kept, keptView{view: view, sourceID: sourceID})
			}
		}
	}
	if len(kept) == 0 {
		return nil, false
	}
	slices.SortFunc(kept, func(left, right keptView) int {
		if order := strings.Compare(left.view.Position, right.view.Position); order != 0 {
			return order
		}
		return strings.Compare(left.view.ID, right.view.ID)
	})
	views := make([]pageHistoryDatabaseViewWire, 0, len(kept))
	for _, entry := range kept {
		config := string(entry.view.Config)
		// A widget reads under its dashboard, not as a tab of its own.
		if dashboardWidgetOwner([]byte(config)) != "" {
			continue
		}
		orders[entry.view.ID] = parseDatabaseNaturalOrder(config)
		views = append(views, pageHistoryDatabaseViewWire{
			ID: entry.view.ID, Name: entry.view.Name, Type: entry.view.Type, PropertyWidths: pageHistoryViewPropertyWidths(config),
			DataSourceID: entry.sourceID, Display: pageHistoryViewDisplay(config),
		})
	}
	return views, len(views) > 0
}
