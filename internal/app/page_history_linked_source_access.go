package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version shows a source another database owns — a linked tab of one of
// its databases, or a linked database's own — only to a reader who may read
// that database's page now, as the page itself shows it
// (authorizeLinkedDatabaseReadScope): for anyone else the linked tab and
// its views are left out, and a linked database keeps no name, columns or
// rows.

// hidePageHistoryUnreadableLinkedSources leaves out of a version's databases
// the linked sources the reader may not read now, their names among them.
func hidePageHistoryUnreadableLinkedSources(app core.App, readerID, pageID string, response *pageHistorySnapshotResponse) error {
	ids := []any{}
	for _, database := range response.Databases {
		if database.Linked && database.DataSourceID != "" {
			ids = append(ids, database.DataSourceID)
		}
		for _, source := range database.Sources {
			if source.Linked {
				ids = append(ids, source.DataSourceID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	stored := []struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
	}{}
	if err := app.DB().Select("id", "page_id").From("leafen_data_sources").Where(dbx.In("id", ids...)).All(&stored); err != nil {
		return err
	}
	pages := make(map[string]string, len(stored))
	for _, source := range stored {
		pages[source.ID] = source.PageID
	}
	current, err := authorizePage(app, readerID, pageID, permissionWorkspaceRead)
	if err != nil {
		return err
	}
	readable := map[string]bool{pageID: true}
	reads := func(sourceID string) (bool, error) {
		sourcePage, found := pages[sourceID]
		if !found {
			return false, nil
		}
		if allowed, checked := readable[sourcePage]; checked {
			return allowed, nil
		}
		authorized, err := authorizePageBody(app, readerID, sourcePage, permissionWorkspaceRead)
		if storageFailure(err) {
			return false, err
		}
		allowed := err == nil && authorized.Workspace.OwnerID == current.Workspace.OwnerID &&
			authorized.Workspace.WorkspaceID == current.Workspace.WorkspaceID
		readable[sourcePage] = allowed
		return allowed, nil
	}
	for index := range response.Databases {
		database := &response.Databases[index]
		hidden := map[string]bool{}
		if database.Linked && database.DataSourceID != "" {
			allowed, err := reads(database.DataSourceID)
			if err != nil {
				return err
			}
			if !allowed {
				hidden[database.DataSourceID] = true
				database.Properties, database.Rows, database.RowOrders, database.HasMoreRows = nil, nil, nil, false
				database.Title, database.VersionTitle = "", ""
			}
		}
		kept := make([]pageHistoryDatabaseWire, 0, len(database.Sources))
		for _, source := range database.Sources {
			if source.Linked {
				allowed, err := reads(source.DataSourceID)
				if err != nil {
					return err
				}
				if !allowed {
					hidden[source.DataSourceID] = true
					continue
				}
			}
			kept = append(kept, source)
		}
		database.Sources = kept
		if len(kept) < 2 {
			database.Sources = nil
		}
		if len(hidden) > 0 {
			views := make([]pageHistoryDatabaseViewWire, 0, len(database.Views))
			for _, view := range database.Views {
				if !hidden[view.DataSourceID] {
					views = append(views, view)
				}
			}
			database.Views = views
		}
	}
	return nil
}
