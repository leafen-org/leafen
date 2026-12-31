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

// pageHistoryGoneSources are the sources of its own a version's database
// had in the trash with their views (databaseTrashedWithViewsField), which
// it showed no tab of then: the version draws none, nor names or counts
// them, as the database does while they are there, though its block holds
// them and their views with it. A version from before they went lists none
// and shows them. A database left with no other keeps its first, whose
// table it draws.
func pageHistoryGoneSources(entry structuralBlockMetadata) []string {
	gone := storedDatabaseListedSources(entry.Content, databaseTrashedWithViewsField)
	if len(gone) == 0 {
		return nil
	}
	content, read := pageHistoryDatabaseContent(entry)
	own := content.ownDataSourceIDs()
	if !read || len(own) == 0 || !slices.ContainsFunc(own, func(id string) bool { return !slices.Contains(gone, id) }) {
		return nil
	}
	return gone
}

// pageHistoryShownSources are the sources of its own a version's database
// showed then, in its order (pageHistoryGoneSources).
func pageHistoryShownSources(entry structuralBlockMetadata, content databaseContainerBlockContent) []string {
	gone := pageHistoryGoneSources(entry)
	return slices.DeleteFunc(content.ownDataSourceIDs(), func(id string) bool { return slices.Contains(gone, id) })
}
