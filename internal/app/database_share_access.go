package app

import (
	"cmp"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database in a page is shared on its own: opened alone it has a
// share window of its own, its page's people one row in it as "〈page〉에
// 초대된 사용자", and someone it alone is shared with opens it alone and its
// rows — its path naming only it — while its page, and everything else on
// it, says they have no access. Its shares are kept apart from its page's
// (database_shares_schema.go), so no read of the page takes them for the
// page's. Every read of the database itself asks one decision,
// authorizeInlineDatabase: the role its page gives, widened by its own
// shares; someone with no role on the page reads the database alone
// (pageAuthorization.DatabaseOnly).

type databaseShareRoleMemoKey struct{ workspaceID, pageID, containerID, principalID string }

// A database's own share may give content edit ("내용 편집 허용"): its rows
// made, changed, copied and put in the trash, their values,
// icons and pages, while its views, properties, name, icon, cover and
// description stay as they are — edit for its content, its structure read
// only (ContentOnly).
var databaseShareRoleRanksSQL = pageShareRoleRankSQL("[[share]].[[role]]")

// databaseShareRoleOfRank is the role a rank gives, and whether it is
// content edit.
func databaseShareRoleOfRank(rank int) (pageAccessRole, bool) {
	if pageAccessRole(rank) == pageAccessRoleContentEdit {
		return pageAccessRoleEdit, true
	}
	return pageAccessRole(rank), false
}

// databaseShareRoleBelowSQL is the role a database's own share, bound as
// share, gives its items.
func databaseShareRoleBelowSQL(share string) string {
	return `CASE ` + share + `.[[role]] WHEN 'content_edit' THEN 'edit' ELSE ` + share + `.[[role]] END`
}

// databaseShareRole is the widest role a database's own shares give a
// person: shared with them, a group of theirs or their email. None for a
// database no longer in the page it was shared in, or in the trash.
func databaseShareRole(app core.App, workspaceID, pageID, containerID, principalID string) (pageAccessRole, error) {
	role, _, err := databaseShareGrant(app, workspaceID, pageID, containerID, principalID)
	return role, err
}

// databaseShareGrant is databaseShareRole with whether its edit is content
// edit alone.
func databaseShareGrant(app core.App, workspaceID, pageID, containerID, principalID string) (pageAccessRole, bool, error) {
	if workspaceID == "" || pageID == "" || containerID == "" || principalID == "" {
		return pageAccessRoleNone, false, nil
	}
	app = withAccessMemo(app)
	rank, err := remembered(app, databaseShareRoleMemoKey{workspaceID, pageID, containerID, principalID}, func() (int, error) {
		principals, err := loadPageSharePrincipals(app, workspaceID, principalID)
		if err != nil {
			return 0, err
		}
		params := dbx.Params{"workspaceId": workspaceID, "pageId": pageID, "containerId": containerID}
		var rank int
		err = app.DB().NewQuery(`
			SELECT COALESCE(MAX(` + databaseShareRoleRanksSQL + `), 0)
			FROM {{leafen_database_shares}} [[share]]
			WHERE [[share]].[[container_id]] = {:containerId} AND [[share]].[[page_id]] = {:pageId}
				AND ` + principals.condition("[[share]]", "workspaceId", params) + `
				AND ` + databaseSharedHereSQL("[[share]]") + `
		`).Bind(params).Row(&rank)
		return rank, err
	})
	role, contentOnly := databaseShareRoleOfRank(rank)
	if err != nil || role < pageAccessRoleNone || role > pageAccessRoleFullAccess {
		return pageAccessRoleNone, false, err
	}
	return role, contentOnly, nil
}

// databaseSharedHereSQL is true where a share's database is still the one it
// was shared as: a database of its own sources in the share's page, out of
// the trash.
func databaseSharedHereSQL(share string) string {
	return `EXISTS (
		SELECT 1 FROM {{leafen_database_containers}} [[shared_container]]
		WHERE [[shared_container]].[[id]] = ` + share + `.[[container_id]]
			AND [[shared_container]].[[page_id]] = ` + share + `.[[page_id]]
			AND [[shared_container]].[[workspace_id]] = ` + share + `.[[workspace_id]]
			AND [[shared_container]].[[kind]] = 'source'
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} [[shared_trash]]
				WHERE [[shared_trash]].[[container_id]] = [[shared_container]].[[id]])
	)`
}

// authorizeInlineDatabase authorizes a person on a database in a page: the
// role the page gives them — content edit of the page is edit of its
// content —, or the database's own shares' where wider. With
// no role on the page, its shares alone admit them to the database, and
// nothing else of the page (DatabaseOnly names it). Its role is theirs
// whatever minimum was asked, which only refuses, as a page's.
func authorizeInlineDatabase(
	app core.App, principalID, pageID, containerID string, minimum pageAccessRole,
) (pageAuthorization, error) {
	if principalID == "" || pageID == "" || containerID == "" || minimum <= pageAccessRoleNone {
		return pageAuthorization{}, permissionDenied()
	}
	app = withAccessMemo(app)
	inline, err := pageHoldsDatabase(app, pageID, containerID)
	if err != nil {
		return pageAuthorization{}, err
	}
	authorization, err := pageAccessToRead(authorizePageAccessRole(app, principalID, pageID, pageAccessRoleView))
	// A full-page database is its page, shared as one: past what the page
	// gives, it is asked here for its content alone (page_content_edit.go).
	if !inline {
		if err == nil && authorization.AccessRole != pageAccessRoleContentEdit {
			err = permissionDenied()
		}
		if err == nil {
			err = refuseDatabaseOffPage(app, pageID, containerID)
		}
		if err != nil {
			return pageAuthorization{}, err
		}
	}
	if err == nil {
		// Its page was asked to be read: past that, a workspace moving or moved to another server takes none of it
		// (workspace_move_fence.go). Unasked, an agent's new item went into the database left behind, told as made.
		if err := workspaceMoveFence(app, authorization.Page.GetString("workspace"), minimum); err != nil {
			return pageAuthorization{}, err
		}
		// Held to read alone, its database is too, whatever role either's shares give (undo_hold_reading.go).
		held, err := inlineDatabaseHold(app, authorization, pageID, containerID)
		if err != nil {
			return pageAuthorization{}, err
		}
		authorization = authorization.apartFromHold()
		if authorization.AccessRole == pageAccessRoleContentEdit {
			authorization.AccessRole, authorization.ContentOnly = pageAccessRoleEdit, true
		}
		if inline && authorization.AccessRole < pageAccessRoleFullAccess {
			shared, contentOnly, err := databaseShareGrant(app, authorization.Page.GetString("workspace"), pageID, containerID, principalID)
			if err != nil {
				return pageAuthorization{}, err
			}
			if shared > authorization.AccessRole || shared == authorization.AccessRole && authorization.ContentOnly && !contentOnly {
				authorization.AccessRole, authorization.Source = shared, pageAccessSource{Kind: pageAccessFromShares}
				authorization.ContentOnly = contentOnly
			}
		}
		if authorization.AccessRole < minimum {
			return pageAuthorization{}, permissionDenied()
		}
		return decisionUnderHold(app, held, minimum, authorization, nil)
	}
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" {
		return pageAuthorization{}, err
	}
	return authorizeDatabaseAlone(app, principalID, pageID, containerID, minimum)
}

