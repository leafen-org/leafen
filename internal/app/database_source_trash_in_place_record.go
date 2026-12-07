package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The trash's record of the sources a database keeps in the trash where they
// stand (schema_baseline.json). Its block decides: each
// projection of a database's block records a source it newly lists with the
// time it went, and lets one it no longer lists go, so every way a block
// changes — the API, the editor, undo, a copy, an import — keeps the record.
// A block that leaves its page keeps its sources' records, which come back
// with it as they were. The trash lists them with the other databases in it
// (deleted_database_containers.go), and their 30 days end as a source's that
// left its database (database_source_trash_in_place_retention.go). Each
// record keeps who sent the source there, the write's own person, which the
// banner of a page in the trash with it names, as Notion's names whoever
// sent its source there, not the page's last editor (page_ancestry.go); one
// recorded before it kept that, or by a write that names no one, keeps none.

// databaseSourcesTrashedInPlace reads the sources a database's record keeps in
// the trash where they stand, in the order they went.
func databaseSourcesTrashedInPlace(app core.App, containerID string) ([]string, error) {
	sources := []string{}
	err := app.DB().NewQuery(`
		SELECT [[data_source_id]] FROM {{leafen_data_source_trash_in_place}}
		WHERE [[container_id]] = {:containerId}
		ORDER BY [[deleted_at]], [[data_source_id]]
	`).Bind(dbx.Params{"containerId": containerID}).Column(&sources)
	return sources, err
}

// reconcileDatabaseSourceTrashInPlace keeps the record of the database's own
// sources its block keeps in the trash where they stand, a new one sent
// there by actorID, and returns them as the record had them before and as
// the block has them now.
func reconcileDatabaseSourceTrashInPlace(
	app core.App, owner, workspaceID, pageID, containerID, actorID string, content databaseContainerBlockContent,
) ([]string, []string, error) {
	before, err := databaseSourcesTrashedInPlace(app, containerID)
	if err != nil {
		return nil, nil, err
	}
	after := []string{}
	if !content.LinkedDatabaseSource {
		for _, id := range content.ownDataSourceIDs() {
			if content.trashedInPlace(id) {
				after = append(after, id)
			}
		}
	}
	if slices.Equal(before, after) && len(after) == 0 {
		return before, after, nil
	}
	listed, err := json.Marshal(after)
	if err != nil {
		return nil, nil, err
	}
	if _, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_data_source_trash_in_place}}
		WHERE [[container_id]] = {:containerId}
			AND [[data_source_id]] NOT IN (SELECT [[value]] FROM json_each({:listed}))
	`).Bind(dbx.Params{"containerId": containerID, "listed": string(listed)}).Execute(); err != nil {
		return nil, nil, err
	}
	now := time.Now().UTC()
	for _, id := range after {
		// One the record has keeps the time it went and who sent it; its
		// database's place is the block's now.
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_data_source_trash_in_place}}
				([[data_source_id]],[[container_id]],[[owner]],[[workspace_id]],[[page_id]],[[deleted_at]],[[expires_at]],
				 [[deleted_by]])
			VALUES ({:id},{:containerId},{:owner},{:workspaceId},{:pageId},{:deletedAt},{:expiresAt},{:deletedBy})
			ON CONFLICT ([[data_source_id]]) DO UPDATE SET [[container_id]] = excluded.[[container_id]],
				[[owner]] = excluded.[[owner]], [[workspace_id]] = excluded.[[workspace_id]],
				[[page_id]] = excluded.[[page_id]]
		`).Bind(dbx.Params{
			"id": id, "containerId": containerID, "owner": owner, "workspaceId": workspaceID, "pageId": pageID,
			"deletedAt": now.UnixMilli(), "expiresAt": now.Add(recoverableBlockTrashRetention).UnixMilli(),
			"deletedBy": actorID,
		}).Execute(); err != nil {
			return nil, nil, err
		}
	}
	// Its items, and the pages under them, go to the trash with it or come
	// back: the page holding the database is a change of the page list, as
	// for a database's block sent to the trash, and screens read again the
	// paths through it (database_row_trash_page_list.go).
	if !slices.Equal(before, after) {
		if err := notePageListChange(app, pageID); err != nil {
			return nil, nil, err
		}
	}
	// A block back on its page brings its records back as they were: one
	// whose time ended meanwhile goes now.
	if len(after) > 0 {
		if err := wakeTrashRetentionForReturnedSources(app, containerID); err != nil {
			return nil, nil, err
		}
	}
	return before, after, nil
}

