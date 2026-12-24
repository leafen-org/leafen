package app

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace archive brings a database's sub-item, dependency and task
// settings and its dependency binding back with it, as Notion keeps a
// database's settings when it is moved or copied. The import maps the
// properties the settings name to the imported ones, leaving out a setting
// that names a property the archive does not carry, keeps them until it
// publishes the imported pages, and then writes them with the database's
// rows in place: the binding's links are drawn from the rows' Blocked by,
// and no dependent task's dates move for the rows the import wrote.
// Sub-items or dependencies on whose pair the archive does not carry — one
// from before they became relations — get it from the job runner, asked as
// the settings are written (database_subitem_pair_upkeep.go). How its pages
// are laid out comes with them (workspace_import_archive_page_layout.go).

const (
	// workspaceImportArchiveEdgeWindow is how many rows' Blocked by one read
	// takes when the import draws a binding's links.
	workspaceImportArchiveEdgeWindow = 500
	maxWorkspaceImportArchiveDataKey = 64
)

// workspaceImportArchiveTaskSettingKeys name the properties the settings
// hold.
var workspaceImportArchiveTaskSettingKeys = []string{
	"titlePropertyId", "parentPropertyId", "subitemsPropertyId",
	"datePropertyId", "startDatePropertyId", "endDatePropertyId",
	"statusPropertyId", "assigneePropertyId", "dueDatePropertyId",
}

// workspaceImportStagedTaskSettings are an imported data source's settings
// and dependency binding, by their imported IDs.
type workspaceImportStagedTaskSettings struct {
	Subitems     json.RawMessage           `json:"subitems,omitempty"`
	Dependencies json.RawMessage           `json:"dependencies,omitempty"`
	Tasks        json.RawMessage           `json:"tasks,omitempty"`
	Binding      *archiveDependencyBinding `json:"binding,omitempty"`
	// PageLayout is how its pages are laid out, held and written with them
	// (workspace_import_archive_page_layout.go).
	PageLayout *workspaceImportStagedPageLayout `json:"pageLayout,omitempty"`
	// Its sprints, its place in the trash and its templates' schedules
	// (workspace_import_archive_database_settings.go).
	workspaceImportStagedDatabaseSettings
}

// workspaceImportArchiveTaskSettings maps an archived data source's settings
// and dependency binding; a source without them has none.
func workspaceImportArchiveTaskSettings(
	db *sql.DB, value archiveDataSourceValue,
) (*workspaceImportStagedTaskSettings, error) {
	settings := &workspaceImportStagedTaskSettings{}
	if features := value.TaskFeatures; features != nil {
		settings.Subitems = workspaceImportArchiveTaskSetting(db, features.Subitems)
		settings.Dependencies = workspaceImportArchiveTaskSetting(db, features.Dependencies)
		settings.Tasks = workspaceImportArchiveTaskSetting(db, features.Tasks)
	}
	if binding := value.DependencyBinding; binding != nil && binding.DataKey != "" &&
		len(binding.DataKey) <= maxWorkspaceImportArchiveDataKey && strings.TrimSpace(binding.DataKey) == binding.DataKey {
		predecessor, predecessorErr := workspaceImportArchiveReference(db, binding.PredecessorPropertyID, workspaceExportItemProperty)
		successor, successorErr := workspaceImportArchiveReference(db, binding.SuccessorPropertyID, workspaceExportItemProperty)
		// dropped read: a read of the archive's own file: one that fails is the archive's, refused as its input
		if predecessorErr == nil && successorErr == nil && predecessor != successor {
			settings.Binding = &archiveDependencyBinding{
				PredecessorPropertyID: predecessor, SuccessorPropertyID: successor, DataKey: binding.DataKey,
			}
		}
	}
	layout, err := workspaceImportArchivePageLayout(db, value.PageLayout)
	if err != nil {
		return nil, err
	}
	settings.PageLayout = layout
	if settings.workspaceImportStagedDatabaseSettings, err = workspaceImportArchiveDatabaseSettings(db, value); err != nil {
		return nil, err
	}
	if settings.Subitems == nil && settings.Dependencies == nil && settings.Tasks == nil && settings.Binding == nil && layout == nil && settings.none() {
		return nil, nil
	}
	return settings, nil
}

