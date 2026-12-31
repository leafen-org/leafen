package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's ancestry runs through its parent pages up to the workspace. A
// database page's parent is its data source, so its ancestry continues at
// the page holding its database, or for a page of a wiki at the page it sits
// under in the wiki; a sub-page of a database page reaches that page through
// the database page. A database page is in the trash while its row, or its
// data source, is.

// pageAncestryParentSQL names the page above the page aliased: its parent
// page, for a page of a wiki the page it sits under in the wiki, or for
// another database page the page holding its database.
func pageAncestryParentSQL(alias string) string {
	return `(CASE WHEN ` + alias + `.[[data_source_id]] = '' THEN ` + alias + `.[[parent_id]]
		ELSE COALESCE((SELECT CASE WHEN [[ancestry_source]].[[wiki]] = 1
				AND COALESCE([[ancestry_row]].[[subitem_parent_id]], '') != ''
				THEN [[ancestry_row]].[[subitem_parent_id]] ELSE ` + databaseReadPageSQL("[[ancestry_source]].[[id]]", "[[ancestry_source]].[[page_id]]") + ` END
			FROM {{leafen_data_sources}} AS [[ancestry_source]]
			LEFT JOIN {{leafen_database_rows}} AS [[ancestry_row]] ON [[ancestry_row]].[[id]] = ` + alias + `.[[id]]
			WHERE [[ancestry_source]].[[id]] = ` + alias + `.[[data_source_id]]), '') END)`
}

// pageInTrashSQL reports whether the page aliased is in the trash itself:
// a page by its own trash state, a database page by its row's or by its data
// source's, in whichever way that went there (dataSourceInTrashSQL), and a
// template's page while its template is deleted, which its sub-pages go to
// the trash with (database_template_trash.go). It is the trash's one rule:
// a page's life (page_life.go) and a list's walk (pageTrashWalkSQL) step by
// it, and a database item's every read asks its life
// (database_item_trash.go).
func pageInTrashSQL(alias string) string {
	return `(CASE WHEN ` + alias + `.[[data_source_id]] = '' THEN ` + alias + `.[[in_trash]] = 1
		ELSE NOT ` + databaseRowNotTrashedSQL(alias+`.[[id]]`) + `
			OR ` + dataSourceInTrashSQL(alias+`.[[data_source_id]]`) + `
			OR (` + alias + `.[[` + databaseTemplatePageField + `]] AND EXISTS (
				SELECT 1 FROM {{leafen_database_toolbar_template_state}} AS [[template_trash]]
				WHERE [[template_trash]].[[template_id]] = ` + alias + `.[[id]] AND [[template_trash]].[[deleted_at]] != '')) END)`
}

// pageTrashedAtSQL names when the page aliased went to the trash itself.
func pageTrashedAtSQL(alias string) string {
	return `(CASE WHEN ` + alias + `.[[data_source_id]] = '' THEN ` + alias + `.[[trashed_at]]
		ELSE COALESCE((SELECT strftime('%Y-%m-%dT%H:%M:%fZ', [[row_trash_time]].[[trashed_at]] / 1000.0, 'unixepoch')
			FROM {{leafen_database_row_trash}} AS [[row_trash_time]]
			WHERE [[row_trash_time]].[[row_id]] = ` + alias + `.[[id]]), '') END)`
}

// pageTrashedAtOrSourceSQL names when the page aliased went to the trash
// itself, a database page with its row or else with what holds it there:
// its data source, kept in its database there, gone there with its
// database's block or with its database deleted from its page, or its
// template deleted. The banner on such a page, and on a page under it,
// says when its source went ("… 님이 이 페이지를 지금에 휴지통으로
// 이동했습니다"); the pages under such an item open with no
// banner, its time read as none. A list's walk reads pageTrashedAtSQL alone:
// only a page's own read answers when.
func pageTrashedAtOrSourceSQL(alias string) string {
	at := func(milliseconds string) string {
		return `strftime('%Y-%m-%dT%H:%M:%fZ', ` + milliseconds + ` / 1000.0, 'unixepoch')`
	}
	return `COALESCE(NULLIF(` + pageTrashedAtSQL(alias) + `, ''), CASE WHEN ` + alias + `.[[data_source_id]] = '' THEN NULL ELSE COALESCE(
		(SELECT ` + at("[[source_kept]].[[deleted_at]]") + ` FROM {{leafen_data_source_trash_in_place}} AS [[source_kept]]
			WHERE [[source_kept]].[[data_source_id]] = ` + alias + `.[[data_source_id]]),
		(SELECT ` + at("MAX([[source_trash]].[[deleted_at]])") + ` FROM {{leafen_database_container_sources}} AS [[source_own]]
			JOIN {{leafen_database_container_trash}} AS [[source_trash]]
				ON [[source_trash]].[[container_id]] = [[source_own]].[[container_id]] AND [[source_trash]].[[kind]] = 'source'
			WHERE [[source_own]].[[data_source_id]] = ` + alias + `.[[data_source_id]] AND [[source_own]].[[source_container_id]] = ''),
		(SELECT ` + at("MAX([[source_deleted]].[[deleted_at]])") + ` FROM {{leafen_data_sources}} AS [[source_deleted_own]]
			CROSS JOIN {{leafen_deleted_databases}} AS [[source_deleted]] ON [[source_deleted]].[[page_id]] = [[source_deleted_own]].[[page_id]]
			CROSS JOIN json_each([[source_deleted]].[[data_source_ids]]) AS [[source_member]]
			WHERE [[source_deleted_own]].[[id]] = ` + alias + `.[[data_source_id]] AND [[source_member]].[[value]] = [[source_deleted_own]].[[id]]),
		(SELECT NULLIF([[template_state]].[[deleted_at]], '') FROM {{leafen_database_toolbar_template_state}} AS [[template_state]]
			WHERE [[template_state]].[[template_id]] = ` + alias + `.[[id]] AND ` + alias + `.[[` + databaseTemplatePageField + `]])) END, '')`
}