// authorizeDatabaseAlone admits someone the page is closed to by its
// database's own shares, while the page's state lets anyone have a role on
// it and its workspace takes them as a page shared with them would: a page
// in the trash, being deleted or still being made keeps its database closed
// too. A database in a database's page (a row's) is shared with its page.
func authorizeDatabaseAlone(
	app core.App, principalID, pageID, containerID string, minimum pageAccessRole,
) (pageAuthorization, error) {
	if held, err := pageHoldsDatabase(app, pageID, containerID); err != nil || !held {
		return pageAuthorization{}, cmp.Or(err, permissionDenied())
	}
	page, fences, err := loadAccessPage(app, pageID, minimum)
	if err != nil {
		return pageAuthorization{}, err
	}
	if isDatabaseRowPageRecord(page) {
		return pageAuthorization{}, permissionDenied()
	}
	role, contentOnly, err := databaseShareGrant(app, page.GetString("workspace"), pageID, containerID, principalID)
	if err != nil {
		return pageAuthorization{}, err
	}
	return admitToDatabaseAlone(app, principalID, page, fences, containerID, minimum, role, contentOnly)
}

// admitToDatabaseAlone admits someone to a database of a page closed to them
// by the role they have in the database alone, as authorizeDatabaseAlone says.
func admitToDatabaseAlone(
	app core.App, principalID string, page *core.Record, fences pageFences, containerID string,
	minimum, role pageAccessRole, contentOnly bool,
) (pageAuthorization, error) {
	pageID := page.Id
	if role < minimum || role == pageAccessRoleNone {
		return pageAuthorization{}, permissionDenied()
	}
	workspace, held, err := pageStateAdmitsHeld(app, page, minimum, fences)
	if err != nil {
		return pageAuthorization{}, err
	}
	// A move holding the page holds its database's changes from whoever has the database alone, too.
	if minimum > pageAccessRoleView && held == "" {
		if held, err = pageMovesHoldOn(app, principalID, pageID, "", fences); err != nil {
			return pageAuthorization{}, err
		}
	}
	if held, err = databaseHoldOfContainer(app, held, pageID, containerID); err != nil {
		return pageAuthorization{}, err
	}
	if trashed, err := pageInTrashPath(app, pageID); err != nil {
		return pageAuthorization{}, err
	} else if trashed {
		return pageAuthorization{}, permissionDenied()
	}
	grant, err := authorizePageGrantWorkspace(app, principalID, workspace)
	if err != nil {
		return pageAuthorization{}, err
	}
	authorization := pageAuthorization{
		Workspace: grant, Page: page, AccessRole: role, ContentOnly: contentOnly,
		Source: pageAccessSource{Kind: pageAccessFromShares}, DatabaseOnly: containerID,
	}
	if held == pageBusyDatabaseMovingBack {
		return decisionUnderHold(app, held, minimum, authorization, nil)
	}
	return heldDecision(held, authorization, nil)
}

