package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A moved task database runs its sprints on, as an archive import has it do
// (publishWorkspaceArchiveSprints). The sprints go by more than their
// record: a sprint's place is its status option's own ID (sprint-current …),
// two of its properties are the sprints' to keep, and the views they are run
// from show the sprint by its place — none of which the API gives as Leafen
// keeps it — so those take the settings the bundle's have.

// sprints runs the moved task databases' sprints on.
func (mover *notionBundleMover) sprints() error {
	names := mover.names
	running := []struct {
		DataSourceID string `db:"data_source_id"`
		Title        string `db:"title"`
	}{}
	if err := names.app.DB().NewQuery(`
		SELECT [[sprints]].[[data_source_id]], [[source]].[[title]] FROM {{leafen_database_sprints}} AS [[sprints]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[sprints]].[[data_source_id]]
		WHERE [[sprints]].[[workspace_id]] = {:workspace} ORDER BY [[sprints]].[[data_source_id]]
	`).Bind(dbx.Params{"workspace": names.ids.stagingID}).All(&running); err != nil {
		return err
	}
	for _, task := range running {
		source, err := names.source(task.DataSourceID)
		if err != nil {
			return err
		}
		if source.Native == "" {
			continue
		}
		here, on, err := loadDatabaseSprints(names.app, source.Native)
		if err != nil {
			return err
		}
		version := notionBundleSettingVersion{ids: names.ids, key: "sprints:" + source.Key}
		last, err := version.last()
		if err != nil {
			return err
		}
		// Turned on here, or run on since the last time: they go on as they
		// are, but a view the run just gave what the API says of it.
		if on && last == "" {
			continue
		}
		if on && notionBundleSettingHash(databaseSprintsRunText(here)) != last {
			if err := mover.sprintViews(task.DataSourceID); err != nil {
				return err
			}
			continue
		}
		brought, err := mover.bringSprints(task.DataSourceID, source, on)
		if err != nil {
			return err
		}
		if !brought {
			if err := mover.leaveTable(notionBundleLeftSprints, source.Native, task.Title, 1, ""); err != nil {
				return err
			}
			continue
		}
		if here, _, err = loadDatabaseSprints(names.app, source.Native); err != nil {
			return err
		}
		if err := version.keep(notionBundleSettingHash(databaseSprintsRunText(here)), mover.now); err != nil {
			return err
		}
	}
	if err := names.save(); err != nil {
		return err
	}
	return mover.keepSprintViews()
}

// databaseSprintsRunText is how a database's sprints run and how far they
// are: what changes as they go on.
func databaseSprintsRunText(stored storedDatabaseSprints) string {
	encoded, _ := json.Marshal(archiveSprintsOf(stored)) // numbers and strings only
	return string(encoded)
}

func (mover *notionBundleMover) bringSprints(stagedID string, source notionBundleSource, on bool) (bool, error) {
	names := mover.names
	stored, _, err := loadDatabaseSprints(names.app, stagedID)
	if err != nil {
		return false, err
	}
	sprintsSource, err := names.source(stored.SprintsDataSourceID)
	if err != nil {
		return false, err
	}
	// A database joined to another keeps no sprints of its own.
	_, joined := mover.run.mergeTarget(source.Database)
	_, sprintsJoined := mover.run.mergeTarget(sprintsSource.Database)
	if sprintsSource.Native == "" || joined || sprintsJoined {
		return false, nil
	}
	staged := archiveSprintsOf(stored)
	value := map[string]any{}
	if err := workspaceExportAsJSON(staged, &value); err != nil {
		return false, err
	}
	if err := names.take(value); err != nil {
		return false, err
	}
	named, err := workspaceImportArchiveSprints(names.held, staged)
	if err != nil || named == nil {
		return false, err
	}
	if err := mover.sprintSettings(stored, sprintsSource, *named); err != nil {
		return false, err
	}
	pageID, err := notionMigrationDataSourcePage(names.app, source.Native)
	if err != nil {
		return false, err
	}
	// The changes above are in before the sprints are, which keep them.
	if err := names.save(); err != nil {
		return false, err
	}
	if on {
		// The bundle's went on since the last run, and these with it.
		if _, err := names.app.DB().NewQuery(`DELETE FROM {{leafen_database_sprints}} WHERE [[data_source_id]] = {:id}`).
			Bind(dbx.Params{"id": source.Native}).Execute(); err != nil {
			return false, err
		}
	}
	refused, err := publishWorkspaceArchiveSprints(names.app, workspaceImportSettingsPlace{
		authorization: mover.authorization, sourceID: source.Native, pageID: pageID, now: mover.now,
	}, *named)
	if err != nil || refused != "" {
		return false, err
	}
	return true, mover.sprintViews(stagedID)
}

