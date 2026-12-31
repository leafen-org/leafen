package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A duplicated or copied database keeps its sub-item, dependency and task
// settings and what it was made as (data_source_starter_identity.go). The
// copy takes
// them once all its rows are in place, so that no dependent task's dates move
// for the rows the copy wrote; they name the copy's own properties, and what
// they need of one the copy leaves out — a relation to what isn't copied, a
// property closed to its maker — goes with it (copiedTaskFeature).

// copyPageDuplicationTaskFeatures gives the databases the published pages
// hold the settings of the databases they copy.
func copyPageDuplicationTaskFeatures(
	app core.App, job storedPageDuplicationJob, items []storedPageDuplicationItem,
) error {
	for _, item := range items {
		sourceIDs, err := pageDuplicationSourceIDs(app, item.SourcePageID)
		if err != nil {
			return err
		}
		if err := copyDatabaseTaskFeatures(app, job.ID, job.OwnerID, job.WorkspaceID, sourceIDs); err != nil {
			return err
		}
		if err := copyDataSourceStarterIdentity(app, job.ID, sourceIDs); err != nil {
			return err
		}
		if err := copyDatabasePageLayouts(app, job.ID, job.ActorID, job.WorkspaceID, sourceIDs); err != nil {
			return err
		}
		if err := copyDatabasePropertyAccess(app, job.ID, job.ActorID, job.WorkspaceID, sourceIDs); err != nil {
			return err
		}
	}
	return nil
}