// workspaceImportArchiveTaskSetting maps the properties one setting names;
// a setting that is not an object, or names a property the archive does not
// carry, is left out.
func workspaceImportArchiveTaskSetting(db workspaceImportArchiveQueryer, raw json.RawMessage) json.RawMessage {
	setting := map[string]any{}
	if len(raw) == 0 || json.Unmarshal(raw, &setting) != nil || setting == nil {
		return nil
	}
	for _, key := range workspaceImportArchiveTaskSettingKeys {
		value, present := setting[key]
		if !present || value == nil {
			continue
		}
		id, text := value.(string)
		if !text {
			return nil
		}
		if id == "" {
			continue
		}
		mapped, err := workspaceImportArchiveReference(db, id, workspaceExportItemProperty)
		// dropped read: a read of the archive's own file: one that fails is the archive's, its setting left out
		if err != nil {
			return nil
		}
		setting[key] = mapped
	}
	encoded, err := json.Marshal(setting)
	if err != nil {
		return nil
	}
	return encoded
}

// holdWorkspaceImportArchiveTaskSettings keeps an imported data source's
// settings until the import publishes its pages.
func holdWorkspaceImportArchiveTaskSettings(
	app core.App, jobID, sourceID string, settings workspaceImportStagedTaskSettings,
) error {
	encoded, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_archive_import_task_settings}} ([[job_id]], [[data_source_id]], [[settings_json]])
		VALUES ({:jobId}, {:sourceId}, {:settings})
		ON CONFLICT ([[job_id]], [[data_source_id]]) DO UPDATE SET [[settings_json]] = excluded.[[settings_json]]
	`).Bind(dbx.Params{"jobId": jobID, "sourceId": sourceID, "settings": string(encoded)}).Execute()
	return err
}

// publishWorkspaceArchiveTaskSettings writes the settings the import kept for
// its data sources, on a page or in a database page's body, now that their
// rows are in place: a setting only while
// every property it names is still the data source's, and the dependency
// binding with the links its rows' Blocked by draw.
func publishWorkspaceArchiveTaskSettings(
	txApp core.App, jobID string, authorization workspaceAuthorization, now time.Time, moved bool, left *workspaceImportLeftOuts,
) error {
	held := []struct {
		SourceID string `db:"data_source_id"`
		PageID   string `db:"page_id"`
		Settings string `db:"settings_json"`
	}{}
	if err := txApp.DB().NewQuery(`
		SELECT [[held]].[[data_source_id]], [[source]].[[page_id]], [[held]].[[settings_json]]
		FROM {{leafen_workspace_archive_import_task_settings}} AS [[held]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[held]].[[data_source_id]]
			AND [[source]].[[owner]] = {:ownerId} AND [[source]].[[workspace_id]] = {:workspaceId}
		WHERE [[held]].[[job_id]] = {:jobId}
		ORDER BY [[held]].[[data_source_id]]
	`).Bind(dbx.Params{
		"jobId": jobID, "ownerId": authorization.OwnerID, "workspaceId": authorization.WorkspaceID,
	}).All(&held); err != nil {
		return err
	}
	paired := false
	for _, source := range held {
		settings := workspaceImportStagedTaskSettings{}
		if json.Unmarshal([]byte(source.Settings), &settings) != nil {
			continue
		}
		place := workspaceImportSettingsPlace{
			authorization: authorization, sourceID: source.SourceID, pageID: source.PageID, moved: moved, now: now,
		}
		pairs, err := publishWorkspaceArchiveTaskFeatures(txApp, place, settings.Subitems, settings.Dependencies, settings.Tasks)
		if err != nil {
			return err
		}
		paired = paired || pairs
		if settings.PageLayout != nil {
			places, err := publishWorkspaceArchivePageLayout(
				txApp, authorization, source.SourceID, source.PageID, *settings.PageLayout, now,
			)
			if err != nil {
				return err
			}
			left.add(places...)
		}
		places, err := publishWorkspaceArchiveDatabaseSettings(txApp, place, settings.workspaceImportStagedDatabaseSettings)
		if err != nil {
			return err
		}
		left.add(places...)
		if settings.Binding != nil {
			if err := publishWorkspaceArchiveDependencyBinding(
				txApp, authorization, source.SourceID, source.PageID, *settings.Binding, now,
			); err != nil {
				return err
			}
		}
	}
	// Sub-items or dependencies on without a pair the archive carried get
	// theirs from the job runner once the import is in.
	if paired {
		requestDatabaseTaskPairsAfterCommit(txApp)
	}
	// A data source an older archive brought from the trash without its
	// record there, in no database, goes to the trash as one of its own.
	if err := keepOrphanDataSourcesInTrashOf(txApp, authorization.WorkspaceID); err != nil {
		return err
	}
	_, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_workspace_archive_import_task_settings}} WHERE [[job_id]] = {:jobId}`).
		Bind(dbx.Params{"jobId": jobID}).Execute()
	return err
}

