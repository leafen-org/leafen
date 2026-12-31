package app

// Who holds a file is asked in one place, the same for every rule: a file
// in use can't be deleted (findProductFileReference), a file released waits
// and goes only if nothing holds it as its cleanup comes due, and the pass
// over uploads never attached anywhere takes as candidates only those nothing
// holds (backfillProductFileNeverAttachedCleanups). Before, that pass asked
// fewer holders than the others: an upload only a Notion API call's
// attachment held stayed among its candidates and was never scheduled, and
// with more than a turn's window of them the file maintenance ran turn after
// turn without rest, a core's worth of work for nothing.

// productFileHeldSQL is SQL saying something holds the file: a reference (a
// page's version history too, with history), a custom emoji, a page's icon
// or cover, a duplicate or block copy under way, the workspace's own places
// (fileHeldWithoutReferenceSQL), a value a database page kept while it is a
// page (database_row_kept_files.go), an upload a Notion API call attached, or
// what is kept of a comment for a legal hold (held_comments.go), which holds
// it from every clean-up but is no use of it anyone is told of
// (productFileUsedSQL).
// Each is found by the file's own ID; a record naming the file in its own text
// (product_files_named_in_records.go) is no part of it, and is looked for
// before a file goes.
// fileID, address and workspaceID are SQL naming the file's ID, its address
// (productFilePresentationPrefix and its ID) and its workspace; the aliases
// inside are its own, so the names given may be an outer query's.
func productFileHeldSQL(fileID, address, workspaceID string, history bool) string {
	return `(` + productFileUsedSQL(fileID, address, workspaceID, history) + ` OR ` + heldCommentNamesFileSQL(fileID) + `)`
}

// productFileUsedSQL is productFileHeldSQL but for what is kept of a comment
// that is gone: to whoever deletes, attaches or reads the file it is as any
// other nothing uses, or its answer would tell that something was kept.
func productFileUsedSQL(fileID, address, workspaceID string, history bool) string {
	historyReferences := ""
	if !history {
		historyReferences = ` AND [[held_reference]].[[owner_kind]] NOT IN ('` + productFileReferenceOwnerPageHistory + `', '` +
			productFileReferenceOwnerPageHistoryNamed + `')`
	}
	file := `JOIN {{leafen_files}} AS [[held_page_file]] ON [[held_page_file]].[[id]] = ` + fileID + `
				AND [[held_page_file]].[[workspace]] = [[held_page]].[[workspace]]
				AND [[held_page_file]].[[authority_state]] = '` + fileAuthorityWorkspace + `' AND [[held_page_file]].[[created_by]] != ''`
	return `(EXISTS (SELECT 1 FROM {{leafen_file_references}} AS [[held_reference]]
			WHERE [[held_reference]].[[file_id]] = ` + fileID + historyReferences + `
				AND ([[held_reference]].[[owner_kind]] != '` + productFileReferenceOwnerPageHistoryNamed + `'
					OR +[[held_reference]].[[workspace_id]] = ` + workspaceID + `))
		OR EXISTS (SELECT 1 FROM {{leafen_custom_emojis}} AS [[held_emoji]] INDEXED BY [[idx_leafen_custom_emojis_file]]
			WHERE [[held_emoji]].[[file_id]] = ` + fileID + `)
		OR EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[held_page]] INDEXED BY [[idx_leafen_pages_image_icon]] ` + file + `
			WHERE [[held_page]].[[icon_type]] = 'image' AND [[held_page]].[[icon]] != ''
				AND [[held_page]].[[icon]] IN (` + fileID + `, ` + address + `))
		OR EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[held_page]] INDEXED BY [[idx_leafen_pages_cover]] ` + file + `
			WHERE [[held_page]].[[cover]] != '' AND [[held_page]].[[cover]] IN (` + fileID + `, ` + address + `))
		OR EXISTS (SELECT 1 FROM {{leafen_page_duplication_files}} AS [[held_duplicate]]
			JOIN {{leafen_page_duplication_jobs}} AS [[held_detail]] ON [[held_detail]].[[job_id]] = [[held_duplicate]].[[job_id]]
			JOIN {{leafen_jobs}} AS [[held_job]] ON [[held_job]].[[id]] = [[held_detail]].[[job_id]]
			WHERE [[held_duplicate]].[[target_file_id]] = ` + fileID + ` AND [[held_duplicate]].[[status]] = 'copied'
				AND [[held_detail]].[[phase]] IN ('copying', 'publishing') AND [[held_job]].[[status]] = 'queued')
		OR EXISTS (SELECT 1 FROM {{leafen_block_copy_files}} AS [[held_copy]]
			JOIN {{leafen_jobs}} AS [[held_copy_job]] ON [[held_copy_job]].[[id]] = [[held_copy]].[[job_id]]
			WHERE [[held_copy]].[[target_file_id]] = ` + fileID + ` AND [[held_copy]].[[status]] = 'copied'
				AND [[held_copy_job]].[[status]] = 'queued')
		OR ` + fileHeldWithoutReferenceSQL(workspaceID, fileID) + `
		OR ` + databaseRowKeptFileSQL(fileID, workspaceID, "") + `
		OR EXISTS (SELECT 1 FROM {{leafen_file_uploads}} AS [[held_upload]]
			WHERE [[held_upload]].[[file_id]] = ` + fileID + ` AND [[held_upload]].[[notion_mode]] != ''
				AND [[held_upload]].[[notion_attached_at]] > 0 AND [[held_upload]].[[status]] = '` + fileUploadStatusCompleted + `'))`
}
