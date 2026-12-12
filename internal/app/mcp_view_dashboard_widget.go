package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notion-create-view puts a new view into a dashboard as a widget, in a new
// row at its end, as Notion's create-view does with dashboard_view_id: a
// new dashboard is empty, and an agent filled it no other way
// (2026-12-09: the dashboard it made stayed empty, its widgets read through
// fetch but written nowhere). The widget is a view of one of the dashboard's
// database's data sources, as the dashboard's "New view" adds one: the
// view's config names its dashboard (dashboardViewId) and the dashboard's
// rows list it, both in one change. leafen_delete_view takes a widget away;
// a content graph change of the dashboard's rows moves one.

var mcpCreatableViewTypes = map[string]struct{}{
	graphViewTypeTable: {}, graphViewTypeBoard: {}, graphViewTypeList: {},
	graphViewTypeCalendar: {}, graphViewTypeTimeline: {}, graphViewTypeGallery: {},
	graphViewTypeForm: {}, graphViewTypeChart: {}, graphViewTypeMap: {},
	graphViewTypeDashboard: {}, graphViewTypeFeed: {},
}

// mcpDashboardWidgetPlace is a new view's dashboard, for one made with
// dashboard_view_id, and the create input naming the dashboard's database
// as database_id; nil and the input as it came for any other.
func mcpDashboardWidgetPlace(app core.App, input notionMCPCreateViewInput) (notionMCPCreateViewInput, *mcpViewLocation, error) {
	if strings.TrimSpace(input.DashboardViewID) == "" {
		return input, nil, nil
	}
	if strings.TrimSpace(input.DatabaseID) != "" || strings.TrimSpace(input.ParentPageID) != "" || input.Position != nil {
		return input, nil, mcpInvalid("give one of database_id, parent_page_id and dashboard_view_id: a widget goes in a new row of its dashboard")
	}
	if strings.TrimSpace(input.Type) == graphViewTypeDashboard {
		return input, nil, mcpInvalid("a dashboard isn't a widget of another: give the widget another type, such as chart or table")
	}
	dashboardID, err := mcpViewID(app, "dashboard_view_id", input.DashboardViewID)
	if err != nil {
		return input, nil, err
	}
	dashboard, err := loadMCPViewLocation(app, dashboardID)
	if err != nil {
		return input, nil, mcpDataSourceQueryError(err)
	}
	if dashboard.Type != graphViewTypeDashboard {
		return input, nil, mcpInvalid("dashboard_view_id names a %s view, not a dashboard", dashboard.Type)
	}
	// The database the dashboard is a tab of: the one linking its source, or
	// the source's own.
	input.DatabaseID = dashboard.ContainerID
	if input.DatabaseID == "" {
		database, err := dataSourceOwnDatabase(app, dashboard.DataSourceID)
		if err != nil || database.ContainerID == "" {
			return input, nil, mcpRefusedUnlessStorage(errMCPGoneOrUnreached, err)
		}
		input.DatabaseID = database.ContainerID
	}
	return input, &dashboard, nil
}

// mcpNewViewOperations write a new view: a tab placed among its database's,
// or a widget in a new row at the end of its dashboard, the dashboard as it
// is now, on the page the change writes (pageID).
func mcpNewViewOperations(
	app core.App, container mcpDatabaseContainerLocation, created graphDatabaseView,
	input notionMCPCreateViewInput, dashboard *mcpViewLocation, pageID string,
) ([]graphOperation, error) {
	if dashboard == nil {
		return placedMCPView(app, container, created, input.Position, input.ShowDataSourceTitle)
	}
	stored, found, err := loadDatabaseViewRecord(app, dashboard.PageID, dashboard.ID)
	if err != nil {
		return nil, err
	}
	if !found || stored.Type != graphViewTypeDashboard {
		return nil, errMCPChangedMeanwhile
	}
	if dashboard.PageID != pageID {
		return nil, mcpInvalid("data_source_id isn't one of the dashboard's database's data sources")
	}
	config := stored.Config
	if config == nil {
		config = map[string]any{}
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return nil, failedBecause(errMCPToolFailed, err)
	}
	layout := parseDashboardViewConfig(encoded)
	widgets := 0
	for _, row := range layout.DashboardRows {
		widgets += len(row)
	}
	if widgets >= maxDashboardWidgets {
		return nil, mcpInvalid("the dashboard holds %d widgets, as many as one can: take one away first (leafen_delete_view)", maxDashboardWidgets)
	}
	// The new row keeps the sizes in the rows' shape: the default height,
	// the widget its row's whole width.
	config["dashboardRows"] = append(layout.DashboardRows, []string{created.ID})
	if layout.DashboardRowHeights != nil {
		config["dashboardRowHeights"] = append(layout.DashboardRowHeights, 0)
	}
	if layout.DashboardWidgetWidths != nil {
		config["dashboardWidgetWidths"] = append(layout.DashboardWidgetWidths, []float64{1})
	}
	dashboardConfig, err := json.Marshal(config)
	if err != nil {
		return nil, failedBecause(errMCPToolFailed, err)
	}
	widgetConfig := map[string]any{}
	if err := json.Unmarshal(created.Config, &widgetConfig); err != nil || widgetConfig == nil {
		return nil, failedBecause(errMCPToolFailed, err)
	}
	widgetConfig["dashboardViewId"] = dashboard.ID
	if created.Config, err = json.Marshal(widgetConfig); err != nil {
		return nil, failedBecause(errMCPToolFailed, err)
	}
	updated := graphDatabaseView{
		ID: dashboard.ID, DataSourceID: stored.DataSourceID, ContainerID: stored.ContainerID,
		Type: stored.Type, Name: stored.Name, Position: stored.Position, Config: dashboardConfig,
	}
	return []graphOperation{
		{Kind: graphOperationKindUpsertView, View: &updated},
		{Kind: graphOperationKindUpsertView, View: &created},
	}, nil
}