// databaseSourcesTrashedInPlaceListSQL selects, as the trash lists its
// databases, the sources a workspace's databases keep in the trash where
// they stand, each named by its own ID; with a root block, only the source of
// that ID. One whose database's block left its page comes back with it, so it
// isn't listed on its own meanwhile. The kept sources are read first and
// their containers by id, the workspace after (+), or SQLite, which keeps no
// statistics, reads the workspace's every container.
func databaseSourcesTrashedInPlaceListSQL() string {
	return `
	SELECT [[kept]].[[data_source_id]] AS [[root_block_id]], [[kept_container]].[[page_id]],
		[[kept]].[[deleted_at]], [[kept]].[[expires_at]], [[kept]].[[data_source_id]], 1 AS [[in_place]],
		[[kept]].[[container_id]], 0 AS [[in_trashed_page]]
	FROM {{leafen_data_source_trash_in_place}} AS [[kept]]
	JOIN {{leafen_database_containers}} AS [[kept_container]]
		ON [[kept_container]].[[id]] = [[kept]].[[container_id]] AND [[kept_container]].[[kind]] = 'source'
	WHERE +[[kept_container]].[[workspace_id]] = {:workspaceId} AND [[kept]].[[expires_at]] > {:now}
		AND ({:rootBlockId} = '' OR [[kept]].[[data_source_id]] = {:rootBlockId})
		AND NOT ` + deletionHeldSQL("[[kept]].[[data_source_id]]") + `
		AND ` + databaseSourceTrashedInPlaceSQL("[[kept]].[[data_source_id]]")
}

// deleteDatabaseSourceTrashedInPlaceForever ends the source's time in the
// trash now: the trash's retention takes it, and its database's block with it
// when it was all the database had.
func deleteDatabaseSourceTrashedInPlaceForever(app core.App, dataSourceID string) error {
	now := time.Now().UTC().UnixMilli()
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_data_source_trash_in_place}} SET [[expires_at]] = MAX({:now}, [[deleted_at]] + 1)
		WHERE [[data_source_id]] = {:id} AND [[expires_at]] > {:now}
	`).Bind(dbx.Params{"now": now, "id": dataSourceID}).Execute(); err != nil {
		return err
	}
	notifyRecoverableBlockTrashRetentionAfterCommit(app)
	return nil
}

// wakeTrashRetentionForReturnedSources wakes the trash's runner once the
// write commits while a source kept in the trash where it stands is past its
// time — of the database containerID names, or, with none, of any whose block
// is on its page (one whose block is in the trash keeps its record till the
// block comes back, which calls this then). One whose page or whose
// database's block was in the trash when its 30 days ended, or when a person
// deleted it for good, waits for it to come back
// (retireDatabaseSourceTrashedInPlace), and what brings it back calls this: a
// page out of the trash or moved out from under one in it
// (commitPageMetadata), a database's block back on its page
// (reconcileDatabaseSourceTrashInPlace). Unwoken, the runner came only at its
// next due time or after its longest wait, up to 15 minutes, the database
// back meanwhile as if kept. Its reckoning of the next time leaves such a
// past time out: counted as now, it would wake the runner again and again
// for as long as the page stays in the trash.
func wakeTrashRetentionForReturnedSources(app core.App, containerID string) error {
	var waiting int
	if err := app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_data_source_trash_in_place}} AS [[kept]]
			WHERE [[kept]].[[expires_at]] <= {:now} AND ([[kept]].[[container_id]] = {:containerId}
				OR {:containerId} = '' AND EXISTS (
					SELECT 1 FROM {{leafen_blocks}} AS [[block]]
					WHERE [[block]].[[id]] = [[kept]].[[container_id]] AND [[block]].[[page_id]] = [[kept]].[[page_id]]))
		)
	`).Bind(dbx.Params{"now": time.Now().UTC().UnixMilli(), "containerId": containerID}).Row(&waiting); err != nil {
		return err
	}
	if waiting == 1 {
		notifyRecoverableBlockTrashRetentionAfterCommit(app)
	}
	return nil
}