// pageDuplicationSourceIDs are the data sources on a page a copy copies.
func pageDuplicationSourceIDs(app core.App, sourcePageID string) ([]string, error) {
	sourceIDs := []string{}
	err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_data_sources}} WHERE [[page_id]] = {:sourcePageId} ORDER BY [[id]]
	`).Bind(dbx.Params{"sourcePageId": sourcePageID}).Column(&sourceIDs)
	return sourceIDs, err
}

// blockCopySourceIDs are the data sources a block copy copies.
func blockCopySourceIDs(app core.App, jobID string) ([]string, error) {
	sourceIDs := []string{}
	err := app.DB().NewQuery(`
		SELECT [[data_source_id]] FROM {{leafen_block_move_database_scopes}} WHERE [[job_id]] = {:jobId}
		ORDER BY [[data_source_id]]
	`).Bind(dbx.Params{"jobId": jobID}).Column(&sourceIDs)
	return sourceIDs, err
}

// copyBlockCopyTaskFeatures gives the databases a block copy made the
// settings of the databases they copy.
func copyBlockCopyTaskFeatures(app core.App, job storedBlockMoveJob) error {
	sourceIDs, err := blockCopySourceIDs(app, job.ID)
	if err != nil {
		return err
	}
	if err := copyDatabaseTaskFeatures(app, job.ID, job.OwnerID, job.WorkspaceID, sourceIDs); err != nil {
		return err
	}
	if err := copyDataSourceStarterIdentity(app, job.ID, sourceIDs); err != nil {
		return err
	}
	if err := copyDatabasePageLayouts(app, job.ID, job.ActorID, job.WorkspaceID, sourceIDs); err != nil {
		return err
	}
	return copyDatabasePropertyAccess(app, job.ID, job.ActorID, job.WorkspaceID, sourceIDs)
}

// copyDatabaseTaskFeatures writes, for each copied data source, the settings
// of the source it copies, its property IDs mapped to the copy's, on the page
// holding the copy.
func copyDatabaseTaskFeatures(app core.App, jobID, ownerID, workspaceID string, sourceIDs []string) error {
	if len(sourceIDs) == 0 {
		return nil
	}
	copies, err := pageDuplicationReferenceMappings(app, jobID, "data_source", sourceIDs)
	if err != nil {
		return err
	}
	params := dbx.Params{}
	placeholders := make([]string, 0, len(sourceIDs))
	for index, sourceID := range sourceIDs {
		key := fmt.Sprintf("featureSource%d", index)
		params[key] = sourceID
		placeholders = append(placeholders, "{:"+key+"}")
	}
	features := []struct {
		SourceID     string `db:"data_source_id"`
		Subitems     string `db:"subitems_json"`
		Dependencies string `db:"dependencies_json"`
		Tasks        string `db:"tasks_json"`
		// The two relations its dependencies are, "" for none.
		Predecessor string `db:"predecessor_property_id"`
		Successor   string `db:"successor_property_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[features]].[[data_source_id]], [[features]].[[subitems_json]], [[features]].[[dependencies_json]], [[features]].[[tasks_json]],
			COALESCE([[binding]].[[predecessor_property_id]], '') AS [[predecessor_property_id]],
			COALESCE([[binding]].[[successor_property_id]], '') AS [[successor_property_id]]
		FROM {{leafen_database_task_features}} AS [[features]]
		LEFT JOIN {{leafen_database_dependency_bindings}} AS [[binding]] ON [[binding]].[[data_source_id]] = [[features]].[[data_source_id]]
		WHERE [[features]].[[data_source_id]] IN (` + joinSQL(placeholders) + `)
		ORDER BY [[features]].[[data_source_id]]
	`).Bind(params).All(&features); err != nil {
		return err
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	for _, feature := range features {
		target := copies[feature.SourceID]
		if target == "" {
			continue
		}
		settings := []json.RawMessage{json.RawMessage(feature.Subitems), json.RawMessage(feature.Dependencies), json.RawMessage(feature.Tasks)}
		if settings[0], err = copiedTaskFeature(app, jobID, settings[0], nil, "parentPropertyId", "subitemsPropertyId"); err != nil {
			return err
		}
		if settings[1], err = copiedTaskFeature(app, jobID, settings[1], []string{feature.Predecessor, feature.Successor}); err != nil {
			return err
		}
		if settings[2], err = copiedTaskFeature(app, jobID, settings[2], nil, "assigneePropertyId"); err != nil {
			return err
		}
		remapped, err := remapPageDuplicationDatabaseJSON(app, jobID, settings)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_database_task_features}}
				([[data_source_id]], [[owner]], [[workspace_id]], [[page_id]], [[authority_revision]],
				 [[subitems_json]], [[dependencies_json]], [[tasks_json]], [[created_at]], [[updated_at]])
			SELECT [[source]].[[id]], {:owner}, {:workspaceId}, [[source]].[[page_id]], 1,
				{:subitems}, {:dependencies}, {:tasks}, {:now}, {:now}
			FROM {{leafen_data_sources}} AS [[source]] WHERE [[source]].[[id]] = {:source}
			ON CONFLICT ([[data_source_id]]) DO NOTHING
		`).Bind(dbx.Params{
			"source": target, "owner": ownerID, "workspaceId": workspaceID,
			"subitems": string(remapped[0]), "dependencies": string(remapped[1]), "tasks": string(remapped[2]),
			"now": stamp,
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// copiedTaskFeature is one of a database's task settings as a copy takes it:
// turned off where the copy leaves out a property they stand on — one of on, or
// one they name by a key — and without any other the copy leaves out.
func copiedTaskFeature(app core.App, jobID string, raw json.RawMessage, on []string, keys ...string) (json.RawMessage, error) {
	settings := map[string]any{}
	if json.Unmarshal(raw, &settings) != nil {
		return raw, nil
	}
	for _, key := range keys {
		on = append(on, mapString(settings, key))
	}
	named := []string{}
	name := func(id string) {
		if id != "" && !slices.Contains(named, id) {
			named = append(named, id)
		}
	}
	for _, id := range on {
		name(id)
	}
	for key := range settings {
		if strings.HasSuffix(key, "PropertyId") {
			name(mapString(settings, key))
		}
	}
	if len(named) == 0 {
		return raw, nil
	}
	copied, err := pageDuplicationReferenceMappings(app, jobID, "property", named)
	if err != nil || len(copied) == len(named) {
		return raw, err
	}
	for _, id := range on {
		if id != "" && copied[id] == "" {
			return json.RawMessage(`null`), nil
		}
	}
	for key := range settings {
		if id := mapString(settings, key); id != "" && strings.HasSuffix(key, "PropertyId") && copied[id] == "" {
			delete(settings, key)
		}
	}
	return json.Marshal(settings)
}
