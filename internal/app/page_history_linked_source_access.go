package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version shows a source that stands on another page now — a linked tab of
// one of its databases, a linked database's own, or one the page's own
// database held then and has since gone elsewhere — only to a reader who may
// read it there now, as the page itself shows it
// (authorizeLinkedDatabaseReadScope). For anyone else a linked tab and its
// views are left out, a linked database keeps no name, columns or rows, and a
// database of the page's own that moved where they may not go is left out
// whole, its block with it, as a sub-page's line is: its name then and now,
// its columns and its rows are its new page's.

// pageHistorySourceReader tells, of the sources of a page's versions, where
// each stands and whether the reader may read it there now.
type pageHistorySourceReader struct {
	app      core.App
	readerID string
	pageID   string
	current  pageAuthorization
	places   map[string]pageHistorySourcePlace
	readable map[string]bool
}

type pageHistorySourcePlace struct {
	ID          string `db:"id"`
	PageID      string `db:"page_id"`
	ContainerID string `db:"container_id"`
}

func newPageHistorySourceReader(app core.App, readerID, pageID string, sourceIDs []string) (*pageHistorySourceReader, error) {
	reader := &pageHistorySourceReader{
		app: withAccessMemo(app), readerID: readerID, pageID: pageID,
		places: map[string]pageHistorySourcePlace{}, readable: map[string]bool{},
	}
	for start := 0; start < len(sourceIDs); start += 500 {
		ids := []any{}
		for _, id := range sourceIDs[start:min(start+500, len(sourceIDs))] {
			ids = append(ids, id)
		}
		places := []pageHistorySourcePlace{}
		if err := app.DB().Select("source.id", "source.page_id", "COALESCE(MIN({{member}}.[[container_id]]), '') AS container_id").
			From("leafen_data_sources AS source").
			LeftJoin("leafen_database_container_sources AS member",
				dbx.NewExp("[[member.data_source_id]] = [[source.id]] AND [[member.source_container_id]] = ''")).
			Where(dbx.In("source.id", ids...)).GroupBy("source.id", "source.page_id").All(&places); err != nil {
			return nil, err
		}
		for _, place := range places {
			reader.places[place.ID] = place
		}
	}
	return reader, nil
}

// found is whether the source still exists.
func (reader *pageHistorySourceReader) found(sourceID string) bool {
	_, found := reader.places[sourceID]
	return found
}

// closed is whether the source stands on another page, where the reader may
// not read it. One gone for good stands nowhere, and is closed to no one.
func (reader *pageHistorySourceReader) closed(sourceID string) (bool, error) {
	place, found := reader.places[sourceID]
	if !found || place.PageID == reader.pageID {
		return false, nil
	}
	if allowed, checked := reader.readable[sourceID]; checked {
		return !allowed, nil
	}
	if reader.current.Page == nil {
		current, err := authorizePage(reader.app, reader.readerID, reader.pageID, permissionWorkspaceRead)
		if err != nil {
			return false, err
		}
		reader.current = current
	}
	here := func(authorized pageAuthorization, err error) (bool, error) {
		if storageFailure(err) {
			return false, err
		}
		return err == nil && authorized.Workspace.OwnerID == reader.current.Workspace.OwnerID &&
			authorized.Workspace.WorkspaceID == reader.current.Workspace.WorkspaceID, nil
	}
	allowed, err := here(authorizePageBody(reader.app, reader.readerID, place.PageID, permissionWorkspaceRead))
	// A database shared on its own shows, its page closed (database_share_access.go).
	if err == nil && !allowed && place.ContainerID != "" {
		allowed, err = here(authorizeInlineDatabase(reader.app, reader.readerID, place.PageID, place.ContainerID, pageAccessRoleView))
	}
	if err != nil {
		return false, err
	}
	reader.readable[sourceID] = allowed
	return !allowed, nil
}