// restartDatabaseSourcesTrashedInPlace gives every source kept in the trash
// where it stands inside what the hold heldID brings back 30 days there from
// now, as the page, database, item or template itself takes them: an inline
// database's block's own sources, and those of each database on a page under
// it — the page itself, its sub-pages, a full-page database's page among
// them, and the pages of a held database's or row's items and their pages
// below. They are sources a person sent there before what holds them went to
// the trash, which its restore leaves there, as Notion's restore of a
// database leaves its data source a person trashed (seen 2026-12-06, through
// its API and its page's banner): their time in the trash ran out meanwhile,
// and kept, the trash's next cleanup took them, restored, back to the trash
// and a hold — an inline database's block gone from its page again, a
// full-page database's page held again. One a person deleted for good
// keeps its own hold, which its database takes once it lets it go; one
// whose own 30 days ended held its database comes back with it out of the
// trash (retireDatabaseSourceTrashedInPlace). Each kept source's page walks
// up its pages (pageAncestryParentSQL), few as they are, rather than every
// page below what comes back.
func restartDatabaseSourcesTrashedInPlace(app core.App, workspaceID, heldID string, now time.Time) error {
	sources := "[]"
	if database, err := loadHeldDatabase(app, heldID); err == nil {
		sources = database.Sources
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err := app.DB().NewQuery(`
		WITH RECURSIVE [[above]] ([[data_source_id]], [[page_id]]) AS (
			SELECT [[kept]].[[data_source_id]], [[kept]].[[page_id]] FROM {{leafen_data_source_trash_in_place}} AS [[kept]]
			WHERE [[kept]].[[workspace_id]] = {:workspaceId}
			UNION
			SELECT [[above]].[[data_source_id]], ` + pageAncestryParentSQL("[[step]]") + `
			FROM [[above]] JOIN {{leafen_pages}} AS [[step]] ON [[step]].[[id]] = [[above]].[[page_id]]
		), [[back]] ([[id]]) AS (
			SELECT {:heldId}
			UNION ALL SELECT [[row_id]] FROM {{leafen_database_row_trash}} WHERE [[root_row_id]] = {:heldId}
			UNION ALL ` + heldDatabasePagesSQL + `
		)
		UPDATE {{leafen_data_source_trash_in_place}} SET [[expires_at]] = MAX({:expires}, [[deleted_at]] + 1)
		WHERE [[workspace_id]] = {:workspaceId}
			AND ([[container_id]] = {:heldId} OR [[data_source_id]] IN (
				SELECT [[above]].[[data_source_id]] FROM [[above]] WHERE [[above]].[[page_id]] IN (SELECT [[id]] FROM [[back]])))
			AND NOT ` + deletionHeldSQL("{{leafen_data_source_trash_in_place}}.[[data_source_id]]") + `
	`).Bind(dbx.Params{
		"expires": now.Add(recoverableBlockTrashRetention).UnixMilli(), "workspaceId": workspaceID,
		"heldId": heldID, "sources": sources,
	}).Execute()
	return err
}

// databaseKeepsOnlySourcesTrashedInPlace reports whether a database's own
// sources are all kept in the trash where they stand, which Notion marks the
// database deleted for (seen 2026-11-11: its page's Markdown tags it
// `deleted`, its MCP fetch too, and the MCP's fetch of its page leaves it
// out).
func databaseKeepsOnlySourcesTrashedInPlace(app core.App, containerID string) (bool, error) {
	var kept int
	err := app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_database_container_sources}} AS [[own]]
			WHERE [[own]].[[container_id]] = {:id} AND [[own]].[[source_container_id]] = ''
		) AND NOT EXISTS (
			SELECT 1 FROM {{leafen_database_container_sources}} AS [[own]]
			WHERE [[own]].[[container_id]] = {:id} AND [[own]].[[source_container_id]] = ''
				AND NOT ` + databaseSourceTrashedInPlaceSQL("[[own]].[[data_source_id]]") + `
		)
	`).Bind(dbx.Params{"id": containerID}).Row(&kept)
	return kept == 1, err
}

// ensureDataSourceTrashInPlaceBy adds who sent each source there; a record
// already kept names no one.
func ensureDataSourceTrashInPlaceBy(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_data_source_trash_in_place}}
		ADD COLUMN [[deleted_by]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateDataSourceTrashInPlaceBy(app)
}

// validateDataSourceTrashInPlaceBy is its check: the column is there.
func validateDataSourceTrashInPlaceBy(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_data_source_trash_in_place')
		WHERE [[name]] = 'deleted_by' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return fmt.Errorf("data sources in the trash where they stand: no deleted_by")
	}
	return nil
}
