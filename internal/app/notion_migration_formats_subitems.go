package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Which relation nests a database's sub-items Notion's API doesn't say, and
// what it does give can't always tell (notion_import_subitem_pair.go). The
// reading of the person's own Notion says it outright: a data source names
// the relation that shows a row's sub-items, the one chosen for them in its
// settings (seen 2026-12-23), and names none with sub-items off. So a
// migration with a reading nests by that relation. One that came before the
// views are made tells them as they are made; one that comes after brings
// what the run then couldn't tell, or told as another relation: the views
// take their sub-items settings, their rows nest, and the report no longer
// says the relation isn't known. Sub-items a person turned off or pointed at
// another relation in Leafen stay as they are.

// readSubitemPair is the pair the migration's reading says a data source's
// sub-items nest by, none where it says none, whether the run has yet to match
// that reading, and whether there is one that has the data source.
func (linker *notionImportLinker) readSubitemPair(dataSourceKey string, pairs [][2]notionImportSelfRelation) (*databaseSubitemPair, bool, bool, error) {
	if linker.payload.MigrationID == "" || len(pairs) == 0 {
		return nil, false, false, nil
	}
	databaseID, sourceID, _ := strings.Cut(dataSourceKey, notionImportDataSourceKeyMarker)
	value := ""
	found, err := queryRow(linker.app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_notion_migration_formats}}
		WHERE [[migration_id]]={:id} AND [[kind]]='database' AND [[notion_id]]={:database}`).
		Bind(dbx.Params{"id": linker.payload.MigrationID, "database": canonicalNotionID(databaseID)}), &value)
	if err != nil || !found {
		return nil, false, false, err
	}
	read := notionMigrationDatabaseFormat{}
	if err := json.Unmarshal([]byte(value), &read); err != nil {
		return nil, false, false, err
	}
	named, has := read.Subitems, true
	if sourceID != "" {
		named, has = "", false
		for id, source := range read.Sources {
			if canonicalNotionID(id) == canonicalNotionID(sourceID) {
				named, has = source.Subitems, true
			}
		}
	}
	if named == "" {
		return nil, false, has, nil
	}
	reader, _, err := loadNotionMigrationFormatsReader(linker.app, linker.payload.MigrationID)
	if err != nil {
		return nil, false, false, err
	}
	named = notionImportPropertyKey(named)
	for _, pair := range pairs {
		if pair[0].NotionID == named || pair[1].NotionID == named {
			return notionImportSubitemPairFrom(pair, pair[0].NotionID == named), reader.AppliedAt < reader.ReadAt, true, nil
		}
	}
	return nil, false, has, nil
}

// takeReadSubitemPair has a converter nest by the pair the reading names,
// keeping how it converts without it for a view a run made before the
// reading came.
func (linker *notionImportLinker) takeReadSubitemPair(
	converter *notionImportViewConverter, said notionImportSubitemsSaid, dataSourceKey string, pairs [][2]notionImportSelfRelation,
) error {
	pair, fresh, has, err := linker.readSubitemPair(dataSourceKey, pairs)
	if err != nil {
		return err
	}
	if converter.subitemsRead = has; pair == nil {
		if has && !said.nested {
			// Off there, whatever a relation is named.
			converter.subitems, converter.subitemsUntold = nil, false
		}
		return nil
	}
	// It says they are on too, which the views may not (notion_import_subitems_unsaid.go).
	if fresh && (converter.subitems == nil || *converter.subitems != *pair || !said.nested) {
		unread := *converter
		converter.subitemsUnread = &unread
	}
	converter.subitems, converter.subitemsUntold = pair, false
	return nil
}

// subitemUnread says whether a row was a sub-item by the pair told without
// the reading, which placed it in the views.
func (linker *notionImportLinker) subitemUnread(pair databaseSubitemPair) func(string) (bool, error) {
	return func(rowID string) (bool, error) {
		value := ""
		found, err := queryRow(linker.app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]]={:row} AND [[property_id]]={:property}`).
			Bind(dbx.Params{"row": rowID, "property": pair.Parent}), &value)
		return found && len(graphRelationRowIDs(json.RawMessage(value))) > 0, err
	}
}

