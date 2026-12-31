package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's page that stands in someone's lists on its own goes out of
// them with what holds it, too: with its data source, or with the block of
// its database, sent to the trash — shared with them or a favorite — and, a
// favorite, with any page above it. The page holding the database, or the
// one sent there above it, is the change of the page list then, not the
// database's page, so an open screen kept the page in its lists, and one
// opened meanwhile lacked it as it came back, till it was loaded again. A
// read of the changes looks under the changed pages for those pages of the
// reader's: what brings its database back, or moves it, names them again.

// databasePageUnderChange is a database page of the reader's own lists under
// a changed page; Gone is whether nothing said of it means it left them.
type databasePageUnderChange struct {
	ID   string `db:"id"`
	Gone bool   `db:"gone"`
}

// databasePagesUnderChanges are the database pages the person may list on
// their own whose databases stand on the changed pages, or, of their
// favorites and those holding a favorite database, under one however deep. A
// wiki's pages are pages of the list themselves.
func databasePagesUnderChanges(app core.App, principalID, workspaceID string, changed []string) ([]databasePageUnderChange, error) {
	encoded, err := json.Marshal(changed)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"principalId": principalID, "workspaceId": workspaceID, "ids": string(encoded)}
	above := pageAncestryParentSQL("[[row_page]]")
	found := []databasePageUnderChange{}
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[own]] ([[id]]) AS (
			SELECT [[page_id]] FROM {{leafen_page_favorites}}
			WHERE [[principal_id]] = {:principalId} AND [[favorite]] = 1 AND [[workspace_id]] = {:workspaceId}
			UNION
			SELECT [[page_id]] FROM {{leafen_database_favorites}} INDEXED BY [[idx_leafen_database_favorites_principal]]
			WHERE [[principal_id]] = {:principalId} AND [[favorite]] = 1 AND [[workspace_id]] = {:workspaceId}
		),
		[[held]] ([[id]], [[holder]]) AS (
			SELECT [[row_page]].[[id]], ` + above + `
			FROM [[own]] CROSS JOIN {{leafen_pages}} [[row_page]]
			WHERE [[row_page]].[[id]] = [[own]].[[id]] AND NOT ` + bootstrapSidebarKindSQL("[[row_page]]") + `
		),
		[[above]] ([[holder]], [[at]]) AS (
			SELECT [[holder]], [[holder]] FROM [[held]] WHERE [[holder]] != ''
			UNION
			SELECT [[above]].[[holder]], ` + pageAncestryParentSQL("[[step]]") + `
			FROM [[above]] CROSS JOIN {{leafen_pages}} [[step]]
			WHERE [[step]].[[id]] = [[above]].[[at]]
		)
		SELECT [[id]], 1 AS [[gone]] FROM [[held]]
		WHERE [[holder]] IN (SELECT [[holder]] FROM [[above]] WHERE [[at]] IN (SELECT [[value]] FROM json_each({:ids})))
	`).Bind(params).All(&found); err != nil {
		return nil, err
	}
	// Those shared with the person, read only where a changed page holds a
	// database: one they open the database of is in none of their lists, and
	// is gone from them only with its data source.
	sources := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_data_sources}} INDEXED BY [[idx_leafen_data_sources_page_id_lookup]]
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&sources); err != nil || len(sources) == 0 {
		return found, err
	}
	if encoded, err = json.Marshal(sources); err != nil {
		return nil, err
	}
	shared := []databasePageUnderChange{}
	if err := app.DB().NewQuery(`
		WITH` + bootstrapShareRootsSQL + `
		SELECT DISTINCT [[row_page]].[[id]], ` + dataSourceInTrashSQL("[[row_page]].[[data_source_id]]") + ` AS [[gone]]
		FROM [[shared_roots]] CROSS JOIN {{leafen_pages}} [[row_page]]
		WHERE [[row_page]].[[id]] = [[shared_roots]].[[id]]
			AND [[row_page]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))
			AND NOT ` + bootstrapSidebarKindSQL("[[row_page]]") + `
	`).Bind(bootstrapSharedParams(dbx.Params{"principalId": principalID, "sources": string(encoded)})).All(&shared); err != nil {
		return nil, err
	}
	return append(found, shared...), nil
}