// pageTrashedByOrSourceSQL names who sent the page aliased to the trash, by
// the steps pageTrashedAtOrSourceSQL names when: a page by its last edit, as
// the app names a page's (PageTrashBanner.tsx), a database page by its row's
// trash, or else by who sent what holds it there — its data source, kept in
// its database there, its database's block, its database deleted from its
// page, or its template. The banner on such a page, and on a page under it,
// names whoever sent its source there, not the page's last editor (an item
// a person last edited, its source sent there through the API, names the
// integration; an item the integration made, its database sent there by a
// person from its menu, names the person); the API keeps the item's last
// editor. One the trash kept no name for names its last editor.
func pageTrashedByOrSourceSQL(alias string) string {
	return `COALESCE(CASE WHEN ` + alias + `.[[data_source_id]] = '' THEN NULL ELSE COALESCE(
		(SELECT NULLIF([[row_trash_by]].[[trashed_by]], '') FROM {{leafen_database_row_trash}} AS [[row_trash_by]]
			WHERE [[row_trash_by]].[[row_id]] = ` + alias + `.[[id]]),
		(SELECT NULLIF([[source_kept_by]].[[deleted_by]], '') FROM {{leafen_data_source_trash_in_place}} AS [[source_kept_by]]
			WHERE [[source_kept_by]].[[data_source_id]] = ` + alias + `.[[data_source_id]]),
		(SELECT NULLIF([[source_tombstone]].[[deleted_by]], '') FROM {{leafen_database_container_sources}} AS [[source_own_by]]
			JOIN {{leafen_database_container_trash}} AS [[source_trash_by]]
				ON [[source_trash_by]].[[container_id]] = [[source_own_by]].[[container_id]] AND [[source_trash_by]].[[kind]] = 'source'
			JOIN {{leafen_block_trash_tombstones}} AS [[source_tombstone]]
				ON [[source_tombstone]].[[root_block_id]] = [[source_trash_by]].[[root_block_id]]
			WHERE [[source_own_by]].[[data_source_id]] = ` + alias + `.[[data_source_id]] AND [[source_own_by]].[[source_container_id]] = ''
			ORDER BY [[source_trash_by]].[[deleted_at]] DESC LIMIT 1),
		(SELECT NULLIF([[source_deleted_by]].[[deleted_by]], '') FROM {{leafen_data_sources}} AS [[source_deleted_by_own]]
			CROSS JOIN {{leafen_deleted_databases}} AS [[source_deleted_by]] ON [[source_deleted_by]].[[page_id]] = [[source_deleted_by_own]].[[page_id]]
			CROSS JOIN json_each([[source_deleted_by]].[[data_source_ids]]) AS [[source_member_by]]
			WHERE [[source_deleted_by_own]].[[id]] = ` + alias + `.[[data_source_id]] AND [[source_member_by]].[[value]] = [[source_deleted_by_own]].[[id]]
			ORDER BY [[source_deleted_by]].[[deleted_at]] DESC LIMIT 1),
		(SELECT NULLIF([[template_state_by]].[[deleted_by]], '') FROM {{leafen_database_toolbar_template_state}} AS [[template_state_by]]
			WHERE [[template_state_by]].[[template_id]] = ` + alias + `.[[id]] AND ` + alias + `.[[` + databaseTemplatePageField + `]]
				AND [[template_state_by]].[[deleted_at]] != '')) END, ` + alias + `.[[last_edited_by]], '')`
}

// syncDatabaseRowSubPageTeamspaces puts the sub-pages under the given
// database pages, at any depth, in their database page's teamspace or
// private pages, as when a row moves to a page in another teamspace; one
// that leaves a teamspace leaves its roles there, as any moved page does
// (pageTeamspaceRolesLeftSQL).
func syncDatabaseRowSubPageTeamspaces(app core.App, rowIDs []string) error {
	const descendants = `
			WITH RECURSIVE [[descendants]] ([[id]]) AS (
				SELECT [[id]] FROM {{leafen_pages}} WHERE [[parent_id]] = {:rowId} AND [[data_source_id]] = ''
				UNION
				-- From each found page to its children by key: SQLite's own
				-- order read every page, given the nightly statistics (2026-10-18).
				SELECT [[page]].[[id]] FROM [[descendants]]
				CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[parent_id]] = [[descendants]].[[id]]
				WHERE [[page]].[[data_source_id]] = ''
			)`
	for _, rowID := range rowIDs {
		if _, err := app.DB().NewQuery(descendants + `
			UPDATE {{leafen_pages}} SET
				[[teamspace_id]] = (SELECT [[row_page]].[[teamspace_id]] FROM {{leafen_pages}} AS [[row_page]] WHERE [[row_page]].[[id]] = {:rowId}),
				[[private_owner_id]] = (SELECT [[row_page]].[[private_owner_id]] FROM {{leafen_pages}} AS [[row_page]] WHERE [[row_page]].[[id]] = {:rowId})
			WHERE [[id]] IN (SELECT [[id]] FROM [[descendants]])
		`).Bind(dbx.Params{"rowId": rowID}).Execute(); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(descendants + pageTeamspaceRolesLeftSQL("[[descendants]]")).
			Bind(dbx.Params{"rowId": rowID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
