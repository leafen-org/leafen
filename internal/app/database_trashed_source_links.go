package app

import (
	"database/sql"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A source database in the trash — its block in the trash of blocks, or
// deleted from its page — leaves the databases that link it showing it to
// read only: their page's read carries it
// marked in the trash (authorizeLinkedDatabaseReadScope, graphTrashed); a
// linked database keeps its link through its own writes — moved, its views
// changed — and goes to the trash as any block; and once the source's 30
// days end, or it is deleted for good (database_deletion_hold.go), it is an
// empty link (database_gone_links_live.go). A new link to it waits for it to
// come back.

// loadKeptTrashedSourceLink is the reference of a source in the trash that a
// linked database already links through that source database.
func loadKeptTrashedSourceLink(
	app core.App, owner, workspaceID, linkedContainerID, sourceContainerID, dataSourceID string,
) (linkedDatabaseReferenceRow, error) {
	row := linkedDatabaseReferenceRow{}
	if linkedContainerID == "" || sourceContainerID == "" {
		return row, sql.ErrNoRows
	}
	err := app.DB().NewQuery(`
		SELECT [[link]].[[source_container_id]], [[data_source]].[[owner]], [[data_source]].[[workspace_id]],
			[[data_source]].[[page_id]] AS [[source_page_id]], [[data_source]].[[id]] AS [[data_source_id]]
		FROM {{leafen_database_container_sources}} AS [[link]]
		JOIN {{leafen_data_sources}} AS [[data_source]] ON [[data_source]].[[id]] = [[link]].[[data_source_id]]
		WHERE [[link]].[[container_id]] = {:linkedContainerId} AND [[link]].[[source_container_id]] = {:sourceContainerId}
			AND [[link]].[[data_source_id]] = {:dataSourceId}
			AND [[data_source]].[[owner]] = {:owner} AND [[data_source]].[[workspace_id]] = {:workspaceId}
			AND NOT ` + dataSourceHeldSQL("[[data_source]].[[id]]") + `
			AND (EXISTS (
				SELECT 1 FROM {{leafen_database_containers}} AS [[source]]
				JOIN {{leafen_database_container_sources}} AS [[own]] ON [[own]].[[container_id]] = [[source]].[[id]]
				JOIN {{leafen_database_container_trash}} AS [[trash]] ON [[trash]].[[container_id]] = [[source]].[[id]]
				WHERE [[source]].[[id]] = {:sourceContainerId} AND [[source]].[[kind]] = 'source'
					AND [[own]].[[source_container_id]] = '' AND [[own]].[[data_source_id]] = {:dataSourceId}
			) OR EXISTS (
				SELECT 1 FROM {{leafen_deleted_databases}} AS [[deleted]]
				WHERE [[deleted]].[[block_id]] = {:sourceContainerId} AND [[deleted]].[[owner]] = {:owner}
					AND [[deleted]].[[workspace_id]] = {:workspaceId}
					AND EXISTS (
						SELECT 1 FROM json_each([[deleted]].[[data_source_ids]]) AS [[member]]
						WHERE [[member]].[[value]] = {:dataSourceId}
					)
			))
		LIMIT 1
	`).Bind(dbx.Params{
		"linkedContainerId": linkedContainerID, "sourceContainerId": sourceContainerID,
		"dataSourceId": dataSourceID, "owner": owner, "workspaceId": workspaceID,
	}).One(&row)
	return row, err
}
