package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Sprints database starts its sprints from a template of its own, "New
// sprint", as any database starts its pages from its default: turning
// sprints on makes it, with the runner, a future sprint's status and a body
// — a linked board "By status" of the tasks of the sprint made from it, with
// a table "By assignee" beside it, and a toggled "Planning notes" heading —
// and it is its people's from then on, to change, delete or replace. The
// sprints the server makes itself, turning sprints on and completing one,
// start from the default the database has at that moment, as "+ 새 스프린트"
// does; without one ("값 없음") a sprint's page is empty. Written into every
// page made in the database, that body couldn't be changed or left out, and
// came before what a template of the person's own holds (2026-12-28).

func databaseSprintAuthority(stored storedDatabaseSprints) databaseToolbarConfigAuthority {
	return databaseToolbarConfigAuthority{
		OwnerID: stored.Owner, WorkspaceID: stored.WorkspaceID, PageID: stored.SprintsPageID, DataSourceID: stored.SprintsDataSourceID,
	}
}

// databaseSprintTemplateBody is the "New sprint" template's body with its
// board's views, which keep to the template's own page and so to each sprint
// made from it (copiedLinkedDatabaseViews); nothing where the tasks have no
// database of their own to show.
func databaseSprintTemplateBody(
	app core.App, stored storedDatabaseSprints, names generatedSprintNames, templateID string,
) ([]newRowPageBlock, map[string][]graphDatabaseView, error) {
	taskContainerID := ""
	err := app.DB().NewQuery(`
		SELECT [[container_id]] FROM {{leafen_database_container_sources}}
		WHERE [[owner]] = {:owner} AND [[workspace_id]] = {:workspaceId}
			AND [[data_source_id]] = {:dataSourceId} AND [[source_container_id]] = '' LIMIT 1
	`).Bind(dbx.Params{
		"owner": stored.Owner, "workspaceId": stored.WorkspaceID, "dataSourceId": stored.DataSourceID,
	}).Row(&taskContainerID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	roles, err := loadDatabaseTaskRoles(app, stored.DataSourceID)
	if err != nil {
		return nil, nil, err
	}
	configs, err := databaseSprintBoardViewConfigs(app, stored, roles)
	if err != nil {
		return nil, nil, err
	}
	boardID := databaseSprintDeterministicID("sprint-page-board", templateID)
	view := func(id, kind, name, position, which string) (graphDatabaseView, error) {
		fields := map[string]any{}
		if err := json.Unmarshal(configs[which], &fields); err != nil {
			return graphDatabaseView{}, err
		}
		delete(fields, "icon")
		fields["showDataSourceTitle"] = false
		fields["quickFilters"] = []any{map[string]any{
			"propertyId": stored.TaskSprintPropertyID, "operator": "contains",
			"value": []any{map[string]any{"kind": "leafen.current_page"}},
		}}
		return graphDatabaseView{
			ID: derivedDatabaseEntityID(id, templateID), DataSourceID: stored.DataSourceID, ContainerID: boardID,
			Type: kind, Name: name, Position: position, Config: databaseSprintJSON(fields),
		}, nil
	}
	byStatus, err := view("sprint-page-view", graphViewTypeBoard, names.ByStatus, "v0", "current")
	if err != nil {
		return nil, nil, err
	}
	byAssignee, err := view("sprint-page-assignee-view", graphViewTypeTable, names.ByAssignee, "v1", "byAssignee")
	if err != nil {
		return nil, nil, err
	}
	return []newRowPageBlock{{
		ID: boardID, Position: "p0000000000", Type: graphBlockTypeInlineDatabase,
		Content: map[string]any{
			"dataSourceId": stored.DataSourceID, "viewId": byStatus.ID,
			"linkedDatabaseSource": true, "sourceContainerId": taskContainerID,
		},
	}, {
		// Closed, as "▶ 플래닝 노트" starts.
		ID:       databaseSprintDeterministicID("sprint-page-notes", templateID),
		Position: "p0000000001", Type: graphBlockTypeToggleHeading2,
		Content: map[string]any{"collapsed": true}, Spans: []graphTextSpan{{Text: names.PlanningNotes}},
	}}, map[string][]graphDatabaseView{boardID: {byStatus, byAssignee}}, nil
}

// makeDatabaseSprintTemplate makes a Sprints database's "New sprint"
// template, named in the language of the person whose request makes it
// (generatedNameLanguage), as the sprints themselves are.
func makeDatabaseSprintTemplate(
	ctx context.Context, app core.App, stored storedDatabaseSprints, actorID, position string, isDefault bool,
) error {
	names := generatedNamesFor(ctx, app, actorID).Sprints
	templateID := derivedPageID("sprint-template", stored.SprintsDataSourceID)
	name, title, icon := "", names.NewSprint, databaseSprintIcon
	if err := createDatabaseToolbarTemplate(app, databaseSprintAuthority(stored), databaseToolbarConfigMutationOperation{
		Kind: "createTemplate", TemplateID: &templateID, Name: &name, Title: &title, Icon: &icon,
		Position: &position, IsDefault: &isDefault,
	}, &databaseToolbarMutationState{ActorID: actorID}); err != nil {
		return err
	}
	body, views, err := databaseSprintTemplateBody(app, stored, names, templateID)
	if err != nil || len(body) == 0 {
		return err
	}
	if err := writeNewRowPageBody(app, templateID, actorID, body, time.Now().UTC().UnixMilli()); err != nil {
		return err
	}
	return writeCopiedLinkedDatabaseViews(app, stored.Owner, stored.WorkspaceID, templateID, body, views)
}

// databaseSprintTemplateValues are a new template's values with, in a
// Sprints database, a future sprint's status where they give it none, as a
// row made there by hand starts (web lib/sprintRows.ts): without one its page
// read as the status's default, the next sprint, which no page made from it
// is.
func databaseSprintTemplateValues(app core.App, dataSourceID, properties string) (string, error) {
	statusID := ""
	err := app.DB().NewQuery(`
		SELECT [[sprint_status_property_id]] FROM {{leafen_database_sprints}} WHERE [[sprints_data_source_id]] = {:id}
	`).Bind(dbx.Params{"id": dataSourceID}).Row(&statusID)
	if errors.Is(err, sql.ErrNoRows) {
		return properties, nil
	}
	if err != nil {
		return "", err
	}
	values := map[string]json.RawMessage{}
	// Values that don't read are refused with the rest (keepDatabaseToolbarTemplateValues).
	if json.Unmarshal([]byte(properties), &values) != nil {
		return properties, nil
	}
	if _, given := values[statusID]; given {
		return properties, nil
	}
	values[statusID] = databaseSprintJSON(databaseSprintStatusPrefix + databaseSprintStatusFuture)
	return string(databaseSprintJSON(values)), nil
}

// databaseSprintStart is what the sprints one change makes start from: the
// Sprints database's default template, for one use of it, or nothing.
type databaseSprintStart struct {
	template  *storedDatabaseToolbarTemplate
	authority databaseToolbarConfigAuthority
	use       databaseTemplateUse
}

func loadDatabaseSprintStart(app core.App, stored storedDatabaseSprints, actorID string) (databaseSprintStart, error) {
	start := databaseSprintStart{authority: databaseSprintAuthority(stored)}
	templateID, err := databaseDefaultTemplateID(app, stored.SprintsDataSourceID)
	if err != nil || templateID == "" {
		return start, err
	}
	template, err := databaseToolbarTemplateForMutation(app, start.authority, templateID)
	if errors.Is(err, errDatabaseToolbarConfigNotFound) {
		return start, nil // Being deleted for good.
	}
	if err != nil {
		return start, err
	}
	zone := stored.TimeZone
	if _, err := time.LoadLocation(zone); err != nil {
		zone = "" // As databaseSprintDay, a sprint ends in a zone this server doesn't know.
	}
	if start.use, err = newDatabaseTemplateUse(app, actorID, zone); err != nil {
		return start, err
	}
	start.template = &template
	return start, nil
}

// under gives a new sprint's values what the template holds of the rest.
func (start databaseSprintStart) under(app core.App, values map[string]graphRowValue) error {
	if start.template == nil {
		return nil
	}
	offered, _, err := databaseToolbarTemplateRowValues(app, start.authority, *start.template, start.use)
	if err != nil {
		return err
	}
	for propertyID, value := range offered {
		if _, given := values[propertyID]; !given {
			values[propertyID] = value
		}
	}
	return nil
}

// fill gives new sprints the template's look and body. One whose body is
// over what a page takes leaves theirs empty, as it does a row a person makes
// from it: the sprint is completed whatever becomes of it.
func (start databaseSprintStart) fill(app core.App, sprintIDs []string) error {
	if start.template == nil {
		return nil
	}
	for _, sprintID := range sprintIDs {
		if err := applyDatabaseToolbarTemplateRowPresentation(app, *start.template, sprintID); err != nil {
			return err
		}
		err := applyDatabaseToolbarTemplateRowBody(
			app, *start.template, sprintID, start.authority.WorkspaceID, start.use, rowPageBodySyncedAsCopies,
		)
		if errors.Is(err, errDatabaseToolbarConfigConflict) {
			app.Logger().Warn("leafen sprint not filled from its template", "sprint", sprintID, "error", err)
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}
