package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A dashboard holding widgets keeps its layout: turned into another one, its
// widgets and where they stand would go without a word. The view settings
// dim its layout; a change from anywhere else — a screen from before, an
// app, an agent — is refused here, naming what to do instead. A dashboard
// with no widget turns into any layout.
//
// One turn is a view coming back, not a dashboard changed: a view becomes a
// dashboard with itself as its first widget, and ⌘Z takes both back in one
// change. So a dashboard goes back to the layout of its only widget as that
// widget leaves with it. One someone else gave another widget meanwhile
// stays.
func keepDashboardWidgets(app core.App, pageID string, operations []graphOperation) error {
	leaving := map[string]struct{}{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindDeleteView && operation.ViewDeletion != nil {
			leaving[operation.ViewDeletion.ID] = struct{}{}
		}
	}
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertView || operation.View == nil || operation.View.Type == graphViewTypeDashboard {
			continue
		}
		stored, found, err := loadDatabaseViewRecord(app, pageID, operation.View.ID)
		if err != nil {
			return err
		}
		if !found || stored.Type != graphViewTypeDashboard {
			continue
		}
		views, err := loadDatabaseViewRecords(app, pageID)
		if err != nil {
			return err
		}
		widgets, comesBack := 0, false
		for id, view := range views {
			if owner, _ := view.Config["dashboardViewId"].(string); owner != operation.View.ID {
				continue
			}
			widgets++
			_, leaves := leaving[id]
			comesBack = leaves && view.Type == operation.View.Type && view.DataSourceID == operation.View.DataSourceID
		}
		if widgets == 0 || (widgets == 1 && comesBack) {
			continue
		}
		return graphRefused(errorCodeGraphDashboardLayoutKept, "A dashboard that holds widgets keeps its layout.",
			"operations[%d] turns the dashboard %q, which holds %d of them, into a %s: delete its widgets in a change of their own before this one, or make a new view beside it",
			index, operation.View.ID, widgets, operation.View.Type)
	}
	return nil
}
