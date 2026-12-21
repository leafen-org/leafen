package app

import (
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// requeueSearchLinkedDatabaseNames is migration 1005's content: a linked
// database's own page goes by its source's name, and one kept for search
// while that name's mentions still gave their words there — its own entry,
// and the page holding it, whose line it is (searchPageChildLines) — was
// found by the title of a page closed to whoever searched. Those whose
// source's name mentions a page or a database, and no others, are made again
// whole, the indexer taking them a window at a time as any change
// (workspace_search_indexer.go), so nothing waits on it and one stopped
// midway goes on from where it was.
func requeueSearchLinkedDatabaseNames(app core.App) error {
	_, err := app.DB().NewQuery(`
		WITH [[named]] AS MATERIALIZED (
			SELECT DISTINCT [[container]].[[page_id]] AS [[id]], [[container]].[[workspace_id]]
			FROM {{leafen_database_containers}} [[container]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[container]].[[page_id]] AND [[page]].[[kind]] = {:database}
			JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[container]].[[block_id]] AND [[block]].[[page_id]] = [[container]].[[page_id]]
			JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = json_extract([[block]].[[content]], '$.dataSourceId')
			WHERE [[container]].[[kind]] = {:linked} AND ` + mentionSpansSQL("[[source]].[[title_spans]]") + `
		)
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
		WHERE [[entry]].[[page_id]] IN (
			SELECT [[id]] FROM [[named]]
			UNION
			SELECT [[block]].[[page_id]] FROM [[named]]
			JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[named]].[[id]] AND [[block]].[[type]] = {:child}
			UNION
			SELECT [[block]].[[page_id]] FROM [[named]]
			JOIN {{leafen_block_page_references}} [[reference]] INDEXED BY [[idx_leafen_block_page_references_target]]
				ON [[reference]].[[workspace_id]] = [[named]].[[workspace_id]] AND [[reference]].[[target_page_id]] = [[named]].[[id]]
			JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[reference]].[[block_id]]
			WHERE ` + wikiPageLinkSQL("[[block]]") + `)
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{
		"now": time.Now().UnixMilli(), "database": pageKindDatabase, "linked": databaseContainerKindLinked, "child": graphBlockTypeChildPage,
	}).Execute()
	return err
}

func validateSearchLinkedDatabaseNamesRequeued(app core.App) error {
	for _, table := range []string{"leafen_search_pages", "leafen_search_dirty", "leafen_database_containers", "leafen_block_page_references"} {
		if !app.HasTable(table) {
			return fmt.Errorf("search linked database names: the table %s is missing", table)
		}
	}
	return nil
}
