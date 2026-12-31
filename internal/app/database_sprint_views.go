package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// applyDatabaseSprintViewConfigs points the sprint views at the sprints of
// the moment: each view keeps its own settings and takes the sprint filter
// (and grouping) the sprint owner gives it, on whichever page it sits and
// while that page is not in the trash.
func applyDatabaseSprintViewConfigs(
	ctx context.Context,
	app core.App,
	ygo *pocketBaseYgoPersistence,
	actorID string,
	stored storedDatabaseSprints,
	views map[string]string,
	configs map[string]json.RawMessage,
	mutationID func(pageID string) string,
) error {
	pages := map[string]map[string]string{}
	for key, viewID := range views {
		if viewID == "" {
			continue
		}
		pageID := ""
		err := app.DB().NewQuery(`
			SELECT [[page_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:id} AND [[data_source_id]] = {:dataSourceId}
		`).Bind(dbx.Params{"id": viewID, "dataSourceId": stored.DataSourceID}).Row(&pageID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if pages[pageID] == nil {
			pages[pageID] = map[string]string{}
		}
		pages[pageID][key] = viewID
	}
	pageIDs := make([]string, 0, len(pages))
	for pageID := range pages {
		pageIDs = append(pageIDs, pageID)
	}
	sort.Strings(pageIDs)
	for _, pageID := range pageIDs {
		if page, err := app.FindRecordById(pagesCollection, pageID); storageFailure(err) {
			return err
		} else if err != nil || page.GetBool("in_trash") {
			continue
		}
		pageViews := pages[pageID]
		err := applyDatabaseSprintMutation(ctx, ygo, actorID, pageID, mutationID(pageID), false,
			func(records databasePageRecords) ([]graphOperation, error) {
				operations := []graphOperation{}
				keys := make([]string, 0, len(pageViews))
				for key := range pageViews {
					keys = append(keys, key)
				}
				sort.Strings(keys)
				for _, key := range keys {
					viewID := pageViews[key]
					entity, exists, err := loadDatabaseViewRecord(records.app, records.pageID, viewID)
					if err != nil {
						return nil, err
					}
					if !exists {
						continue
					}
					config := entity.Config
					if config == nil {
						config = map[string]any{}
					}
					fresh := map[string]any{}
					_ = json.Unmarshal(configs[key], &fresh)
					delete(config, "filters")
					delete(config, "filterGroup")
					delete(config, "quickFilters")
					for field, value := range fresh {
						config[field] = value
					}
					operations = append(operations, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
						ID: viewID, DataSourceID: stored.DataSourceID, ContainerID: entity.ContainerID, Type: entity.Type,
						Name: entity.Name, Position: entity.Position, Config: databaseSprintJSON(config),
					}})
				}
				return operations, nil
			})
		if err != nil {
			return err
		}
	}
	return nil
}