// sprintSettings gives the moved Sprints database its options' own IDs, on
// the property and in every sprint, and the rollups the sprints keep their
// settings.
func (mover *notionBundleMover) sprintSettings(stored storedDatabaseSprints, source notionBundleSource, named archiveSprints) error {
	names := mover.names
	pageID, err := notionMigrationDataSourcePage(names.app, source.Native)
	if err != nil {
		return err
	}
	records, err := loadDatabasePropertyRecords(names.app, pageID)
	if err != nil {
		return err
	}
	staged := []struct {
		ID     string `db:"id"`
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	if err := names.app.DB().NewQuery(`
		SELECT [[id]], [[type]], [[config]] FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:source}
			AND ([[id]] = {:status} OR json_extract([[config]], '$.rollupLocked') = 1) ORDER BY [[id]]
	`).Bind(dbx.Params{"source": stored.SprintsDataSourceID, "status": stored.StatusPropertyID}).All(&staged); err != nil {
		return err
	}
	operations, restored := []graphOperation{}, map[string]string{}
	for _, property := range staged {
		native, err := names.property(source, stored.SprintsDataSourceID, property.ID)
		if err != nil {
			return err
		}
		held, moved := records[native]
		config, err := names.settings(json.RawMessage(property.Config), nil)
		if err != nil {
			return err
		}
		if !moved || config == nil {
			continue
		}
		if property.ID == stored.StatusPropertyID {
			for id, shown := range notionBundleOptionIDs(property.Config) {
				restored[shown] = id
			}
		}
		next := maps.Clone(held.Config)
		if next == nil {
			next = map[string]any{}
		}
		maps.Copy(next, config)
		encoded, err := json.Marshal(next)
		if err != nil {
			return err
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
			ID: native, DataSourceID: held.DataSourceID, Type: held.Type, Name: held.Name, Position: held.Position, Config: encoded,
		}})
	}
	rows := []struct {
		ID       string `db:"id"`
		Position string `db:"position"`
		Parent   string `db:"parent"`
		Value    string `db:"value"`
	}{}
	if err := names.app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[position]], COALESCE([[row]].[[subitem_parent_id]], '') AS [[parent]], [[value]].[[value]] FROM {{leafen_database_rows}} AS [[row]]
		JOIN {{leafen_database_row_values}} AS [[value]] ON [[value]].[[row_id]] = [[row]].[[id]] AND [[value]].[[property_id]] = {:status}
		WHERE ` + databaseSourceRowsSQL("[[row]]", "{:source}") + ` ORDER BY [[row]].[[id]]
	`).Bind(dbx.Params{"source": source.Native, "status": named.StatusPropertyID}).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		shown := ""
		if json.Unmarshal([]byte(row.Value), &shown) != nil || restored[shown] == "" {
			continue
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
			ID: row.ID, DataSourceID: source.Native, Position: row.Position, SubitemParentID: optionalDatabaseRowParent(row.Parent),
			Values: map[string]graphRowValue{named.StatusPropertyID: databaseSprintValue(graphValueTypeStatus, restored[shown])},
		}})
	}
	if len(operations) > 0 {
		if err := names.moved.apply(pageID, operations); err != nil {
			return err
		}
	}
	return nil
}

// sprintViews gives the views a task database's sprints are run from the
// settings the bundle's have.
func (mover *notionBundleMover) sprintViews(stagedID string) error {
	app := mover.names.app
	stored, _, err := loadDatabaseSprints(app, stagedID)
	if err != nil {
		return err
	}
	var status string
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[config]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": stored.StatusPropertyID}), &status); err != nil {
		return err
	}
	kept := map[string]bool{}
	for id := range notionBundleOptionIDs(status) {
		kept[id] = true
	}
	views := stored.views()
	for _, viewID := range append([]string{views.Current, views.Planning, views.Backlog, views.All, views.Timeline}, views.Managed...) {
		if viewID == "" {
			continue
		}
		if err := mover.sprintView(viewID, kept); err != nil {
			return err
		}
	}
	return nil
}

// sprintView gives a view the sprints are run from the settings the bundle's
// has. A run again takes it whole again where the engine just took it, as the
// source changed it, and else leaves one changed here since the last run;
// kept are the option IDs that stay as they were.
func (mover *notionBundleMover) sprintView(stagedID string, kept map[string]bool) error {
	names := mover.names
	stored := struct {
		DataSourceID string `db:"data_source_id"`
		Config       string `db:"config"`
	}{}
	if err := names.app.DB().NewQuery(`SELECT [[data_source_id]], [[config]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": stagedID}).One(&stored); err != nil {
		return refusedUnlessStorage(nil, err)
	}
	native, err := names.view(stagedID, stored.DataSourceID)
	if err != nil || native == "" {
		return err
	}
	var pageID string
	if _, err := queryRow(names.app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": native}), &pageID); err != nil || pageID == "" {
		return err
	}
	view, found, err := loadDatabaseViewRecord(names.app, pageID, native)
	if err != nil || !found {
		return err
	}
	source, err := names.viewSource(stagedID, stored.DataSourceID)
	if err != nil {
		return err
	}
	version := notionBundleSettingVersion{ids: names.ids, key: notionBundleSprintViewVersion + source}
	last, err := version.last()
	if err != nil {
		return err
	}
	written := notionBundleWrittenView{native: native, version: version}
	if last != "" {
		current, err := names.viewSettingsText(native)
		if err != nil {
			return err
		}
		taken, err := names.viewTakenAgain(source)
		if err != nil {
			return err
		}
		if !taken && notionBundleSettingHash(current) != last {
			written.changedHere = last
			mover.writtenViews = append(mover.writtenViews, written)
			return names.settleView(source, native)
		}
	}
	config, err := names.settings(json.RawMessage(stored.Config), kept)
	if err != nil || config == nil {
		return err
	}
	order, err := names.rowOrder(stored.DataSourceID, stored.Config)
	if err != nil {
		return err
	}
	setNotionBundleViewOrder(config, order)
	encoded, err := json.Marshal(config)
	if err != nil {
		return err
	}
	if err := names.moved.apply(pageID, []graphOperation{{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
		ID: native, DataSourceID: view.DataSourceID, ContainerID: view.ContainerID, Type: view.Type, Name: view.Name, Position: view.Position, Config: encoded,
	}}}); err != nil {
		return err
	}
	mover.writtenViews = append(mover.writtenViews, written)
	return names.settleView(source, native)
}

