package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// loadLinkedDatabaseReadCandidates reads the other-page sources the page's
// linked databases show, each with its source database's page and whether
// that database is in the trash; who may read which is the reader's
// (authorizeLinkedDatabaseReadScope, publicLinkedDatabaseReadScope).
func loadLinkedDatabaseReadCandidates(app core.App, owner, workspaceID, pageID string) ([]linkedDatabaseReadCandidate, error) {
	// A source database in the trash — its block in the trash of blocks, or
	// deleted from its page — still shows through the databases linking it, to
	// read only, until its 30 days end, as Notion's does under "원본
	// 데이터베이스가 휴지통으로 이동되어 편집할 수 없습니다." (seen 2026-11-30,
	// its block sent to the trash from its block menu and through the API).
	candidates := []linkedDatabaseReadCandidate{}
	err := app.DB().NewQuery(`
		SELECT DISTINCT [[membership]].[[source_container_id]],
			COALESCE([[source]].[[page_id]], [[deleted]].[[page_id]]) AS [[source_page_id]],
			[[membership]].[[data_source_id]],
			([[source]].[[id]] IS NULL OR EXISTS (
				SELECT 1 FROM {{leafen_database_container_trash}} AS [[source_trash]]
				WHERE [[source_trash]].[[container_id]] = [[source]].[[id]]
			)) AS [[in_trash]]
		FROM {{leafen_database_container_sources}} AS [[membership]]
		JOIN {{leafen_database_containers}} AS [[linked]] ON [[linked]].[[id]] = [[membership]].[[container_id]]
		LEFT JOIN {{leafen_database_containers}} AS [[source]]
			ON [[source]].[[id]] = [[membership]].[[source_container_id]]
			AND [[source]].[[owner]] = [[linked]].[[owner]]
			AND [[source]].[[workspace_id]] = [[linked]].[[workspace_id]]
			AND [[source]].[[kind]] = 'source'
		LEFT JOIN {{leafen_deleted_databases}} AS [[deleted]]
			ON [[source]].[[id]] IS NULL AND [[deleted]].[[block_id]] = [[membership]].[[source_container_id]]
			AND [[deleted]].[[owner]] = [[linked]].[[owner]]
			AND [[deleted]].[[workspace_id]] = [[linked]].[[workspace_id]]
			AND EXISTS (
				SELECT 1 FROM json_each([[deleted]].[[data_source_ids]]) AS [[deleted_member]]
				WHERE [[deleted_member]].[[value]] = [[membership]].[[data_source_id]]
			)
		WHERE [[linked]].[[owner]] = {:owner} AND [[linked]].[[workspace_id]] = {:workspaceId}
			AND [[linked]].[[page_id]] = {:pageId} AND [[membership]].[[source_container_id]] != ''
			AND ([[source]].[[id]] IS NOT NULL OR [[deleted]].[[block_id]] IS NOT NULL)
			AND NOT EXISTS (
				SELECT 1 FROM {{leafen_database_container_trash}} AS [[linked_trash]]
				WHERE [[linked_trash]].[[container_id]] = [[linked]].[[id]]
			)
		ORDER BY [[membership]].[[source_container_id]], [[membership]].[[data_source_id]]
	`).Bind(dbx.Params{
		"owner": owner, "workspaceId": workspaceID, "pageId": pageID,
	}).All(&candidates)
	return candidates, err
}