// manageDatabaseSprintsInView makes a view of the task database a
// current-sprint view (for when the original one was deleted): the view
// shows the current sprint's
// tasks under the current sprint's mark and follows each new sprint from
// then on, beside the Sprint board's current sprint view, which keeps its
// name and its "스프린트 완료".
func manageDatabaseSprintsInView(
	ctx context.Context,
	app core.App,
	ygo *pocketBaseYgoPersistence,
	actorID string,
	stored storedDatabaseSprints,
	input databaseSprintActionInput,
) error {
	viewID := strings.TrimSpace(input.ViewID)
	pageID := ""
	err := app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_database_views}}
		WHERE [[id]] = {:id} AND [[data_source_id]] = {:dataSourceId} AND [[owner]] = {:owner}
	`).Bind(dbx.Params{"id": viewID, "dataSourceId": stored.DataSourceID, "owner": stored.Owner}).Row(&pageID)
	if viewID == "" || errors.Is(err, sql.ErrNoRows) {
		return databaseToolbarRefused("viewId names no view of the sprints database")
	}
	if err != nil {
		return err
	}
	if _, err := authorizePageBody(app, actorID, pageID, permissionWorkspaceWrite); err != nil {
		return err
	}
	summaries, err := loadDatabaseSprintSummaries(app, stored)
	if err != nil {
		return err
	}
	byStatus := map[string]string{}
	for _, summary := range summaries {
		if _, seen := byStatus[summary.Status]; !seen {
			byStatus[summary.Status] = summary.ID
		}
	}
	if byStatus[databaseSprintStatusCurrent] == "" {
		return databaseToolbarStateRefused("there is no current sprint for the view to show")
	}
	roles, err := loadDatabaseTaskRoles(app, stored.DataSourceID)
	if err != nil {
		return err
	}
	// The view takes the current sprint's filter and the Sprint board's
	// current sprint mark, and keeps its own layout and grouping: "보기
	// 업데이트" leaves an ungrouped table ungrouped.
	configs := map[string]json.RawMessage{"current": databaseSprintJSON(map[string]any{
		"icon": databaseSprintCurrentViewIcon, "quickFilters": databaseSprintViewFilters(stored, roles, nil)["current"]["quickFilters"],
	})}
	err = applyDatabaseSprintViewConfigs(ctx, app, ygo, actorID, stored, map[string]string{"current": viewID}, configs,
		func(pageID string) string {
			return "sprint-view-" + databaseSprintDeterministicID("sprint-view", stored.DataSourceID, input.RequestID, pageID)
		})
	if err != nil {
		return err
	}
	views := stored.views()
	if viewID != views.Current && !slices.Contains(views.Managed, viewID) {
		views.Managed = append(views.Managed, viewID)
	}
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_sprints}} SET [[views_json]] = {:views}, [[revision]] = [[revision]] + 1,
			[[last_request_id]] = {:requestId}, [[updated_at]] = {:now}
		WHERE [[data_source_id]] = {:dataSourceId} AND [[revision]] = {:revision}
	`).Bind(dbx.Params{
		"views": string(databaseSprintJSON(views)), "requestId": input.RequestID, "now": time.Now().UnixMilli(),
		"dataSourceId": stored.DataSourceID, "revision": stored.Revision,
	}).Execute()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return errDatabaseSprintConflict
	}
	return nil
}

// The Sprint relation the tasks get shows in the table sprints were turned
// on from, though it set what it shows, as a property made from a table
// does; the other tables that set theirs keep it out
// (database_new_property_hiding.go). It stands where a table's later
// properties do, by name after those it placed.

