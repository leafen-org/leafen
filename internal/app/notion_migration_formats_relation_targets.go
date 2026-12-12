package app

// A relation property names the data source it points at, mostly another
// database's, on another page. The reading's page layout gives each property
// of a database its place in the row pages' panel, shown, hidden or hidden
// when empty (matcher.database), and saves every property whose visibility
// changed in one change; a relation property saved without the data source it
// points at is refused as pointing at nothing, and with it the whole change.
// So every database with a relation to another database Notion hid kept all
// its properties shown, listed as read but not matched (2026-12-09: nine
// databases of a move, the relations Notion folds under "N more properties"
// spread out on each row page). The change names those data sources, the
// move's own, as the import names them when it makes the relations
// (notion_import_property_links.go).

// relationTargets adds to references the data source each relation property
// the change saves points at, where it is on another page and the move's.
func (matcher *notionMigrationFormatsMatcher) relationTargets(
	pageID string, operations []graphOperation, references *notionGraphApplyReferences,
) error {
	targets := map[string]struct{}{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertProperty || operation.Property == nil {
			continue
		}
		if target := graphRelationTarget(operation.Property.Type, operation.Property.Config); target != "" {
			targets[target] = struct{}{}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	sources, err := loadGraphReferences(matcher.app, "leafen_data_sources", targets)
	if err != nil {
		return err
	}
	for id, source := range sources {
		if source.PageID == pageID || source.Owner != matcher.payload.AuthorityOwnerID {
			continue
		}
		if references.sources == nil {
			references.sources = map[string]graphEntityReference{}
		}
		references.sources[id] = source
	}
	return nil
}