// publishWorkspaceArchiveTaskFeatures writes a data source's sub-item,
// dependency and task settings, each only while every property it names is
// still the data source's, and says whether one of them has a pair to keep.
func publishWorkspaceArchiveTaskFeatures(
	txApp core.App, place workspaceImportSettingsPlace, subitemSetting, dependencySetting, taskSetting json.RawMessage,
) (bool, error) {
	written := [3]string{}
	for index, setting := range []json.RawMessage{subitemSetting, dependencySetting, taskSetting} {
		text, err := workspaceArchivePublishedTaskSetting(txApp, place.sourceID, setting)
		if err != nil {
			return false, err
		}
		written[index] = text
	}
	subitems, dependencies, tasks := written[0], written[1], written[2]
	if subitems == "null" && dependencies == "null" && tasks == "null" {
		return false, nil
	}
	// A wiki's settings the wiki's publishing wrote give way to the ones the
	// archive carried.
	_, err := txApp.DB().NewQuery(`
		INSERT INTO {{leafen_database_task_features}}
			([[data_source_id]], [[owner]], [[workspace_id]], [[page_id]], [[authority_revision]],
			 [[subitems_json]], [[dependencies_json]], [[tasks_json]], [[created_at]], [[updated_at]])
		VALUES ({:source}, {:owner}, {:workspaceId}, {:pageId}, 1, {:subitems}, {:dependencies}, {:tasks}, {:now}, {:now})
		ON CONFLICT ([[data_source_id]]) DO UPDATE SET
			[[subitems_json]] = CASE WHEN excluded.[[subitems_json]] != 'null' THEN excluded.[[subitems_json]]
				ELSE {{leafen_database_task_features}}.[[subitems_json]] END,
			[[dependencies_json]] = CASE WHEN excluded.[[dependencies_json]] != 'null' THEN excluded.[[dependencies_json]]
				ELSE {{leafen_database_task_features}}.[[dependencies_json]] END,
			[[tasks_json]] = CASE WHEN excluded.[[tasks_json]] != 'null' THEN excluded.[[tasks_json]]
				ELSE {{leafen_database_task_features}}.[[tasks_json]] END,
			[[authority_revision]] = {{leafen_database_task_features}}.[[authority_revision]] + 1,
			[[updated_at]] = excluded.[[updated_at]]
	`).Bind(dbx.Params{
		"source": place.sourceID, "owner": place.authorization.OwnerID, "workspaceId": place.authorization.WorkspaceID,
		"pageId": place.pageID, "subitems": subitems, "dependencies": dependencies, "tasks": tasks,
		"now": place.now.UTC().Format(time.RFC3339Nano),
	}).Execute()
	return subitems != "null" || dependencies != "null", err
}

// workspaceArchivePublishedTaskSetting is a kept setting as it is written,
// or null when a property it names is not the data source's.
func workspaceArchivePublishedTaskSetting(app core.App, sourceID string, raw json.RawMessage) (string, error) {
	setting := map[string]any{}
	if len(raw) == 0 || json.Unmarshal(raw, &setting) != nil || setting == nil {
		return "null", nil
	}
	for _, key := range workspaceImportArchiveTaskSettingKeys {
		id, _ := setting[key].(string)
		if id == "" {
			continue
		}
		owned, err := workspaceArchiveSourceProperty(app, sourceID, id, "")
		if err != nil || !owned {
			return "null", err
		}
	}
	return string(raw), nil
}