// sourceDatabase is the database in a page whose own source a data source
// is: its container and the page holding it.
type sourceDatabase struct {
	ContainerID string `db:"container_id"`
	PageID      string `db:"page_id"`
}

type dataSourceOwnDatabaseMemoKey struct{ dataSourceID string }

// dataSourceOwnDatabase finds the database a data source is one of the own
// sources of, or none. A read scope asks it once a data source: every item
// of a table asks it of the same one, and items judged together
// (notification_items_open.go) would otherwise ask it once an item.
func dataSourceOwnDatabase(app core.App, dataSourceID string) (sourceDatabase, error) {
	return remembered(app, dataSourceOwnDatabaseMemoKey{dataSourceID}, func() (sourceDatabase, error) {
		found := sourceDatabase{}
		err := app.DB().NewQuery(`
			SELECT [[container]].[[id]] AS [[container_id]], [[container]].[[page_id]]
			FROM {{leafen_database_container_sources}} [[member]]
			JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[member]].[[container_id]]
			WHERE [[member]].[[data_source_id]] = {:sourceId} AND [[member]].[[source_container_id]] = ''
				AND [[container]].[[kind]] = 'source'
			ORDER BY [[container]].[[id]] LIMIT 1
		`).Bind(dbx.Params{"sourceId": dataSourceID}).One(&found)
		if errors.Is(err, sql.ErrNoRows) {
			return sourceDatabase{}, nil
		}
		return found, err
	})
}

// rowSharedDatabase is the database whose own shares give a database item's
// page what they give the database (decideRowPageRole), as every list of
// items asks it — a search's too: its data source's own database, in the
// page holding the item (sourceDatabaseOnPage). None for an item whose
// sharing is unlinked from its database's — its own shares alone open it,
// whatever the database's give (database_row_unlinked_access.go).
func rowSharedDatabase(app core.App, rowID, dataSourceID, containerPageID string) (sourceDatabase, error) {
	database, err := sourceDatabaseOnPage(app, dataSourceID, containerPageID)
	if err != nil || database.ContainerID == "" {
		return sourceDatabase{}, err
	}
	if unlinked, err := pageShareUnlinked(app, rowID); err != nil || unlinked {
		return sourceDatabase{}, err
	}
	return database, nil
}

// sourceDatabaseOnPage is the database whose own shares give what they give
// it to a data source and its items on a page: the one the source is an own
// source of, on that page. None for one in another page, but where a move
// under way has the two parts of the one database stand apart (heldApart).
func sourceDatabaseOnPage(app core.App, dataSourceID, pageID string) (sourceDatabase, error) {
	database, err := dataSourceOwnDatabase(app, dataSourceID)
	if err != nil || database.ContainerID == "" || database.PageID == pageID {
		return database, err
	}
	if apart, err := heldApart(app, database.PageID, pageID); err != nil || !apart {
		return sourceDatabase{}, err
	}
	return database, nil
}

