package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An inline database of two or more sources of its own shows in a version
// as it does now: the version's preview draws
// its tabs, each of its sources' tabs showing that source's table then,
// headed by that source's name; the restore window names each source by its
// name and counts the sources, not the database ("데이터베이스 3개" for it and
// the database of one). Sources lists them in the database's order, each with
// its name now as the restore window names it, and, in a version's preview,
// the table of each past the first, whose first is the database's own table.
// A source it shows from another database follows its own, marked Linked:
// the preview draws its tab too, which names the database "↗ 〈source〉"
// and shows its table faded under a word that the version doesn't keep a
// linked database's content — the rows the version holds of it when the
// source's database is on the same page, none when it is elsewhere. A
// restore neither counts nor names a linked view among the databases it
// brings back, so the restore window leaves the linked ones out
// (PageHistoryRestorePanel.tsx). One whose source the
// reader may not read now is left out for them
// (page_history_linked_source_access.go).

// pageHistoryDatabaseSources names the sources an inline database block
// shows, its own out of the trash (pageHistoryShownSources) and then those it
// links, when it shows two or more.
func pageHistoryDatabaseSources(app core.App, blockID string, entry structuralBlockMetadata) ([]pageHistoryDatabaseWire, error) {
	content, read := pageHistoryDatabaseContent(entry)
	if !read || entry.Type != graphBlockTypeInlineDatabase {
		return nil, nil
	}
	own := pageHistoryShownSources(entry, content)
	linked := content.linkedMemberList()
	if len(own)+len(linked) < 2 {
		return nil, nil
	}
	ids := make([]any, 0, len(own)+len(linked))
	for _, id := range own {
		ids = append(ids, id)
	}
	for _, member := range linked {
		ids = append(ids, member.DataSourceID)
	}
	stored := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	if err := app.DB().Select("id", "title").From("leafen_data_sources").
		Where(dbx.In("id", ids...)).All(&stored); err != nil {
		return nil, err
	}
	titles := make(map[string]string, len(stored))
	for _, source := range stored {
		titles[source.ID] = source.Title
	}
	sources := make([]pageHistoryDatabaseWire, 0, len(ids))
	for index, id := range ids {
		if title, found := titles[id.(string)]; found {
			sources = append(sources, pageHistoryDatabaseWire{BlockID: blockID, DataSourceID: id.(string), Title: title, Linked: index >= len(own)})
		}
	}
	if len(sources) < 2 {
		return nil, nil
	}
	return sources, nil
}

// fillPageHistoryDatabaseSourceTables sets the table of each source past a
// database's first as the version had it, as the database's own table is
// set (fillPageHistoryDatabaseTable): a linked one's rows only where its
// database is on the version's page.
func fillPageHistoryDatabaseSourceTables(
	app core.App, pageID string, database *pageHistoryDatabaseWire, states map[string]pageHistoryDatabaseState, then *pageHistoryThen,
) error {
	for index := range database.Sources {
		source := &database.Sources[index]
		if source.DataSourceID == database.DataSourceID {
			continue
		}
		// A linked source whose database is on another page: the version
		// holds none of its rows, only its columns as they are now.
		limit := pageHistoryDatabasePreviewRows
		if source.Linked {
			sourcePage := ""
			if err := app.DB().Select("page_id").From("leafen_data_sources").
				Where(dbx.HashExp{"id": source.DataSourceID}).Row(&sourcePage); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if sourcePage != pageID {
				limit = 0
			}
		}
		if err := fillPageHistoryDatabaseTableRows(app, source, source.DataSourceID, states[source.DataSourceID], then, limit); err != nil {
			return err
		}
		source.HasMoreRows = source.HasMoreRows && limit > 0
	}
	return nil
}

// databaseTables are each table a version's databases show: each
// database's own and its further sources', for what reads or leaves out
// their rows and values (page_history_property_access.go).
func (response *pageHistorySnapshotResponse) databaseTables() []*pageHistoryDatabaseWire {
	tables := []*pageHistoryDatabaseWire{}
	for index := range response.Databases {
		database := &response.Databases[index]
		tables = append(tables, database)
		for source := range database.Sources {
			tables = append(tables, &database.Sources[source])
		}
	}
	return tables
}
