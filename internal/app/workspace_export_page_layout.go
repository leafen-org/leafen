package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An archive's data source carries how its database's pages are laid out
// (database_page_layout.go) as pageLayout, so that an archive brings the
// layout back: the one applied, or the one a Sprints database's pages start
// from, which it has here for its sprints. A database whose pages have the
// original layout carries none.

// attachWorkspaceExportPageLayouts gives an archive's data sources their page
// layouts.
func attachWorkspaceExportPageLayouts(app core.App, workspaceID string, items []workspaceExportInventoryItem) error {
	links := newWorkspaceExportGoneLinks(app, workspaceID, true)
	for _, item := range items {
		if item.Kind != workspaceExportItemDataSource {
			continue
		}
		dataSourceID := mapString(item.Value, "id")
		shown, err := loadDatabasePageLayout(app, dataSourceID)
		if storageFailure(err) {
			return err
		}
		// A layout that doesn't read lays out no page here either.
		if err != nil || shown.Layout == nil {
			continue
		}
		layout := *shown.Layout
		if err := links.pageLayout(dataSourceID, &layout); err != nil {
			return err
		}
		value := map[string]any{}
		if err := workspaceExportAsJSON(layout, &value); err != nil {
			return err
		}
		item.Value["pageLayout"] = value
	}
	return nil
}

// pageLayout takes out of a page layout the properties an archive leaves out
// and the tabs that show a data source out of sight.
func (links *workspaceExportGoneLinks) pageLayout(dataSourceID string, layout *databasePageLayout) error {
	left, err := links.leftOutProperties(dataSourceID)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		layout.renameProperties(func(id string) string {
			if left[id] {
				return ""
			}
			return id
		})
	}
	return layout.keepTabs(func(tab *databasePageLayoutTab) (bool, error) {
		if seen, err := links.sourceInSight(tab.DataSourceID); err != nil || !seen || left[tab.RelationPropertyID] {
			return false, err
		}
		if tab.View == nil {
			return true, nil
		}
		// A tab's view is set as a database's are (viewConfig).
		view := map[string]any{}
		if err := workspaceExportAsJSON(tab.View, &view); err != nil {
			return false, err
		}
		if err := links.viewConfig(view, tab.DataSourceID); err != nil {
			return false, err
		}
		config, err := json.Marshal(view["config"])
		tab.View = &databasePageLayoutTabView{Type: tab.View.Type, Config: config}
		return true, err
	})
}
