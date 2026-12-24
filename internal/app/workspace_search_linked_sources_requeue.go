package app

import (
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// requeueSearchLinkedSourceNames is migration 1031's content: a database
// showing a source from another database was kept for search with that
// source's name too, and so was the page holding it where it showed no other;
// whoever could read the one was shown it by a word of the other's name.
// Those, and no others, are made again whole, the indexer taking them a window
// at a time as any change (workspace_search_indexer.go).
func requeueSearchLinkedSourceNames(app core.App) error {
	_, err := app.DB().NewQuery(`
		WITH [[mixed]] AS MATERIALIZED (
			SELECT DISTINCT [[container]].[[id]], [[container]].[[page_id]]
			FROM {{leafen_database_container_sources}} [[place]]
			JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[place]].[[container_id]]
			WHERE [[place]].[[source_container_id]] != '' AND [[container]].[[kind]] = {:source}
		)
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
		WHERE [[entry]].[[page_id]] IN (SELECT [[id]] FROM [[mixed]] UNION SELECT [[page_id]] FROM [[mixed]])
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{"now": time.Now().UnixMilli(), "source": databaseContainerKindSource}).Execute()
	return err
}

func validateSearchLinkedSourceNamesRequeued(app core.App) error {
	for _, table := range []string{"leafen_search_pages", "leafen_search_dirty", "leafen_database_containers", "leafen_database_container_sources"} {
		if !app.HasTable(table) {
			return fmt.Errorf("search linked source names: the table %s is missing", table)
		}
	}
	return nil
}
