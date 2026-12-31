package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseSourceRole is what a person may do with the database a data source
// is in: their role there, whether its edit is content edit alone
// (ContentOnly), and the database whose own shares give it, where they give
// more than its page does (OwnShares; empty where its page gives it).
type databaseSourceRole struct {
	Role        pageAccessRole
	ContentOnly bool
	OwnShares   sourceDatabase
}

// databaseSourceRoleOf decides it as the database itself is decided
// (authorizeInlineDatabase): by its page, or by its own shares where wider.
// Asked of its page alone, a property's access rule took each property that
// has one from whoever the database was shared with on its own, and held
// whoever its shares give more than its page to what the page gives.
func databaseSourceRoleOf(app core.App, personID, dataSourceID string) (databaseSourceRole, error) {
	app = withAccessMemo(app)
	var pageID string
	if found, err := queryRow(app.DB().NewQuery(`SELECT `+dataSourceReadPageSQL+` FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": dataSourceID}), &pageID); err != nil || !found {
		return databaseSourceRole{}, err
	}
	onPage, err := pageRoleDespiteHold(app, personID, pageID)
	role := databaseSourceRole{Role: onPage}
	if err != nil || onPage >= pageAccessRoleFullAccess {
		return role, err
	}
	database, err := sourceDatabaseOnPage(app, dataSourceID, pageID)
	if err != nil || database.ContainerID == "" {
		return role, err
	}
	shared, err := pageAccessDespiteHold(authorizeInlineDatabase(app, personID, database.PageID, database.ContainerID, pageAccessRoleView))
	if isPermissionDenied(err) {
		return role, nil
	}
	if err == nil && shared.AccessRole > onPage {
		role = databaseSourceRole{Role: shared.AccessRole, ContentOnly: shared.ContentOnly, OwnShares: database}
	}
	return role, err
}

// pageRoleDespiteHold is a person's role on a page, none where it is closed
// to them. Held for a while — by a copy being made of it, or a way back — the
// page shows them what it does by their role apart from the hold: the copy's
// maker, someone with full access to it too, saw no closed value there.
func pageRoleDespiteHold(app core.App, personID, pageID string) (pageAccessRole, error) {
	if pageID == "" {
		return pageAccessRoleNone, nil
	}
	authorization, err := pageAccessDespiteHold(authorizePageAccessRole(app, personID, pageID, pageAccessRoleView))
	if isPermissionDenied(err) {
		return pageAccessRoleNone, nil
	}
	return authorization.AccessRole, err
}

// databaseShareSource is which of a database's own shares gives a person the
// role they give: the person's own, or their address's, before a group's at
// the same role.
func databaseShareSource(app core.App, workspaceID, personID string, database sourceDatabase) (pageAccessSource, error) {
	principals, err := loadPageSharePrincipals(app, workspaceID, personID)
	if err != nil {
		return pageAccessSource{}, err
	}
	params := dbx.Params{"workspaceId": workspaceID, "pageId": database.PageID, "containerId": database.ContainerID}
	kind, id := "", ""
	if _, err := queryRow(app.DB().NewQuery(`
		SELECT [[share]].[[principal_type]], [[share]].[[principal_id]] FROM {{leafen_database_shares}} [[share]]
		WHERE [[share]].[[container_id]] = {:containerId} AND [[share]].[[page_id]] = {:pageId}
			AND `+principals.condition("[[share]]", "workspaceId", params)+`
		ORDER BY `+databaseShareRoleRanksSQL+` DESC, [[share]].[[principal_type]] = 'group'
		LIMIT 1
	`).Bind(params), &kind, &id); err != nil {
		return pageAccessSource{}, err
	}
	if kind == "group" {
		return pageAccessSource{Kind: pageAccessFromGroup, GroupID: id}, nil
	}
	return pageAccessSource{Kind: pageAccessFromPerson}, nil
}
