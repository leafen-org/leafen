package app

import (
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A database of several data sources keeps a page layout for each, as its
// rows open: the order and visibility of that source's properties. The
// reading brings each by its data source (notion_migration_formats_reader.js)
// and the run sets each on the data source it made; what is left counts each
// once (notion_migration_formats_left.go). A reading before it read the
// first's alone, and a database of one data source has only its own.

// notionMigrationSourceFormat is a data source's page layout: its properties
// in Notion's order, and which are shown, hidden or hidden when empty; and
// the relation naming a row's sub-items (notion_migration_formats_subitems.go).
type notionMigrationSourceFormat struct {
	Order      []string          `json:"order"`
	Visibility map[string]string `json:"visibility"`
	Subitems   string            `json:"subitems,omitempty"`
}

// layouts sets the page layout of each data source of a database as read.
func (matcher *notionMigrationFormatsMatcher) layouts(databaseID string, format *notionMigrationDatabaseFormat) error {
	format.SourcesMatched = nil
	read := map[string]notionMigrationSourceFormat{databaseID: {Order: format.Order, Visibility: format.Visibility}}
	for _, collectionID := range slices.Sorted(maps.Keys(format.Sources)) {
		source, err := matcher.sourceKey(databaseID, collectionID)
		if err != nil {
			return err
		}
		if source != "" {
			read[source] = format.Sources[collectionID]
		}
	}
	for _, source := range slices.Sorted(maps.Keys(read)) {
		matched, err := matcher.layout(source, read[source])
		if err != nil {
			return err
		}
		if source == databaseID {
			format.Matched = matched
			continue
		}
		if format.SourcesMatched == nil {
			format.SourcesMatched = map[string]bool{}
		}
		format.SourcesMatched[source] = matched
	}
	return nil
}

// sourceKey is the key the import staged a database's data source under
// (notionImportDataSourceKey): the database's own for its first, "" for one
// of several that didn't come.
func (matcher *notionMigrationFormatsMatcher) sourceKey(databaseID, collectionID string) (string, error) {
	first, err := matcher.mapped(databaseID, "data_source")
	if err != nil || first == "" {
		return "", err
	}
	key := notionImportDataSourceKey(databaseID, canonicalNotionID(collectionID))
	own, err := matcher.mapped(key, "data_source")
	if err != nil {
		return "", err
	}
	if own != "" && own != first {
		return key, nil
	}
	if own == "" {
		// A database of several has a mapping for each that came.
		several, prefix := 0, notionImportDataSourceKey(databaseID, "")
		if err := matcher.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_notion_import_mappings}}
			WHERE [[job_id]]={:jobId} AND [[kind]]='data_source' AND substr([[source_id]], 1, length({:prefix}))={:prefix}`).
			Bind(dbx.Params{"jobId": matcher.job.ID, "prefix": prefix}).Row(&several); err != nil || several > 0 {
			return "", err
		}
	}
	return databaseID, nil
}
