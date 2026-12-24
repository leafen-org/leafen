package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// countWorkspaceMoveContents is what a move checks it carried: the
// workspace's pages, files and comments but those of the server's own pages
// — its People database and its people's pages, which every workspace has
// from its making and no move carries, each server keeping its own
// (workspaceArchiveTargetPageSQL) — and those deleted for good, which wait
// out their 30 days in no one's sight and go into no bundle
// (pageOutsideDeletionFenceSQL). By that one rule a new workspace reads empty,
// ready to take a workspace moved here, and the two sides' counts compare only
// what went (2026-11-16: People made with every workspace read a new one as
// holding pages, and its people as pages left behind; 2026-12-22: a page
// deleted for good before the move, counted on this side alone, read as a
// private page the move had left behind). A file counts unless every page that
// holds it is one of these; a file's other references are found by the file,
// the workspace read after (+), or SQLite, which keeps no statistics, reads
// the workspace's every reference for each file.
// Counts not read are an error, never a workspace holding nothing.
func countWorkspaceMoveContents(app core.App, workspaceID string) (int, int, int, error) {
	var pages, files, comments int
	_, err := queryRow(app.DB().NewQuery(`WITH [[left]] AS (
			SELECT [[page]].[[id]] FROM {{leafen_pages}} AS [[page]]
			WHERE [[page]].[[workspace]] = {:id} AND NOT (`+workspaceArchiveTargetPageSQL("[[page]]")+`
				AND `+pageOutsideDeletionFenceSQL("[[page]].[[id]]", "{:id}")+`)
		)
		SELECT
		(SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[workspace]] = {:id} AND [[notion_import_staging]] = FALSE
			AND [[id]] NOT IN (SELECT [[id]] FROM [[left]])),
		(SELECT COUNT(*) FROM {{leafen_files}} WHERE [[workspace]] = {:id}) - (
			SELECT COUNT(DISTINCT [[held]].[[file_id]]) FROM {{leafen_file_references}} AS [[held]]
			WHERE [[held]].[[workspace_id]] = {:id} AND [[held]].[[page_id]] IN (SELECT [[id]] FROM [[left]])
				AND [[held]].[[file_id]] IN (SELECT [[id]] FROM {{leafen_files}} WHERE [[workspace]] = {:id})
				AND NOT EXISTS (SELECT 1 FROM {{leafen_file_references}} AS [[other]]
					WHERE +[[other]].[[workspace_id]] = {:id} AND [[other]].[[file_id]] = [[held]].[[file_id]]
						AND [[other]].[[page_id]] NOT IN (SELECT [[id]] FROM [[left]]))),
		(SELECT COUNT(*) FROM {{leafen_comments}} WHERE [[workspace_id]] = {:id}
			AND [[page_id]] NOT IN (SELECT [[id]] FROM [[left]])
			AND NOT ([[target_kind]] = '`+commentTargetDatabaseRow+`' AND [[target_id]] IN (SELECT [[id]] FROM [[left]])))`).
		Bind(dbx.Params{"id": workspaceID}), &pages, &files, &comments)
	return pages, files, comments, err
}

// workspaceMoveContentsShown is countWorkspaceMoveContents for a screen that
// only shows them. A workspace whose only pages are deleted for good doesn't
// show as empty: it takes no workspace until they are gone
// (workspaceImportArchiveTargetFresh).
func workspaceMoveContentsShown(app core.App, workspaceID string) (int, int, int) {
	// dropped read: shown only; unread, they show as none until read again.
	pages, files, comments, _ := countWorkspaceMoveContents(app, workspaceID)
	if pages == 0 {
		// dropped read: as above
		pages, _ = workspaceArchiveTargetPages(app, workspaceID, false)
	}
	return pages, files, comments
}

// workspaceMoveAccountsHere are the people of a receiving workspace's
// organization after a cursor, a window of them and one more.
func workspaceMoveAccountsHere(app core.App, workspaceID, after string) ([]workspaceMoveAccount, error) {
	accounts := []workspaceMoveAccount{}
	err := queryAll(app.DB().NewQuery(`
		SELECT [[user]].[[id]], [[user]].[[name]], lower([[user]].[[email]]) AS [[email]]
		FROM {{leafen_workspaces}} [[workspace]]
		JOIN {{leafen_organization_memberships}} [[member]]
			ON [[member]].[[organization]] = [[workspace]].[[organization]] AND [[member]].[[status]] = 'active'
		JOIN {{users}} [[user]] ON [[user]].[[id]] = [[member]].[[user]]
		WHERE [[workspace]].[[id]] = {:workspaceId} AND [[user]].[[id]] > {:after}
		ORDER BY [[user]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "after": after, "limit": workspaceMoveAccountsWindow + 1}), &accounts)
	return accounts, err
}
