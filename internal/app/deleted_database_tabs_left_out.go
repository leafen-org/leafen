package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database that comes back out of the trash without a tab it had says so:
// one of another database gone meanwhile (database_kept_links.go). How many
// they are is told, never of what: whether that database is gone or only
// closed to the one asking isn't told either, and one that is there still,
// closed to them, is a tab that says so where it stands.

// databaseTabsLeftOut counts the tabs of other databases a page's database in
// the trash won't have as it comes back.
func databaseTabsLeftOut(app core.App, workspaceID, pageID, blockID string) (int, error) {
	_, views, found, err := loadTrashedDatabaseBlock(app, pageID, blockID)
	if err != nil || !found {
		return 0, err
	}
	sources := []string{}
	for _, view := range views {
		if view.ContainerID != "" && dashboardWidgetOwner(view.Config) == "" {
			sources = append(sources, view.DataSourceID)
		}
	}
	shown, err := dataSourcesInSight(app, workspaceID, sources)
	if err != nil {
		return 0, err
	}
	leftOut := 0
	for _, sourceID := range sources {
		if !shown[sourceID] {
			leftOut++
		}
	}
	return leftOut, nil
}
