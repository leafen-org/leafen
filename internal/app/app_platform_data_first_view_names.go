package app

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app's data setup used to make each database's first table view as an
// agent's database is made, named "Default view" — English on every screen,
// where a table a person makes stays unnamed and reads in each reader's
// language (mcpDatabaseFirstViewName). Migration 966 takes that name away
// from each first view an app's data setup made, its record still kept
// (leafen_app_data, leafen_app_person_data), that nobody wrote since the
// setup recorded it, so it reads "표" or "Table" as a person's new table does.
// One written since keeps its name (a person may have named it so); one whose
// app's records are gone, and a database an agent made through the API or
// MCP, keep theirs, and can be renamed by hand.

type appDataDefaultNamedView struct {
	ID           string `db:"id"`
	Owner        string `db:"owner"`
	WorkspaceID  string `db:"workspace_id"`
	PageID       string `db:"page_id"`
	DataSourceID string `db:"data_source_id"`
	ContainerID  string `db:"container_id"`
	Type         string `db:"type"`
	Position     string `db:"position"`
	Config       string `db:"config"`
	Updated      int64  `db:"updated"`
	Unwritten    bool   `db:"unwritten"`
}

// clearAppDataDefaultViewNames is migration 966's content.
func clearAppDataDefaultViewNames(app core.App) error {
	found := []appDataDefaultNamedView{}
	if err := app.DB().NewQuery(`
		SELECT [[view]].[[id]], [[view]].[[owner]], [[view]].[[workspace_id]], [[view]].[[page_id]],
			[[view]].[[data_source_id]], [[view]].[[container_id]], [[view]].[[type]], [[view]].[[position]],
			[[view]].[[config]], [[view]].[[updated]],
			MIN(CASE WHEN [[view]].[[updated]] <= [[made]].[[created]] THEN 1 ELSE 0 END) AS [[unwritten]]
		FROM {{leafen_database_views}} AS [[view]]
		JOIN (
			SELECT [[view_id]], [[created]] FROM {{leafen_app_data}} WHERE [[view_id]] != ''
			UNION ALL SELECT [[view_id]], [[created]] FROM {{leafen_app_person_data}} WHERE [[view_id]] != ''
		) AS [[made]] ON [[made]].[[view_id]] = [[view]].[[id]]
		WHERE [[view]].[[name]] = {:name} AND json_valid([[view]].[[config]]) AND json_type([[view]].[[config]]) = 'object'
		GROUP BY [[view]].[[id]]
		ORDER BY [[view]].[[page_id]], [[view]].[[id]]
	`).Bind(dbx.Params{"name": notionCreatedDatabaseViewName}).All(&found); err != nil {
		return err
	}
	views := make([]appDataDefaultNamedView, 0, len(found))
	for _, view := range found {
		if view.Unwritten {
			views = append(views, view)
		}
	}
	for start := 0; start < len(views); {
		end := start + 1
		for end < len(views) && views[end].PageID == views[start].PageID {
			end++
		}
		if err := clearAppDataDefaultViewNamesOnPage(app, views[start:end]); err != nil {
			return fmt.Errorf("app data first views unnamed on page %s: %w", views[start].PageID, err)
		}
		start = end
	}
	if len(found) > 0 {
		app.Logger().Info("first views an app's data setup named Default view left unnamed",
			"views", len(views), "kept as written since", len(found)-len(views))
	}
	return nil
}

// clearAppDataDefaultViewNamesOnPage takes the name away from a database
// page's first views and gives them back their last edit: they stand as the
// setup meant them, unedited, their last editor kept.
func clearAppDataDefaultViewNamesOnPage(app core.App, views []appDataDefaultNamedView) error {
	first := views[0]
	batch, err := loadStructuralMutationBatch(app, first.PageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	operations := make([]graphOperation, 0, len(views))
	for _, view := range views {
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
			ID: view.ID, DataSourceID: view.DataSourceID, ContainerID: view.ContainerID, Type: view.Type,
			Name: "", Position: view.Position, Config: json.RawMessage(view.Config),
		}})
	}
	// A view's records are its authority; the page's document keeps none of
	// it. Written by no one, a view keeps its last editor.
	if err := applyDatabaseGraphMutation(
		app, batch.doc, first.Owner, first.WorkspaceID, first.PageID, "", operations,
	); err != nil {
		return err
	}
	for _, view := range views {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_database_views}} SET [[updated]] = {:updated} WHERE [[owner]] = {:owner} AND [[id]] = {:id}
		`).Bind(dbx.Params{"updated": view.Updated, "owner": view.Owner, "id": view.ID}).Execute(); err != nil {
			return err
		}
	}
	// Its history keeps the views as they now stand.
	return recordPageHistoryRewrite(app, first.PageID, first.Owner, true)
}

// validateAppDataDefaultViewNames is its check: the tables it reads and
// writes are there.
func validateAppDataDefaultViewNames(app core.App) error {
	for _, table := range []string{
		"leafen_database_views", "leafen_app_data", "leafen_app_person_data", "leafen_ygo_structural_documents",
	} {
		if !app.HasTable(table) {
			return fmt.Errorf("app data first views unnamed: the table %s is missing", table)
		}
	}
	return nil
}
