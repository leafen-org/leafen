package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// The export inventory's windows of the trash and of database pages' bodies:
// a page's block trash, a database page's blocks and a database page's block
// trash, in the stage scheme of workspace_export_inventory_window.go.

func loadWorkspaceExportBlockTrashWindow(
	app core.App, authorization workspaceAuthorization, filter workspaceExportPageFilter, cursor string, limit int,
) ([]storedWorkspaceExportInventoryItem, error) {
	after, err := workspaceExportStageCursor(cursor, "10", 2)
	if err != nil {
		return nil, err
	}
	params := exportStageParams(authorization, filter)
	params["afterPage"], params["afterId"] = after[0], after[1]
	return queryWorkspaceExportStage(app, `
		SELECT 'blockTrash' AS [[kind]],
			'10:' || json_array([[items]].[[page_id]], [[items]].[[root_block_id]]) AS [[sort_key]],
			[[items]].[[page_id]], json_object(
				'rootBlockId', [[items]].[[root_block_id]], 'pageId', [[items]].[[page_id]],
				'parentId', [[items]].[[parent_id]], 'predecessorId', [[items]].[[predecessor_id]],
				'successorId', [[items]].[[successor_id]], 'snapshot', json([[items]].[[snapshot_json]]),
				'blockCount', [[items]].[[block_count]], 'deletedAt', [[items]].[[deleted_at]],
				'expiresAt', [[items]].[[expires_at]]) AS [[payload]]
		FROM {{leafen_block_trash_tombstones}} AS [[items]]
		JOIN {{leafen_pages}} AS [[pages]] ON [[pages]].[[id]] = [[items]].[[page_id]]
		WHERE [[items]].[[workspace_id]] = {:workspaceId} AND [[items]].[[owner_id]] = {:ownerId}
			AND [[pages]].[[notion_import_staging]] = FALSE AND [[pages]].[[data_source_id]] = '' AND `+filter.sql("[[pages]]")+`
			AND ([[items]].[[page_id]], [[items]].[[root_block_id]]) > ({:afterPage}, {:afterId})
		ORDER BY [[items]].[[page_id]], [[items]].[[root_block_id]] LIMIT {:limit}
	`, params, limit)
}

func loadWorkspaceExportRowPageBlockWindow(
	app core.App, authorization workspaceAuthorization, filter workspaceExportPageFilter, cursor string, limit int,
) ([]storedWorkspaceExportInventoryItem, error) {
	after, err := workspaceExportStageCursor(cursor, "12", 2)
	if err != nil {
		return nil, err
	}
	params := exportStageParams(authorization, filter)
	params["afterRow"], params["afterId"] = after[0], after[1]
	return queryWorkspaceExportStage(app, `
		SELECT 'rowPageBlock' AS [[kind]],
			'12:' || json_array([[items]].[[page_id]], [[items]].[[id]]) AS [[sort_key]],
			[[rows]].[[page_id]], json_patch(json_object(
				'id', [[items]].[[id]], 'pageId', [[rows]].[[page_id]], 'rowId', [[items]].[[page_id]],
				'parentId', [[items]].[[parent_id]], 'position', [[items]].[[position]],
				'type', [[items]].[[type]], 'content', json([[items]].[[content]]),
				'createdAt', [[items]].[[created]], 'updatedAt', [[items]].[[updated]]), `+workspaceExportBlockPeoplePatch("[[items]]")+`) AS [[payload]]
		FROM {{leafen_blocks}} AS [[items]]
		JOIN {{leafen_database_rows}} AS [[rows]] ON [[rows]].[[id]]=[[items]].[[page_id]]
			AND [[rows]].[[workspace_id]]=[[items]].[[workspace_id]]
		JOIN {{leafen_pages}} AS [[pages]] ON [[pages]].[[id]]=[[rows]].[[page_id]]
		WHERE [[rows]].[[workspace_id]]={:workspaceId} AND [[rows]].[[owner]]={:ownerId}
			AND [[pages]].[[notion_import_staging]]=FALSE
			AND (`+filter.sql("[[pages]]")+` OR `+filter.sharedRowSQL("[[rows]].[[id]]")+`)
			AND `+pageWithoutOwnDeletionFenceSQL("[[rows]].[[id]]")+`
			AND ([[items]].[[page_id]]>{:afterRow}
				OR ([[items]].[[page_id]]={:afterRow} AND [[items]].[[id]]>{:afterId}))
		ORDER BY [[items]].[[page_id]],[[items]].[[id]] LIMIT {:limit}
	`, params, limit)
}

func loadWorkspaceExportRowBlockTrashWindow(
	app core.App, authorization workspaceAuthorization, filter workspaceExportPageFilter, cursor string, limit int,
) ([]storedWorkspaceExportInventoryItem, error) {
	after, err := workspaceExportStageCursor(cursor, "13", 2)
	if err != nil {
		return nil, err
	}
	params := exportStageParams(authorization, filter)
	params["afterRow"], params["afterId"] = after[0], after[1]
	return queryWorkspaceExportStage(app, `
		SELECT 'rowBlockTrash' AS [[kind]],
			'13:' || json_array([[items]].[[page_id]], [[items]].[[root_block_id]]) AS [[sort_key]],
			[[rows]].[[page_id]] AS [[page_id]], json_object(
				'rootBlockId', [[items]].[[root_block_id]], 'pageId', [[rows]].[[page_id]],
				'rowId', [[items]].[[page_id]], 'parentId', [[items]].[[parent_id]],
				'predecessorId', [[items]].[[predecessor_id]], 'successorId', [[items]].[[successor_id]],
				'snapshot', json([[items]].[[snapshot_json]]), 'blockCount', [[items]].[[block_count]],
				'deletedAt', [[items]].[[deleted_at]], 'expiresAt', [[items]].[[expires_at]]) AS [[payload]]
		FROM {{leafen_block_trash_tombstones}} AS [[items]]
		JOIN {{leafen_database_rows}} AS [[rows]] ON [[rows]].[[id]]=[[items]].[[page_id]]
			AND [[rows]].[[workspace_id]]=[[items]].[[workspace_id]]
		JOIN {{leafen_pages}} AS [[pages]] ON [[pages]].[[id]]=[[rows]].[[page_id]]
		WHERE [[items]].[[workspace_id]]={:workspaceId} AND [[items]].[[owner_id]]={:ownerId}
			AND [[pages]].[[notion_import_staging]]=FALSE AND `+filter.sql("[[pages]]")+`
			AND `+pageWithoutOwnDeletionFenceSQL("[[rows]].[[id]]")+`
			AND ([[items]].[[page_id]]>{:afterRow}
				OR ([[items]].[[page_id]]={:afterRow} AND [[items]].[[root_block_id]]>{:afterId}))
		ORDER BY [[items]].[[page_id]],[[items]].[[root_block_id]] LIMIT {:limit}
	`, params, limit)
}