// showDatabaseSprintColumnBeforehand names the coming Sprint relation in the
// table sprints are turned on from when it is a linked one on another page
// than the tasks: a table that names a property first keeps showing it, as
// other pages' tables hide a new one once it is made. A view that
// can't be changed, the person's access or its page in the trash refusing it,
// is left as it is: sprints are turned on all the same.
func showDatabaseSprintColumnBeforehand(
	ctx context.Context, app core.App, ygo *pocketBaseYgoPersistence, actorID string, stored storedDatabaseSprints,
	viewID, sprintName, mutationID string,
) error {
	pageID := ""
	if err := app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_database_views}}
		WHERE [[id]] = {:id} AND [[data_source_id]] = {:dataSourceId} AND [[owner]] = {:owner}
	`).Bind(dbx.Params{"id": viewID, "dataSourceId": stored.DataSourceID, "owner": stored.Owner}).
		Row(&pageID); errors.Is(err, sql.ErrNoRows) || err == nil && pageID == stored.PageID {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := authorizePageBody(app, actorID, pageID, permissionWorkspaceWrite); err != nil {
		return refusedUnlessStorage(nil, err)
	}
	err := applyDatabaseSprintMutation(ctx, ygo, actorID, pageID, mutationID, false,
		func(records databasePageRecords) ([]graphOperation, error) {
			view, table, err := databaseSprintTable(records, stored.DataSourceID, viewID)
			if err != nil || !table || !databaseTableKeepsItsShownProperties(view.Config) {
				return nil, err
			}
			properties := []struct {
				ID     string `db:"id"`
				Name   string `db:"name"`
				Type   string `db:"type"`
				Config string `db:"config"`
			}{}
			if err := records.app.DB().NewQuery(`
				SELECT [[id]], [[name]], [[type]], [[config]] FROM {{leafen_database_properties}}
				WHERE [[data_source_id]] = {:dataSourceId} AND ` + databasePropertyNotTrashedSQL("[[id]]") + `
				ORDER BY [[position]], [[id]]
			`).Bind(dbx.Params{"dataSourceId": stored.DataSourceID}).All(&properties); err != nil {
				return nil, err
			}
			listed := []*workspaceExportDocProperty{{ID: stored.TaskSprintPropertyID, Name: sprintName, Type: graphValueTypeRelation}}
			for _, property := range properties {
				config := map[string]any{}
				_ = json.Unmarshal([]byte(property.Config), &config)
				listed = append(listed, &workspaceExportDocProperty{ID: property.ID, Name: property.Name, Type: property.Type, Config: config})
			}
			placed, _ := view.Config["propertyOrder"].([]any)
			order := []any{}
			for _, property := range workspaceExportOrdered(listed, placed) {
				order = append(order, property.ID)
			}
			showDatabaseTableProperty(view.Config, stored.TaskSprintPropertyID)
			view.Config["propertyOrder"] = order
			return []graphOperation{databaseSprintViewOperation(viewID, view)}, nil
		})
	return refusedUnlessStorage(nil, err)
}

// databaseSprintColumnOperations are the changes the tasks' new Sprint
// relation makes to the views of the tasks on its page, whichever of its two
// sides was made first (the relation pair runner hides the side it makes).
func databaseSprintColumnOperations(records databasePageRecords, stored storedDatabaseSprints, viewID string) ([]graphOperation, error) {
	operations, err := databaseNewPropertiesHiddenInTables(records.app, records.pageID, stored.DataSourceID, []string{stored.TaskSprintPropertyID})
	if err != nil {
		return nil, err
	}
	view, table, err := databaseSprintTable(records, stored.DataSourceID, viewID)
	if err != nil || !table {
		return operations, err
	}
	operations = slices.DeleteFunc(operations, func(operation graphOperation) bool { return operation.View.ID == viewID })
	if showDatabaseTableProperty(view.Config, stored.TaskSprintPropertyID) {
		operations = append(operations, databaseSprintViewOperation(viewID, view))
	}
	return operations, nil
}

// databaseSprintTable loads the page's view of the tasks, and tells whether
// it is a table of theirs.
func databaseSprintTable(records databasePageRecords, dataSourceID, viewID string) (databaseViewAuthority, bool, error) {
	if viewID == "" {
		return databaseViewAuthority{}, false, nil
	}
	view, exists, err := loadDatabaseViewRecord(records.app, records.pageID, viewID)
	return view, err == nil && exists && view.DataSourceID == dataSourceID && view.Type == graphViewTypeTable, err
}

// placeNewDatabaseSprints puts the sprints made, in the order of their
// numbers, last in the table of all sprints and in their timeline: rows a
// view hasn't placed show newest first, which would turn them round.
func placeNewDatabaseSprints(records databasePageRecords, stored storedDatabaseSprints, made []string) ([]graphOperation, error) {
	operations, views := []graphOperation{}, stored.views()
	for _, viewID := range []string{views.All, views.Timeline} {
		view, exists, err := loadDatabaseViewRecord(records.app, records.pageID, viewID)
		if err != nil {
			return nil, err
		}
		placed, _ := view.Config[databaseViewRowOrderKey].([]any)
		if !exists || len(placed) == 0 {
			continue
		}
		for _, id := range made {
			placed = append(placed, id)
		}
		view.Config[databaseViewRowOrderKey] = placed
		operations = append(operations, databaseSprintViewOperation(viewID, view))
	}
	return operations, nil
}

func databaseSprintViewOperation(viewID string, view databaseViewAuthority) graphOperation {
	return graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
		ID: viewID, DataSourceID: view.DataSourceID, ContainerID: view.ContainerID, Type: view.Type,
		Name: view.Name, Position: view.Position, Config: databaseSprintJSON(view.Config),
	}}
}

// showDatabaseTableProperty takes a property out of what a table hides and
// puts it among those it lists as shown, and tells whether that changed it.
func showDatabaseTableProperty(config map[string]any, propertyID string) bool {
	changed := false
	if hidden, ok := config["hiddenProperties"].([]any); ok && slices.Contains(hidden, any(propertyID)) {
		config["hiddenProperties"] = slices.DeleteFunc(slices.Clone(hidden), func(id any) bool { return id == any(propertyID) })
		changed = true
	}
	if shown, ok := config["visibleProperties"].([]any); ok && !slices.Contains(shown, any(propertyID)) {
		config["visibleProperties"] = append(slices.Clone(shown), propertyID)
		changed = true
	}
	return changed
}
