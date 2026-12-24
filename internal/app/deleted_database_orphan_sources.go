package app

import (
	"encoding/json"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A data source no database owned and no trash held was out of reach with
// its rows: a deleted database another database took one of its sources
// from left the trash whole, its other sources with it
// (deleted_database_sources_taken.go), and a restored version once gave a
// source back to a database that no longer showed it. The sources already
// left so go to the trash of deleted databases as the ones found without a
// block did when that trash arrived: each a database of its own on its page,
// with its first view, waiting with no end for the person to restore or
// delete it. A source a database owns, even one in the trash where it
// stands, one a deleted database holds, and one of a Notion import still
// being staged are left as they are.

// keepOrphanDataSourcesInTrash records each source left so as a deleted
// database.
func keepOrphanDataSourcesInTrash(app core.App) error {
	return keepOrphanDataSourcesInTrashAmong(app, "", nil)
}

// keepOrphanDataSourcesOfPagesInTrash does so for those some pages hold.
func keepOrphanDataSourcesOfPagesInTrash(app core.App, pageIDs []string) error {
	if len(pageIDs) == 0 {
		return nil
	}
	return keepOrphanDataSourcesInTrashAmong(app, "", pageIDs)
}

// keepOrphanDataSourcesInTrashOf does so for one workspace's, or for every
// one's when it is "": for a workspace an archive is being put in, whose
// pages are let out in the same change. A database an old import left without
// a block is the block backfill's to show there (database_block_backfill.go).
func keepOrphanDataSourcesInTrashOf(app core.App, workspaceID string) error {
	return keepOrphanDataSourcesInTrashAmong(app, workspaceID, nil)
}

func keepOrphanDataSourcesInTrashAmong(app core.App, workspaceID string, pageIDs []string) error {
	pages, err := json.Marshal(append([]string{}, pageIDs...))
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_deleted_databases}}
			([[block_id]],[[owner]],[[workspace_id]],[[page_id]],[[data_source_ids]],[[block_content]],[[title]],
			 [[deleted_at]],[[expires_at]])
		SELECT 'restored-' || [[source]].[[id]], [[source]].[[owner]], [[source]].[[workspace_id]], [[source]].[[page_id]],
			json_array([[source]].[[id]]),
			json_object('dataSourceId', [[source]].[[id]], 'viewId', (
				SELECT [[view]].[[id]] FROM {{leafen_database_views}} [[view]]
				WHERE [[view]].[[data_source_id]] = [[source]].[[id]] AND [[view]].[[page_id]] = [[source]].[[page_id]]
					AND [[view]].[[container_id]] = ''
				ORDER BY [[view]].[[position]], [[view]].[[id]] LIMIT 1)),
			[[source]].[[title]], {:now}, 0
		FROM {{leafen_data_sources}} [[source]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[source]].[[page_id]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[source]].[[workspace_id]]
		WHERE ({:workspace} = '' AND [[page]].[[notion_import_staging]] = 0 OR [[source]].[[workspace_id]] = {:workspace})
			AND ({:pages} = '[]' OR [[source]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pages})))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} [[member]]
				WHERE [[member]].[[data_source_id]] = [[source]].[[id]] AND [[member]].[[source_container_id]] = '')
			AND NOT EXISTS (SELECT 1 FROM {{leafen_deleted_databases}} [[deleted]], json_each([[deleted]].[[data_source_ids]]) [[listed]]
				WHERE [[listed]].[[value]] = [[source]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_deleted_databases}} [[taken]] WHERE [[taken]].[[block_id]] = 'restored-' || [[source]].[[id]])
			AND EXISTS (SELECT 1 FROM {{leafen_database_views}} [[view]]
				WHERE [[view]].[[data_source_id]] = [[source]].[[id]] AND [[view]].[[page_id]] = [[source]].[[page_id]]
					AND [[view]].[[container_id]] = '')
			AND ({:workspace} = '' OR NOT EXISTS (SELECT 1 FROM {{leafen_database_views}} [[marked]]
				WHERE [[marked]].[[data_source_id]] = [[source]].[[id]] AND [[marked]].[[page_id]] = [[source]].[[page_id]]
					AND [[marked]].[[position]] = {:mark}))
	`).Bind(dbx.Params{"now": time.Now().UTC().UnixMilli(), "workspace": workspaceID, "pages": string(pages),
		"mark": databaseBlockBackfillViewMark}).Execute()
	return err
}

// validateOrphanDataSourcesInTrash is its check: the tables it reads and
// writes are there.
func validateOrphanDataSourcesInTrash(app core.App) error {
	for _, table := range []string{
		"leafen_deleted_databases", "leafen_data_sources", "leafen_database_container_sources", "leafen_database_views",
	} {
		if !app.HasTable(table) {
			return fmt.Errorf("orphan data sources in the trash: the table %s is missing", table)
		}
	}
	return nil
}
