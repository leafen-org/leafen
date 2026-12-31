package app

import (
	"cmp"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database inside a page shared on its own is found by those it is shared
// with as they open it (database_share_access.go): the database itself and
// its items, by the database's own decision where its page is closed to
// them; nothing else of its page is.

// readDatabasesSharedAlone marks readable, of the IDs not readable yet, a
// database held in a page's body and an item of one, where the person reads
// that database by its own shares and the item takes what they give
// (rowSharedDatabase). One in the trash is left out of search as its page's
// is.
func readDatabasesSharedAlone(
	app core.App, principalID string, pageIDs []string, rows map[string]databaseRowSearchSource,
	wikiParents map[string]string, entries map[string]searchDatabaseEntry, outOfSearch func(index int) bool, readable map[string]bool,
) error {
	judged := map[[2]string]bool{}
	reads := func(pageID, containerID string) (bool, error) {
		key := [2]string{pageID, containerID}
		if allowed, known := judged[key]; known {
			return allowed, nil
		}
		_, err := pageAccessDespiteHold(authorizeInlineDatabase(app, principalID, pageID, containerID, pageAccessRoleView))
		if err != nil && !isPermissionDenied(err) {
			return false, err
		}
		judged[key] = err == nil
		return err == nil, nil
	}
	for index, id := range pageIDs {
		if readable[id] || outOfSearch(index) {
			continue
		}
		pageID, containerID := "", ""
		if entry, isEntry := entries[id]; isEntry && !entry.Template {
			pageID, containerID = entry.PageID, id
		} else if row, isRow := rows[id]; isRow {
			// As its page reads it: an item unlinked from its database's
			// sharing takes nothing from the database's shares, nor does a
			// wiki's page under another, which opens by that one alone.
			database, err := rowSharedDatabase(app, id, row.DataSourceID, cmp.Or(wikiParents[id], row.ContainerPageID))
			if err != nil {
				return err
			}
			pageID, containerID = database.PageID, database.ContainerID
		}
		if containerID == "" {
			continue
		}
		allowed, err := reads(pageID, containerID)
		if err != nil {
			return err
		}
		readable[id] = allowed
	}
	return nil
}