// viewTakenAgain says whether this run took a view an earlier one made from
// the API again, as the engine tells (viewChangedSince): the ledger keeps the
// text of the run before until this one ends.
func (names *notionBundleNames) viewTakenAgain(source string) (bool, error) {
	var known, staged string
	if _, err := queryRow(names.app.DB().NewQuery(`
		SELECT [[ledger]].[[state]], [[staged]].[[text]] FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
		JOIN {{leafen_notion_import_sources}} AS [[staged]] ON [[staged]].[[job_id]] = {:jobId}
			AND [[staged]].[[source_id]] = [[ledger]].[[source_id]] AND [[staged]].[[kind]] = 'view'
		WHERE [[ledger]].[[migration_id]] = {:migrationId} AND [[ledger]].[[source_id]] = {:source} AND [[ledger]].[[kind]] = 'view'
	`).Bind(dbx.Params{"jobId": names.jobID, "migrationId": names.moved.payload.MigrationID, "source": source}), &known, &staged); err != nil {
		return false, err
	}
	return known != "" && comparedText(known) != comparedText(staged), nil
}

// notionBundleWrittenView is a view that has the bundle's settings whole,
// remembered by their hash once they are saved: as this run wrote them, or
// as an earlier one did where they were changed here since.
type notionBundleWrittenView struct {
	native      string
	version     notionBundleSettingVersion
	changedHere string
}

// notionBundleSprintViewVersion starts the key a whole view is remembered by.
const notionBundleSprintViewVersion = "sprint-view:"