// workspaceArchiveSourceProperty reports whether the property is the data
// source's, of the type given when one is.
func workspaceArchiveSourceProperty(app core.App, sourceID, propertyID, kind string) (bool, error) {
	found := 0
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_database_properties}}
		WHERE [[id]] = {:propertyId} AND [[data_source_id]] = {:sourceId} AND ({:kind} = '' OR [[type]] = {:kind})
	`).Bind(dbx.Params{"propertyId": propertyID, "sourceId": sourceID, "kind": kind}).Row(&found)
	return found > 0, err
}

// publishWorkspaceArchiveDependencyBinding binds a data source's Blocked by
// and Blocking again and draws the links its rows' Blocked by make, as
// writing a row's Blocked by draws them.
func publishWorkspaceArchiveDependencyBinding(
	txApp core.App, authorization workspaceAuthorization, sourceID, pageID string,
	binding archiveDependencyBinding, now time.Time,
) error {
	for _, propertyID := range []string{binding.PredecessorPropertyID, binding.SuccessorPropertyID} {
		owned, err := workspaceArchiveSourceProperty(txApp, sourceID, propertyID, graphValueTypeRelation)
		if err != nil || !owned {
			return err
		}
	}
	stamp := now.UnixMilli()
	result, err := txApp.DB().NewQuery(`
		INSERT INTO {{leafen_database_dependency_bindings}}
			([[data_source_id]], [[owner]], [[workspace_id]], [[page_id]], [[predecessor_property_id]],
			 [[successor_property_id]], [[data_key]], [[revision]], [[created]], [[updated]])
		VALUES ({:source}, {:owner}, {:workspaceId}, {:pageId}, {:predecessor}, {:successor}, {:dataKey}, 1, {:now}, {:now})
		ON CONFLICT ([[data_source_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"source": sourceID, "owner": authorization.OwnerID, "workspaceId": authorization.WorkspaceID, "pageId": pageID,
		"predecessor": binding.PredecessorPropertyID, "successor": binding.SuccessorPropertyID,
		"dataKey": binding.DataKey, "now": stamp,
	}).Execute()
	if err != nil {
		return err
	}
	if bound, err := result.RowsAffected(); err != nil || bound == 0 {
		return err
	}
	cursor := ""
	for {
		values := []struct {
			RowID string `db:"row_id"`
			Value string `db:"value"`
		}{}
		if err := txApp.DB().NewQuery(`
			SELECT [[value]].[[row_id]], [[value]].[[value]]
			FROM {{leafen_database_row_values}} AS [[value]]
			JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[value]].[[row_id]]
			WHERE [[row]].[[data_source_id]] = {:source} AND ` + databasePropertyValuesSQL("[[value]]", "{:predecessor}") + `
				AND [[value]].[[row_id]] > {:cursor}
			ORDER BY [[value]].[[row_id]] LIMIT {:limit}
		`).Bind(dbx.Params{
			"source": sourceID, "predecessor": binding.PredecessorPropertyID, "cursor": cursor,
			"limit": workspaceImportArchiveEdgeWindow,
		}).All(&values); err != nil {
			return err
		}
		for _, value := range values {
			predecessors := []string{}
			if json.Unmarshal([]byte(value.Value), &predecessors) != nil {
				continue
			}
			for _, predecessor := range predecessors {
				if predecessor == "" || predecessor == value.RowID {
					continue
				}
				if _, err := txApp.DB().NewQuery(`
					INSERT INTO {{leafen_database_dependency_edges}}
						([[id]], [[owner]], [[workspace_id]], [[page_id]], [[data_source_id]], [[data_key]],
						 [[predecessor_row_id]], [[successor_row_id]], [[created]], [[updated]])
					SELECT {:id}, {:owner}, {:workspaceId}, {:pageId}, {:source}, {:dataKey}, {:predecessor}, {:successor}, {:now}, {:now}
					WHERE EXISTS (SELECT 1 FROM {{leafen_database_rows}} WHERE [[id]] = {:predecessor} AND [[data_source_id]] = {:source})
					ON CONFLICT DO NOTHING
				`).Bind(dbx.Params{
					"id": databaseDependencyEdgeID(sourceID, predecessor, value.RowID), "owner": authorization.OwnerID,
					"workspaceId": authorization.WorkspaceID, "pageId": pageID, "source": sourceID,
					"dataKey": binding.DataKey, "predecessor": predecessor, "successor": value.RowID, "now": stamp,
				}).Execute(); err != nil {
					return err
				}
			}
		}
		if len(values) < workspaceImportArchiveEdgeWindow {
			return nil
		}
		cursor = values[len(values)-1].RowID
	}
}
