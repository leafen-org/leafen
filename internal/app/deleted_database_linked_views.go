package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database that also shows other databases' sources owns its views of
// them, tabs and dashboard widgets, and they leave with its block
// (deleteOrphanedLinkedDatabaseViews): its own sources and their views stay
// stored while it is in the trash of deleted databases, those views don't. So
// its record keeps them in linked_views, as they stood, and what brings it
// back makes them again beside its block (database_returning_views.go), as
// the trash of blocks does with its entry's
// (restoreRecoverableLinkedDatabaseViews). Before, it came back linking the
// other databases with none of its views of them.

// deletedDatabaseLinkedViewsColumn is added to leafen_deleted_databases by
// its own migration; one deleted before it keeps none.
const deletedDatabaseLinkedViewsColumn = "linked_views"

func ensureNativeDeletedDatabaseLinkedViewsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_deleted_databases}}
		ADD COLUMN [[linked_views]] TEXT NOT NULL DEFAULT '[]' CHECK (json_valid([[linked_views]]))`).Execute(); err != nil {
		return err
	}
	return validateNativeDeletedDatabaseLinkedViewsSchema(app)
}

func validateNativeDeletedDatabaseLinkedViewsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_deleted_databases')
		WHERE [[name]] = {:column} AND [[notnull]] = 1`).Bind(dbx.Params{"column": deletedDatabaseLinkedViewsColumn}).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": deleted databases don't keep their views of other databases' sources")
	}
	return nil
}

// viewsLeavingWithDatabaseBlocks are the views that leave with these database
// blocks: those the blocks own, and the widgets of the dashboards among them,
// which may show the database's own sources. A view the same change deletes on
// its own is left out.
func viewsLeavingWithDatabaseBlocks(
	app core.App, pageID string, blockIDs, deletedViews map[string]struct{},
) ([]graphDatabaseView, error) {
	views, err := linkedDatabaseViewsOwnedBy(app, pageID, blockIDs)
	if err != nil || len(views) == 0 {
		return nil, err
	}
	owned, dashboards := map[string]struct{}{}, []string{}
	for _, view := range views {
		owned[view.ID] = struct{}{}
		if view.Type == graphViewTypeDashboard {
			dashboards = append(dashboards, view.ID)
		}
	}
	if len(dashboards) > 0 {
		records, err := loadDatabaseViewRecords(app, pageID)
		if err != nil {
			return nil, err
		}
		widgets := []graphDatabaseView{}
		for id, record := range records {
			dashboard, _ := record.Config["dashboardViewId"].(string)
			if _, listed := owned[id]; listed || !slices.Contains(dashboards, dashboard) {
				continue
			}
			config, err := json.Marshal(record.Config)
			if err != nil {
				return nil, err
			}
			widgets = append(widgets, graphDatabaseView{
				ID: id, DataSourceID: record.DataSourceID, ContainerID: record.ContainerID,
				Type: record.Type, Name: record.Name, Position: record.Position, Config: config,
			})
		}
		slices.SortFunc(widgets, func(a, b graphDatabaseView) int { return strings.Compare(a.ID, b.ID) })
		views = append(views, widgets...)
	}
	return slices.DeleteFunc(views, func(view graphDatabaseView) bool {
		_, deleted := deletedViews[view.ID]
		return deleted
	}), nil
}

// viewsDeletedIn are the views a change deletes on their own.
func viewsDeletedIn(operations []graphOperation) map[string]struct{} {
	deleted := map[string]struct{}{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindDeleteView && operation.ViewDeletion != nil {
			deleted[operation.ViewDeletion.ID] = struct{}{}
		}
	}
	return deleted
}

// deletedDatabaseLinkedViews is what a deleted database's record keeps of the
// views leaving with its block, as they stand now.
func deletedDatabaseLinkedViews(app core.App, pageID, blockID string, deletedViews map[string]struct{}) (string, error) {
	views, err := viewsLeavingWithDatabaseBlocks(app, pageID, map[string]struct{}{blockID: {}}, deletedViews)
	if err != nil || len(views) == 0 {
		return "[]", err
	}
	encoded, err := json.Marshal(views)
	return string(encoded), err
}

// returnTrashedDashboardWidgets makes again the widgets of its databases' own
// sources a block trash entry kept, once the entry is out of the trash: the
// widgets of a dashboard of a source they link, which left with it.
func returnTrashedDashboardWidgets(app core.App, row storedRecoverableBlockTrash, actorID string) error {
	snapshot, err := parseRecoverableBlockTrashSnapshot(row)
	if err != nil {
		return err
	}
	widgets := []graphOperation{}
	for _, view := range snapshot.Views {
		if view.ContainerID != "" {
			continue
		}
		var held, source int
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_views}} WHERE [[id]] = {:id}),
			EXISTS (SELECT 1 FROM {{leafen_data_sources}} WHERE [[id]] = {:sourceId} AND [[page_id]] = {:pageId})`).
			Bind(dbx.Params{"id": view.ID, "sourceId": view.DataSourceID, "pageId": row.PageID}).Row(&held, &source); err != nil {
			return err
		}
		if held > 0 || source == 0 {
			continue
		}
		widgets = append(widgets, graphOperation{Kind: graphOperationKindUpsertView, View: &view})
	}
	return applyDatabaseGraphMutation(app, nil, row.OwnerID, row.WorkspaceID, row.PageID, actorID, widgets)
}

// databaseViewConfigOffGoneProperties is a kept view's settings without the
// properties of its source gone for good since, a board grouped by one on its
// default group.
func databaseViewConfigOffGoneProperties(app core.App, view graphDatabaseView) (json.RawMessage, error) {
	named := graphViewPropertyReferences(view.Config)
	if len(named) == 0 {
		return view.Config, nil
	}
	encoded, err := json.Marshal(named)
	if err != nil {
		return nil, err
	}
	there := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_properties}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[data_source_id]] = {:sourceId}`).
		Bind(dbx.Params{"ids": string(encoded), "sourceId": view.DataSourceID}).Column(&there); err != nil {
		return nil, err
	}
	gone := slices.DeleteFunc(named, func(id string) bool { return slices.Contains(there, id) })
	if len(gone) == 0 {
		return view.Config, nil
	}
	left, err := databaseSourceLiveProperties(app, view.DataSourceID, nil, nil)
	if err != nil {
		return nil, err
	}
	config, err := databaseRecordConfig(string(view.Config))
	if err != nil {
		return nil, err
	}
	return json.Marshal(databaseViewConfigWithoutProperties(
		databaseViewAuthority{DataSourceID: view.DataSourceID, Type: view.Type, Config: config}, gone, left))
}
