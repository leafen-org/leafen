package app

// A synced copy keeps showing its original when the two end up in different
// workspaces: a page's duplicate in another workspace keeps showing an
// original left behind, edits and all. A copy into another workspace and an archive
// brought into one keep them the same way (synced_block_duplication.go,
// workspace_import_archive_references.go); a move here does too, both ways:
// a copy on a moved page showing an original that stays, and a copy that
// stays showing an original that moves. Like a mention across, such a copy
// shows only to people who can open both workspaces — the others see the
// synced block they can't open (SyncedNoAccess.tsx) — so the move's plan
// counts them with what keeps pointing across (pageWorkspaceMoveGaps).

// pageWorkspaceMoveSyncedCopiesOutSQL counts the synced copies on the moved
// pages, as pages names them, that show an original staying in the old
// workspace: a synced block on a page that stays, or a page that stays whose
// body the copy shows.
func pageWorkspaceMoveSyncedCopiesOutSQL(pages string) string {
	original := `(CASE WHEN json_valid([[copy]].[[content]]) THEN json_extract([[copy]].[[content]], '$.syncedBlockId') END)`
	return `SELECT COUNT(*) FROM {{leafen_blocks}} AS [[copy]]
		WHERE [[copy]].[[page_id]] IN ` + pages + ` AND [[copy]].[[type]] = 'synced_block'
			AND (EXISTS (SELECT 1 FROM {{leafen_blocks}} AS [[original]]
					WHERE [[original]].[[id]] = ` + original + ` AND [[original]].[[workspace_id]] = {:workspaceId}
						AND [[original]].[[type]] = 'synced_block' AND [[original]].[[page_id]] NOT IN ` + pages + `)
				OR EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[shown]]
					WHERE [[shown]].[[id]] = ` + original + ` AND [[shown]].[[workspace]] = {:workspaceId}
						AND [[shown]].[[id]] NOT IN ` + pages + `))`
}

// pageWorkspaceMoveSyncedCopiesInSQL counts the synced copies staying in the
// old workspace that show an original the move takes: a synced block on a
// moved page, or a moved page whose body the copy shows. It looks each one
// up by the original it shows (idx_leafen_blocks_synced_original), the
// original's ID stripped of its column's affinity so the index's expression
// takes it.
func pageWorkspaceMoveSyncedCopiesInSQL(pages string) string {
	return `SELECT COUNT(*) FROM (
			SELECT [[moved]].[[id]] AS [[original]] FROM {{leafen_blocks}} AS [[moved]]
			WHERE [[moved]].[[page_id]] IN ` + pages + ` AND [[moved]].[[type]] = 'synced_block'
			UNION ALL
			SELECT [[item_id]] FROM {{leafen_page_workspace_move_items}}
			WHERE [[job_id]] = {:jobId} AND [[kind]] = '` + pageWorkspaceMoveItemPage + `'
		) AS [[shown]]
		CROSS JOIN {{leafen_blocks}} AS [[copy]] INDEXED BY [[idx_leafen_blocks_synced_original]]
			ON [[copy]].[[owner]] = {:ownerId} AND [[copy]].[[type]] = 'synced_block'
				AND (CASE WHEN json_valid([[copy]].[[content]]) THEN json_extract([[copy]].[[content]], '$.syncedBlockId') END) = +[[shown]].[[original]]
		WHERE [[copy]].[[workspace_id]] = {:workspaceId} AND [[copy]].[[page_id]] NOT IN ` + pages
}
