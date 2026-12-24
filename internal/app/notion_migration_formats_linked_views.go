package app

import "ganigeorgiev.com/pocketbase/dbx"

// A linked view names its source's data source and properties, which are on
// the source's page: its settings from the reading are saved with those
// allowed, as the import made the view (linkedViewPlace.references). Without
// them every linked view's settings were refused as another page's content
// and listed as read but not saved (2026-11-23, a synthetic Notion: the views
// linked in rows made from a template, read whole, came back not saved).

// apply makes a change on a page, naming what it may on others.
func (matcher *notionMigrationFormatsMatcher) apply(pageID string, operations []graphOperation) error {
	batch, err := loadStructuralMutationBatch(matcher.app, pageID, matcher.batches)
	if err != nil {
		return err
	}
	references, err := matcher.changeReferences(pageID, operations)
	if err != nil {
		return err
	}
	return applyNotionGraphOperationsWith(matcher.app, batch, matcher.payload.AuthorityOwnerID, matcher.job.WorkspaceID,
		pageID, matcher.job.Owner, operations, references)
}

// changeReferences are what a change may name on other pages: for each view
// it saves, the view's source on another page and the properties of it the
// view names; for each relation property it saves, the data source the
// relation points at (notion_migration_formats_relation_targets.go).
func (matcher *notionMigrationFormatsMatcher) changeReferences(
	pageID string, operations []graphOperation,
) (notionGraphApplyReferences, error) {
	references := notionGraphApplyReferences{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertView || operation.View == nil {
			continue
		}
		view := operation.View
		sources, err := loadGraphReferences(matcher.app, "leafen_data_sources", map[string]struct{}{view.DataSourceID: {}})
		if err != nil {
			return notionGraphApplyReferences{}, err
		}
		source, found := sources[view.DataSourceID]
		if !found || source.PageID == pageID {
			continue
		}
		named, err := loadGraphReferences(matcher.app, "leafen_database_properties", linkedGraphViewPropertyIDs(view))
		if err != nil {
			return notionGraphApplyReferences{}, err
		}
		if references.sources == nil {
			references.sources, references.properties = map[string]graphEntityReference{}, map[string]graphEntityReference{}
		}
		references.sources[view.DataSourceID] = source
		for id, property := range named {
			if property.DataSourceID == view.DataSourceID && property.PageID == source.PageID {
				references.properties[id] = property
			}
		}
	}
	return references, matcher.relationTargets(pageID, operations, &references)
}

// viewDatabase is the Notion database whose properties a view's settings
// name: a linked view's source, by the data source the view shows, where
// the reading names the view by the block showing it; else that database.
func (matcher *notionMigrationFormatsMatcher) viewDatabase(databaseID, dataSourceID string) string {
	var source string
	// dropped read: names in the reading only; unread, the view is named by its database
	if err := matcher.app.DB().NewQuery(`
		SELECT [[source_id]] FROM {{leafen_notion_import_mappings}}
		WHERE [[job_id]]={:jobId} AND [[kind]]='data_source' AND [[native_id]]={:dataSource} LIMIT 1
	`).Bind(dbx.Params{"jobId": matcher.job.ID, "dataSource": dataSourceID}).Row(&source); err != nil || source == "" {
		return databaseID
	}
	return source
}
