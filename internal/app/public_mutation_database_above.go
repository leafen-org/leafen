package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database item's page follows its database's sharing: the pages above it
// and the database's own shares (its ?database= window), which give its
// items what they give the database (decideRowPageRole). Its share window
// reads both as what is above it — someone shared the database alone is in
// its group of people named for the database, a share of the item's own no
// wider than the database's goes under that group with no "differs" line,
// one set back to it inherits again, and unlinking the item keeps a copy of
// it — so the window says what opens the item.

// databaseAbove is the database whose own shares a database item's page
// follows: its container and the page holding it. None for another page,
// and for an item whose sharing is unlinked from its database's.
type databaseAbove struct{ ContainerID, PageID string }

// loadDatabaseAbove is the database a page follows the own shares of, as
// its role is decided (rowSharedDatabase).
func loadDatabaseAbove(app core.App, page *core.Record) (databaseAbove, error) {
	if page == nil || !isDatabaseRowPageRecord(page) {
		return databaseAbove{}, nil
	}
	if unlinked, err := pageShareUnlinked(app, page.Id); err != nil || unlinked {
		return databaseAbove{}, err
	}
	return rowDatabaseOf(app, page)
}

// rowDatabaseOf is a database item's page's database whose own shares it
// follows while linked: its data source's own database, in the page
// holding the item.
func rowDatabaseOf(app core.App, page *core.Record) (databaseAbove, error) {
	if page == nil || !isDatabaseRowPageRecord(page) {
		return databaseAbove{}, nil
	}
	holder, err := databaseRowPageAbove(app, page)
	if isPermissionDenied(err) {
		return databaseAbove{}, nil
	}
	if err != nil {
		return databaseAbove{}, err
	}
	database, err := dataSourceOwnDatabase(app, page.GetString("data_source_id"))
	if err != nil || database.ContainerID == "" || database.PageID != holder {
		return databaseAbove{}, err
	}
	return databaseAbove{ContainerID: database.ContainerID, PageID: database.PageID}, nil
}

// bind binds the database as sharesAboveSQL reads it.
func (above databaseAbove) bind(params dbx.Params) dbx.Params {
	params["aboveDatabase"], params["aboveDatabasePage"] = above.ContainerID, above.PageID
	return params
}

// sharesAboveSQL is the shares above a page: those of the pages bound as the
// JSON list {:pages}, then the own shares of the database bound as
// {:aboveDatabase} in the page {:aboveDatabasePage} (databaseAbove.bind;
// none bound empty), with an empty page of theirs — the group naming the
// database names where they come from — and content edit as the edit it
// gives the database's items. Each has the columns a page's share has that
// the window reads.
func sharesAboveSQL() string {
	return `(SELECT [[id]],[[workspace_id]],[[page_id]],[[principal_type]],[[principal_id]],[[role]],[[created_at]]
		FROM {{leafen_page_permissions}} WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))
		UNION ALL
		SELECT [[share]].[[id]],[[share]].[[workspace_id]],'',[[share]].[[principal_type]],[[share]].[[principal_id]],
			CASE [[share]].[[role]] WHEN 'content_edit' THEN 'edit' ELSE [[share]].[[role]] END,[[share]].[[created_at]]
		FROM {{leafen_database_shares}} [[share]] INDEXED BY [[idx_leafen_database_shares_page]]
		WHERE [[share]].[[page_id]]={:aboveDatabasePage} AND [[share]].[[container_id]]={:aboveDatabase}
			AND ` + databaseSharedHereSQL("[[share]]") + `)`
}

// databaseAboveShareRoles adds to the widest roles the pages above give each
// principal what the database's own shares give them.
func databaseAboveShareRoles(app core.App, above databaseAbove, roles map[sharePrincipalKey]pageAccessRole) error {
	if above.ContainerID == "" {
		return nil
	}
	rows := []storedPageShareRole{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[principal_type]],[[principal_id]],[[role]] FROM ` + sharesAboveSQL() + ` WHERE [[page_id]]=''
	`).Bind(above.bind(dbx.Params{"pages": "[]"})).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		key := sharePrincipalKey{row.PrincipalType, row.PrincipalID}
		if role := pageAccessRoleFromTeamspaceRole(row.Role); role > roles[key] {
			roles[key] = role
		}
	}
	return nil
}

// dropShareOverrideMatchingAbove lets a linked page — a database item's too —
// inherit someone again once the role of its own it gives them is what the
// pages above, or the item's database, give that person, by their account or
// an address of theirs: one raised and set back reads as inherited, and the
// "differs" note goes.
func dropShareOverrideMatchingAbove(app core.App, page *core.Record, state storedPublicMutationState, permissionID string) error {
	unlinked, err := pageShareUnlinked(app, state.PageID)
	if err != nil || unlinked {
		return err
	}
	ids, err := loadPageAccessAncestorIDs(app, state.WorkspaceID, state.PageID)
	if err != nil || len(ids) < 2 {
		return err
	}
	encoded, err := json.Marshal(ids[1:])
	if err != nil {
		return err
	}
	above, err := loadDatabaseAbove(app, page)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		DELETE FROM {{leafen_page_permissions}}
		WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId} AND [[rule_id]]=''
			AND [[principal_type]]!='workspace'
			AND [[role]]=(
				SELECT [[above]].[[role]] FROM ` + sharesAboveSQL() + ` [[above]]
				JOIN {{leafen_page_permissions}} [[own]] ON [[own]].[[id]]={:id}
				WHERE [[above]].[[workspace_id]]={:workspaceId} AND ` + sameShareholderSQL("[[own]]", "[[above]]") + `
				ORDER BY CASE [[above]].[[role]] WHEN 'view' THEN 1 WHEN 'comment' THEN 2
					WHEN 'edit' THEN 3 WHEN 'full_access' THEN 4 ELSE 0 END DESC
				LIMIT 1)
	`).Bind(above.bind(dbx.Params{
		"id": permissionID, "workspaceId": state.WorkspaceID, "pageId": state.PageID, "pages": string(encoded),
	})).Execute()
	return err
}