// subitems nests each data source of a database by the relation the reading
// names, where the run made its views without knowing it.
func (matcher *notionMigrationFormatsMatcher) subitems(databaseID string, format notionMigrationDatabaseFormat) error {
	keys := []string{}
	if format.Subitems != "" {
		keys = append(keys, databaseID)
	}
	for collectionID, source := range format.Sources {
		if source.Subitems == "" {
			continue
		}
		if key, err := matcher.sourceKey(databaseID, collectionID); err != nil {
			return err
		} else if key != "" && key != databaseID {
			keys = append(keys, key)
		}
	}
	for _, key := range keys {
		if err := matcher.sourceSubitems(key); err != nil {
			return err
		}
	}
	return nil
}

func (matcher *notionMigrationFormatsMatcher) sourceSubitems(dataSourceKey string) error {
	dataSourceID, err := matcher.mapped(dataSourceKey, "data_source")
	if err != nil || dataSourceID == "" {
		return err
	}
	if matcher.linker == nil {
		run, err := loadNotionMigrationRunPlan(matcher.app, matcher.job.Owner, matcher.payload)
		if err != nil {
			return err
		}
		matcher.linker = newNotionImportLinker(matcher.app, matcher.job, matcher.payload, run, matcher.batches)
	}
	linker := matcher.linker
	pageID, err := linker.dataSourcePage(dataSourceID)
	if err != nil || pageID == "" {
		return err
	}
	converter, err := linker.viewConverter(dataSourceID, dataSourceKey, pageID)
	if err != nil || converter.subitemsUnread == nil || !converter.subitemsNest {
		return err
	}
	if on, _, err := notionImportSubitemsOn(matcher.app, dataSourceID); err != nil || on != nil && on.Parent == converter.subitems.Parent {
		return err
	}
	views := []storedNotionSource{}
	if err := matcher.app.DB().NewQuery(`
		SELECT [[sequence]], [[source_id]], [[kind]], [[parent_source_id]], [[parent_kind]], [[position]], [[title]], [[text]]
		FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]]='view'
			AND COALESCE(NULLIF(json_extract([[text]], '$.dataSourceKey'), ''), [[parent_source_id]])={:key}
		ORDER BY [[sequence]]
	`).Bind(dbx.Params{"jobId": matcher.job.ID, "key": dataSourceKey}).All(&views); err != nil {
		return err
	}
	for _, source := range views {
		plan := notionImportViewPlan{}
		if json.Unmarshal([]byte(source.Text), &plan) != nil {
			continue
		}
		viewID, err := linker.lookup(source.SourceID, "view")
		if err != nil {
			return err
		}
		if viewID == "" {
			continue
		}
		if err := linker.correctView(source, plan, viewID); err != nil {
			return err
		}
		// One Leafen refused to change still says so.
		if untold, err := notionMigrationLedgerState(matcher.app, matcher.payload.MigrationID, source.SourceID, notionMigrationLedgerViewDropped); err != nil {
			return err
		} else if strings.Contains(untold, notionImportIssueViewSubitemsRelationUnknown) {
			continue
		}
		if err := matcher.forgetUntoldSubitems(source.SourceID); err != nil {
			return err
		}
	}
	return nil
}

// forgetUntoldSubitems takes back that a view's relation isn't known, or
// whether its sub-items are on.
func (matcher *notionMigrationFormatsMatcher) forgetUntoldSubitems(viewSourceID string) error {
	params := dbx.Params{
		"jobId": matcher.job.ID, "migrationId": matcher.payload.MigrationID,
		"issue":  viewSourceID + "#" + notionImportIssueViewSubitemsRelationUnknown,
		"unsaid": viewSourceID + "#" + notionImportIssueViewSubitemsNotSaid,
	}
	for _, statement := range []string{
		`DELETE FROM {{leafen_notion_import_sources}} WHERE [[job_id]]={:jobId} AND [[kind]]='issue' AND [[source_id]] IN ({:issue},{:unsaid})`,
		`DELETE FROM {{leafen_notion_migration_issues}} WHERE [[migration_id]]={:migrationId} AND [[issue_id]] IN ({:issue},{:unsaid})`,
	} {
		if _, err := matcher.app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}
