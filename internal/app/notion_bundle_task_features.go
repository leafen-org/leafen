package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
)

// taskFeatures turns a moved database's sub-items, dependencies and tasks on
// as the bundle's have them, and binds its dependencies again, by the archive
// import's own rules (workspace_import_archive_task_settings.go): the API
// says no more of them than that a view shows sub-items. The first run writes
// those the database hasn't set yet; a run after it writes them again only
// where they stand as it left them.
func (mover *notionBundleMover) taskFeatures() error {
	names := mover.names
	stored := []struct {
		ID           string `db:"id"`
		Subitems     string `db:"subitems"`
		Dependencies string `db:"dependencies"`
		Tasks        string `db:"tasks"`
		Predecessor  string `db:"predecessor"`
		Successor    string `db:"successor"`
		DataKey      string `db:"data_key"`
	}{}
	if err := names.app.DB().NewQuery(`
		SELECT [[source]].[[id]], COALESCE([[features]].[[subitems_json]], 'null') AS [[subitems]],
			COALESCE([[features]].[[dependencies_json]], 'null') AS [[dependencies]], COALESCE([[features]].[[tasks_json]], 'null') AS [[tasks]],
			COALESCE([[binding]].[[predecessor_property_id]], '') AS [[predecessor]],
			COALESCE([[binding]].[[successor_property_id]], '') AS [[successor]], COALESCE([[binding]].[[data_key]], '') AS [[data_key]]
		FROM {{leafen_data_sources}} AS [[source]]
		LEFT JOIN {{leafen_database_task_features}} AS [[features]] ON [[features]].[[data_source_id]] = [[source]].[[id]]
		LEFT JOIN {{leafen_database_dependency_bindings}} AS [[binding]] ON [[binding]].[[data_source_id]] = [[source]].[[id]]
		WHERE [[source]].[[workspace_id]] = {:workspace} AND ([[features]].[[data_source_id]] IS NOT NULL OR [[binding]].[[data_source_id]] IS NOT NULL)
		ORDER BY [[source]].[[id]]
	`).Bind(dbx.Params{"workspace": names.ids.stagingID}).All(&stored); err != nil {
		return err
	}
	paired := false
	for _, held := range stored {
		source, err := names.source(held.ID)
		if err != nil {
			return err
		}
		// A database joined to another goes by that one's settings.
		if _, joined := mover.run.mergeTarget(source.Database); source.Native == "" || joined {
			continue
		}
		pageID, err := notionMigrationDataSourcePage(names.app, source.Native)
		if err != nil {
			return err
		}
		settings := []json.RawMessage{json.RawMessage(held.Subitems), json.RawMessage(held.Dependencies), json.RawMessage(held.Tasks)}
		if err := names.take(settings[0], settings[1], settings[2], held.Predecessor, held.Successor); err != nil {
			return err
		}
		version := notionBundleSettingVersion{ids: names.ids, key: "task-features:" + source.Key}
		last, err := version.last()
		if err != nil {
			return err
		}
		current, err := names.featuresHere(source.Native)
		if err != nil {
			return err
		}
		if last != "" && notionBundleSettingHash(current.text()) != last {
			continue
		}
		for index, here := range current {
			mapped := workspaceImportArchiveTaskSetting(names.held, settings[index])
			if last == "" && here != "null" && !(index == 0 && notionBundleSubitemsOfRun(here, mapped)) {
				mapped = nil
			}
			settings[index] = mapped
		}
		place := workspaceImportSettingsPlace{authorization: mover.authorization, sourceID: source.Native, pageID: pageID, now: mover.now}
		pairs, err := publishWorkspaceArchiveTaskFeatures(names.app, place, settings[0], settings[1], settings[2])
		if err != nil {
			return err
		}
		paired = paired || pairs
		if err := mover.dependencyBinding(place, held.Predecessor, held.Successor, held.DataKey); err != nil {
			return err
		}
		if current, err = names.featuresHere(source.Native); err != nil {
			return err
		}
		if err := version.keep(notionBundleSettingHash(current.text()), mover.now); err != nil {
			return err
		}
	}
	if paired {
		requestDatabaseTaskPairsAfterCommit(names.app)
	}
	return nil
}

// dependencyBinding binds a moved database's Blocked by and Blocking, when
// both moved.
func (mover *notionBundleMover) dependencyBinding(place workspaceImportSettingsPlace, predecessor, successor, dataKey string) error {
	if dataKey == "" {
		return nil
	}
	binding := archiveDependencyBinding{DataKey: dataKey}
	for staged, native := range map[string]*string{predecessor: &binding.PredecessorPropertyID, successor: &binding.SuccessorPropertyID} {
		mapped, err := workspaceImportArchiveReference(mover.names.held, staged, workspaceExportItemProperty)
		// dropped read: names in memory: one that isn't there didn't move
		if err != nil {
			return nil
		}
		*native = mapped
	}
	return publishWorkspaceArchiveDependencyBinding(mover.names.app, place.authorization, place.sourceID, place.pageID, binding, place.now)
}

// notionBundleFeatures are a database's sub-item, dependency and task
// settings as they are stored, "null" for one never set.
type notionBundleFeatures [3]string

func (features notionBundleFeatures) text() string {
	return features[0] + "\n" + features[1] + "\n" + features[2]
}

func (names *notionBundleNames) featuresHere(dataSourceID string) (notionBundleFeatures, error) {
	features := notionBundleFeatures{"null", "null", "null"}
	_, err := queryRow(names.app.DB().NewQuery(`
		SELECT COALESCE([[subitems_json]], 'null'), COALESCE([[dependencies_json]], 'null'), COALESCE([[tasks_json]], 'null')
		FROM {{leafen_database_task_features}} WHERE [[data_source_id]] = {:id}
	`).Bind(dbx.Params{"id": dataSourceID}), &features[0], &features[1], &features[2])
	return features, err
}