// databasesSharedOnPage are the databases of a page its own shares give a
// person, each with the widest role they give.
func databasesSharedOnPage(app core.App, workspaceID, pageID, principalID string) (map[string]pageAccessRole, error) {
	shared := map[string]pageAccessRole{}
	if workspaceID == "" || pageID == "" || principalID == "" {
		return shared, nil
	}
	principals, err := loadPageSharePrincipals(app, workspaceID, principalID)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"workspaceId": workspaceID, "pageId": pageID}
	rows := []struct {
		ContainerID string `db:"container_id"`
		Role        int    `db:"role"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[share]].[[container_id]], MAX(` + databaseShareRoleRanksSQL + `) AS [[role]]
		FROM {{leafen_database_shares}} [[share]] INDEXED BY [[idx_leafen_database_shares_page]]
		WHERE [[share]].[[page_id]] = {:pageId}
			AND ` + principals.condition("[[share]]", "workspaceId", params) + `
			AND ` + databaseSharedHereSQL("[[share]]") + `
		GROUP BY [[share]].[[container_id]]
	`).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if role, _ := databaseShareRoleOfRank(row.Role); role > pageAccessRoleNone && role <= pageAccessRoleFullAccess {
			shared[row.ContainerID] = role
		}
	}
	return shared, nil
}

// readableSource reports whether the actor may read a data source of another
// page: its page, or its own database's shares.
func (access *relationTargetPageAccess) readableSource(pageID, sourceID string) bool {
	if access.readable(pageID) || access.principalID == "" || access.failed != nil {
		return access.readable(pageID)
	}
	database, err := dataSourceOwnDatabase(access.app, sourceID)
	if err != nil {
		access.failed = err
		return false
	}
	if database.ContainerID == "" || database.PageID != pageID {
		return false
	}
	shared, err := authorizeInlineDatabase(access.app, access.principalID, pageID, database.ContainerID, pageAccessRoleView)
	if storageFailure(err) {
		access.failed = err
		return false
	}
	return err == nil && shared.Workspace.OwnerID == access.current.Workspace.OwnerID &&
		shared.Workspace.WorkspaceID == access.current.Workspace.WorkspaceID
}

// authorizeGraphReader authorizes the reader of a page's graph: the page, or
// for someone it is closed to, the databases of it shared with them alone,
// which the read carries alone (graphOnlyDatabases).
func authorizeGraphReader(app core.App, principalID, pageID string) (pageAuthorization, []string, error) {
	authorization, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) {
		return authorization, nil, err
	}
	alone, only, aloneErr := authorizePageDatabasesAlone(app, principalID, pageID)
	if aloneErr != nil && !isPermissionDenied(aloneErr) {
		return pageAuthorization{}, nil, aloneErr
	}
	if len(only) == 0 {
		return pageAuthorization{}, nil, err
	}
	return alone, only, nil
}

// authorizePageDatabasesAlone admits someone a page is closed to by the
// databases of it shared with them, which they read alone: the first one's
// decision, and every one of them.
func authorizePageDatabasesAlone(app core.App, principalID, pageID string) (pageAuthorization, []string, error) {
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return pageAuthorization{}, nil, permissionDenied()
	}
	if err != nil {
		return pageAuthorization{}, nil, err
	}
	shared, err := databasesSharedOnPage(app, page.GetString("workspace"), pageID, principalID)
	if err != nil {
		return pageAuthorization{}, nil, err
	}
	ids := make([]string, 0, len(shared))
	for id := range shared {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	first, only := pageAuthorization{}, []string{}
	for _, id := range ids {
		authorization, err := authorizeDatabaseAlone(app, principalID, pageID, id, pageAccessRoleView)
		if isPermissionDenied(err) && pageAccessHeld(err) == "" {
			continue
		}
		if err != nil {
			return pageAuthorization{}, nil, err
		}
		if len(only) == 0 {
			first = authorization
		}
		only = append(only, id)
	}
	return first, only, nil
}

// pageResponseOfDatabasesAlone is a page as someone it is closed to reads it
// for the databases of it shared with them alone: its place, and none of its
// own name, look or words, which aren't theirs to read.
func pageResponseOfDatabasesAlone(page *core.Record, only []string) pageResponse {
	return pageResponse{
		ID: page.Id, WorkspaceID: page.GetString("workspace"), Kind: pageKindPage,
		Revision: page.GetInt("revision"), Cursor: page.GetInt("cursor"),
		CreatedAt: page.GetString("created"), UpdatedAt: page.GetString("updated"),
		BacklinksDisplay: page.GetString("backlinks_display"), PageCommentsDisplay: page.GetString("page_comments_display"),
		TableOfContentsDisplay: pageTableOfContentsDisplay(page), InlineCommentsDisplay: pageInlineCommentsDisplay(page),
		DatabasesAlone: slices.Clone(only),
	}
}