// hidePageHistoryUnreadableSources leaves out of a version's databases and
// blocks the sources the reader may not read now, their names among them.
func hidePageHistoryUnreadableSources(app core.App, readerID, pageID string, response *pageHistorySnapshotResponse) error {
	ids, own := []string{}, map[string]databaseContainerBlockContent{}
	for _, database := range response.databaseTables() {
		if database.DataSourceID != "" {
			ids = append(ids, database.DataSourceID)
		}
	}
	for _, block := range response.Blocks {
		if block.Type != graphBlockTypeInlineDatabase {
			continue
		}
		if content, err := parseDatabaseContainerBlockContent(block.Content); err == nil && !content.LinkedDatabaseSource {
			own[block.ID] = content
			ids = append(ids, content.memberDataSourceIDs()...)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	reader, err := newPageHistorySourceReader(app, readerID, pageID, slices.Compact(ids))
	if err != nil {
		return err
	}
	// A database of the page's own is gone from it when every source it owned is closed, and none it links is left.
	gone := map[string]bool{}
	for blockID, content := range own {
		hidden, shown := false, false
		for _, sourceID := range content.memberDataSourceIDs() {
			closed, err := reader.closed(sourceID)
			if err != nil {
				return err
			}
			hidden, shown = hidden || closed, shown || !closed
		}
		if hidden && !shown {
			gone[blockID] = true
		}
	}
	response.Blocks = slices.DeleteFunc(response.Blocks, func(block pageHistoryBlockWire) bool { return gone[block.ID] })
	databases := make([]pageHistoryDatabaseWire, 0, len(response.Databases))
	for _, database := range response.Databases {
		shown, err := reader.leaveOutClosed(&database)
		if err != nil {
			return err
		}
		if shown {
			databases = append(databases, database)
		}
	}
	response.Databases = databases
	return nil
}

// leaveOutClosed takes what the reader may not read out of one database of a
// version, and is false for one of the page's own nothing is left of.
func (reader *pageHistorySourceReader) leaveOutClosed(database *pageHistoryDatabaseWire) (bool, error) {
	if database.FullPage {
		return true, nil
	}
	hides := func(source pageHistoryDatabaseWire) (bool, error) {
		if source.DataSourceID == "" {
			return false, nil
		}
		// A linked source gone for good has nothing left to show.
		if source.Linked && !reader.found(source.DataSourceID) {
			return true, nil
		}
		return reader.closed(source.DataSourceID)
	}
	hidden := map[string]bool{}
	first, err := hides(*database)
	if err != nil {
		return false, err
	}
	if first {
		hidden[database.DataSourceID] = true
	}
	kept := make([]pageHistoryDatabaseWire, 0, len(database.Sources))
	for _, source := range database.Sources {
		if hides, err := hides(source); err != nil {
			return false, err
		} else if hides {
			hidden[source.DataSourceID] = true
			continue
		}
		kept = append(kept, source)
	}
	if len(hidden) == 0 {
		return true, nil
	}
	if first {
		switch {
		case len(kept) > 0:
			// The database shows by the first source left, its table its own now.
			next := kept[0]
			database.DataSourceID, database.Title, database.VersionTitle, database.Linked = next.DataSourceID, next.Title, next.VersionTitle, next.Linked
			database.Properties, database.Rows, database.RowOrders, database.HasMoreRows = next.Properties, next.Rows, next.RowOrders, next.HasMoreRows
			kept[0].Properties, kept[0].Rows, kept[0].RowOrders, kept[0].HasMoreRows = nil, nil, nil, false
		case !database.Linked:
			return false, nil
		default:
			database.Closed = reader.found(database.DataSourceID)
			database.Properties, database.Rows, database.RowOrders, database.HasMoreRows = nil, nil, nil, false
			database.Title, database.VersionTitle = "", ""
		}
	}
	database.Sources = kept
	if len(kept) < 2 {
		database.Sources = nil
	}
	database.Views = slices.DeleteFunc(slices.Clone(database.Views), func(view pageHistoryDatabaseViewWire) bool {
		return hidden[view.DataSourceID]
	})
	return true, nil
}