// keepSprintViews remembers the views of this run that are whole, and
// forgets those that no longer are, which the check compares again.
func (mover *notionBundleMover) keepSprintViews() error {
	whole := []string{}
	for _, view := range mover.writtenViews {
		hash := view.changedHere
		if hash == "" {
			current, err := mover.names.viewSettingsText(view.native)
			if err != nil {
				return err
			}
			hash = notionBundleSettingHash(current)
		}
		if err := view.version.keep(hash, mover.now); err != nil {
			return err
		}
		whole = append(whole, view.version.key)
	}
	encoded, err := json.Marshal(whole)
	if err != nil {
		return err
	}
	_, err = mover.names.app.DB().NewQuery(`
		DELETE FROM {{leafen_bundle_import_versions}} WHERE [[connection_id]] = {:connection}
			AND substr([[object_id]], 1, length({:prefix})) = {:prefix} AND [[object_id]] NOT IN (SELECT [[value]] FROM json_each({:whole}))
	`).Bind(dbx.Params{"connection": mover.names.ids.connectionID, "prefix": notionBundleSprintViewVersion, "whole": string(encoded)}).Execute()
	return err
}

// wholeBundleViews takes the check's differences of the views a bundle's
// settings came to whole: the API gives only part of what they show.
func (v *notionMigrationVerifier) wholeBundleViews() error {
	whole := []string{}
	if err := v.app.DB().NewQuery(`
		SELECT [[version]].[[object_id]] FROM {{leafen_bundle_import_versions}} AS [[version]]
		JOIN {{leafen_notion_migrations}} AS [[migration]] ON [[migration]].[[connection_id]] = [[version]].[[connection_id]]
		WHERE [[migration]].[[id]] = {:id} AND substr([[version]].[[object_id]], 1, length({:prefix})) = {:prefix}
	`).Bind(dbx.Params{"id": v.migrationID, "prefix": notionBundleSprintViewVersion}).Column(&whole); err != nil || len(whole) == 0 {
		return err
	}
	views := map[string]bool{}
	for _, key := range whole {
		_, viewID, _ := strings.Cut(key, ":view:")
		views[viewID] = true
	}
	v.remaining = slices.DeleteFunc(v.remaining, func(difference notionMigrationVerifyDifference) bool {
		return (difference.Kind == notionMigrationVerifyKindView || difference.Kind == notionMigrationVerifyKindLinkedView) && views[difference.NotionID]
	})
	return nil
}

func (names *notionBundleNames) viewSettingsText(viewID string) (string, error) {
	var config string
	_, err := queryRow(names.app.DB().NewQuery(`SELECT [[config]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": viewID}), &config)
	return config, err
}

// settleView takes back what the run said of a view's settings the API gave
// only in part, once the view has them whole.
func (names *notionBundleNames) settleView(source, native string) error {
	params := dbx.Params{"jobId": names.jobID, "migrationId": names.moved.payload.MigrationID, "issues": source + "#",
		"view": native, "dropped": notionMigrationLedgerViewDropped}
	for _, statement := range []string{
		`DELETE FROM {{leafen_notion_import_sources}}
			WHERE [[job_id]] = {:jobId} AND [[kind]] = 'issue' AND substr([[source_id]], 1, length({:issues})) = {:issues}`,
		`DELETE FROM {{leafen_notion_migration_issues}}
			WHERE [[migration_id]] = {:migrationId} AND substr([[issue_id]], 1, length({:issues})) = {:issues}`,
		`DELETE FROM {{leafen_notion_migration_ledger}}
			WHERE [[migration_id]] = {:migrationId} AND [[kind]] = {:dropped} AND [[native_id]] = {:view}`,
	} {
		if _, err := names.app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// settings are a staged view's or property's by what is here, those naming
// what didn't move left out, its options under the IDs they have here but
// those kept; nil for settings that don't read.
func (names *notionBundleNames) settings(raw json.RawMessage, kept map[string]bool) (map[string]any, error) {
	staged := map[string]any{}
	if json.Unmarshal(raw, &staged) != nil {
		return nil, nil
	}
	renamed, err := names.optionNames(staged)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(renamed, func(id, _ string) bool { return kept[id] })
	if err := names.take(staged); err != nil {
		return nil, err
	}
	encoded, err := workspaceImportArchivePageLayoutView(names.held, raw)
	if err != nil {
		return nil, err
	}
	config := map[string]any{}
	if err := json.Unmarshal(encoded, &config); err != nil {
		return nil, err
	}
	next, _ := notionBundleRenameOptions(config, renamed, false).(map[string]any)
	return next, nil
}

// notionBundleKept is the set of the option IDs a rename restores.
func notionBundleKept(restored map[string]string) map[string]bool {
	kept := map[string]bool{}
	for _, id := range restored {
		kept[id] = true
	}
	return kept
}