// databaseSharesWithPersonSQL selects the shares of databases with the person
// bound as userParameter: with them, with a group of the share's workspace
// they are in, or with an address of theirs that workspace trusts. Each way
// is found by its own index. Asked together of each share, the groups of
// whichever workspace it names left SQLite to read every share of the server,
// each time anyone opened the app.
func databaseSharesWithPersonSQL(userParameter string) string {
	person := "{:" + userParameter + "}"
	return `SELECT [[named_share]].[[id]] FROM {{leafen_database_shares}} [[named_share]]
			WHERE [[named_share]].[[principal_type]] = 'user' AND [[named_share]].[[principal_id]] = ` + person + `
		UNION
		SELECT [[group_share]].[[id]] FROM (` + personWorkspaceGroupsSQL(person) + `) [[share_group]]
		CROSS JOIN {{leafen_database_shares}} [[group_share]] ON [[group_share]].[[workspace_id]] = [[share_group]].[[workspace_id]]
			AND [[group_share]].[[principal_type]] = 'group' AND [[group_share]].[[principal_id]] = [[share_group]].[[group_id]]
		UNION
		SELECT [[address_share]].[[id]] FROM {{leafen_database_shares}} [[address_share]]
			WHERE [[address_share]].[[principal_type]] = 'email' AND ` + accountShareEmailSQL("[[address_share]]", userParameter)
}

// databaseShareGuestWorkspacesSQL adds, after bootstrapShareRootsSQL's reader
// workspaces, those where a database is shared with the person on its own:
// they are a guest there as a page shared with them makes them one. The
// database's page stays out of their shared pages: they read it alone.
var databaseShareGuestWorkspacesSQL = `
			UNION
			SELECT [[database_share]].[[workspace_id]] FROM {{leafen_database_shares}} [[database_share]]
			CROSS JOIN {{leafen_pages}} [[database_page]] ON [[database_page]].[[id]] = [[database_share]].[[page_id]]
			WHERE [[database_share]].[[id]] IN (` + databaseSharesWithPersonSQL("principalId") + `)
				AND [[database_share]].[[workspace_id]] IN (SELECT [[id]] FROM [[reader_workspaces]])
				AND ` + databaseSharedHereSQL("[[database_share]]") + `
				AND [[database_page]].[[notion_import_staging]] = FALSE AND [[database_page]].[[deletion_job_id]] = ''
				AND ` + pageOutOfTrashPathSQL("[[database_page]].[[id]]")

type pageHoldsDatabaseMemoKey struct{ pageID, containerID string }

// pageHoldsDatabase reports whether a database of its own sources is inside
// the page, the one its shares are of: a full-page database is its page,
// shared as one.
func pageHoldsDatabase(app core.App, pageID, containerID string) (bool, error) {
	return remembered(app, pageHoldsDatabaseMemoKey{pageID, containerID}, func() (bool, error) {
		var held bool
		err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_containers}} [[container]]
			JOIN {{leafen_pages}} [[holder]] ON [[holder]].[[id]] = [[container]].[[page_id]] AND [[holder]].[[kind]] != 'database'
			WHERE [[container]].[[id]] = {:containerId} AND [[container]].[[page_id]] = {:pageId} AND [[container]].[[kind]] = 'source')`).
			Bind(dbx.Params{"containerId": containerID, "pageId": pageID}).Row(&held)
		return held, err
	})
}

// authorizePageOrDatabase authorizes a page's body, or, where a request names
// a database of it, that database for someone it alone is shared with.
func authorizePageOrDatabase(
	app core.App, principalID, pageID, containerID string, requirement permissionRequirement,
) (pageAuthorization, error) {
	authorization, err := authorizePageBody(app, principalID, pageID, requirement)
	if containerID = strings.TrimSpace(containerID); containerID == "" || !isPermissionDenied(err) || pageAccessHeld(err) != "" {
		return authorization, err
	}
	return authorizeInlineDatabase(app, principalID, pageID, containerID, pageAccessRoleForWorkspaceRequirement(requirement))
}

// authorizeSourceReader authorizes reading a data source on its page: the
// page, or for someone it is closed to, the database of the page the source
// is one of the own sources of, where it is shared with them.
func authorizeSourceReader(app core.App, principalID, pageID, dataSourceID string) (pageAuthorization, error) {
	authorization, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) {
		return authorization, err
	}
	database, lookupErr := dataSourceOwnDatabase(app, dataSourceID)
	if lookupErr != nil || database.ContainerID == "" || database.PageID != pageID {
		return pageAuthorization{}, cmp.Or(lookupErr, err)
	}
	return authorizeInlineDatabase(app, principalID, pageID, database.ContainerID, pageAccessRoleView)
}
