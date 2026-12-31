package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The paths of a database in a page that someone it alone is shared with
// takes besides reading and editing it: the database heads their sidebar's
// Shared section,
// its "알림 받기" and favorite are theirs, its editors paste values into many
// of its rows at once, and its export follows the page's rule for guests —
// dimmed unless they have its full access — while the workspace's people
// export what they read. Each asks the one decision on a database's own
// shares (authorizeInlineDatabase).

// authorizePageOrEditedDatabases authorizes a change of rows on a page: its
// writers, or someone editing a database of it by its own shares, whose
// rows' own checks (authorizeRowDatabase) keep each change to a database
// theirs.
func authorizePageOrEditedDatabases(app core.App, principalID, pageID string) (pageAuthorization, error) {
	authorization, err := authorizePageBody(app, principalID, pageID, permissionWorkspaceWrite)
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) {
		return authorization, err
	}
	editable, sharedErr := databasesEditableAlone(app, principalID, pageID)
	if isPermissionDenied(sharedErr) || sharedErr == nil && len(editable) == 0 {
		return pageAuthorization{}, err
	}
	if sharedErr != nil {
		return pageAuthorization{}, sharedErr
	}
	return authorizeInlineDatabase(app, principalID, pageID, editable[0], pageAccessRoleEdit)
}

// authorizeExportedPageOrDatabase authorizes the page an export reads: the
// page, a guest only with its full access (refuseGuestPageExport); or, for
// an export of a database's own source, that database by its own shares, a
// guest again only with its full access. An export only reads, though its
// request and its turns are kept in transactions (pageAccessToRead).
func authorizeExportedPageOrDatabase(app core.App, actorID, workspaceID, pageID string, scope workspaceExportScope) (pageAuthorization, error) {
	page, err := pageAccessToRead(authorizePageAccessRole(app, actorID, pageID, pageAccessRoleView))
	if err == nil && page.Workspace.WorkspaceID != workspaceID {
		return pageAuthorization{}, permissionDenied()
	}
	if err == nil {
		if err = refuseGuestPageExport(app, actorID, workspaceID, page.Page); err == nil {
			return page, nil
		}
	}
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || scope.Kind != workspaceExportScopeDatabase {
		return pageAuthorization{}, err
	}
	database, lookupErr := dataSourceOwnDatabase(app, scope.TargetID)
	if lookupErr != nil || database.ContainerID == "" || database.PageID != pageID {
		return pageAuthorization{}, cmp.Or(lookupErr, err)
	}
	shared, sharedErr := pageAccessToRead(authorizeInlineDatabase(app, actorID, pageID, database.ContainerID, pageAccessRoleView))
	if sharedErr != nil {
		return pageAuthorization{}, sharedErr
	}
	if shared.Workspace.WorkspaceID != workspaceID {
		return pageAuthorization{}, permissionDenied()
	}
	if guest, guestErr := workspaceGuest(app, actorID, workspaceID); guestErr != nil {
		return pageAuthorization{}, guestErr
	} else if guest && shared.apartFromHold().AccessRole < pageAccessRoleFullAccess {
		return pageAuthorization{}, permissionDenied()
	}
	return shared, nil
}

// bootstrapDatabasesSharedAlone lists the databases shared with a person on
// their own whose page is closed to them — with pageIDs, those on these pages
// only — named and drawn as favorite databases are
// (bootstrapDatabaseFavorites), each marked sharedAlone, its favorite theirs:
// their sidebar's Shared section draws each as a database row, the
// database's name and table glyph.
func bootstrapDatabasesSharedAlone(app core.App, principalID string, pageIDs []string) ([]databaseFavoriteProjection, error) {
	params, within := dbx.Params{"principalId": principalID}, "1"
	if pageIDs != nil {
		if len(pageIDs) == 0 {
			return nil, nil
		}
		encoded, err := json.Marshal(pageIDs)
		if err != nil {
			return nil, err
		}
		params["pageIds"], within = string(encoded), `[[share]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pageIds}))`
	}
	candidates := []struct {
		ContainerID string `db:"container_id"`
		PageID      string `db:"page_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[share]].[[container_id]], [[share]].[[page_id]]
		FROM {{leafen_database_shares}} [[share]]
		WHERE [[share]].[[id]] IN (` + databaseSharesWithPersonSQL("principalId") + `)
			AND ` + databaseSharedHereSQL("[[share]]") + ` AND ` + within + `
		GROUP BY [[share]].[[container_id]], [[share]].[[page_id]]
		ORDER BY MIN([[share]].[[created_at]]), [[share]].[[container_id]]
	`).Bind(params).All(&candidates); err != nil {
		return nil, err
	}
	shown := []databaseFavoriteProjection{}
	for _, candidate := range candidates {
		authorization, err := authorizeInlineDatabase(app, principalID, candidate.PageID, candidate.ContainerID, pageAccessRoleView)
		if isPermissionDenied(err) || err == nil && authorization.DatabaseOnly == "" {
			continue
		}
		if err != nil {
			return nil, err
		}
		projection, err := databaseSharedAloneProjection(app, principalID, candidate.ContainerID, candidate.PageID, authorization.Workspace.WorkspaceID)
		if err != nil {
			return nil, err
		}
		shown = append(shown, projection)
	}
	containers := make([]string, 0, len(shown))
	for _, database := range shown {
		containers = append(containers, database.ContainerID)
	}
	names, err := inlineDatabaseRowNames(app, principalID, containers)
	if err != nil {
		return nil, err
	}
	for index := range shown {
		if name, read := names[shown[index].ContainerID]; read {
			shown[index].Title, shown[index].TitleSpans = name.Title, name.Spans
		}
	}
	return shown, nil
}

// databaseSharedAloneProjection is a database shared alone as its sidebar
// row draws it: its first source's name and icon, and the person's favorite.
func databaseSharedAloneProjection(app core.App, principalID, containerID, pageID, workspaceID string) (databaseFavoriteProjection, error) {
	projection := databaseFavoriteProjection{ContainerID: containerID, PageID: pageID, WorkspaceID: workspaceID, SharedAlone: true}
	from := ""
	err := app.DB().NewQuery(`
		SELECT [[source]].[[title]], [[source]].[[icon]], [[source]].[[icon_type]], [[place]].[[source_container_id]]
		FROM {{leafen_database_container_sources}} [[place]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[place]].[[data_source_id]]
		WHERE [[place]].[[container_id]] = {:containerId}
		ORDER BY [[place]].[[position]], [[place]].[[data_source_id]] LIMIT 1
	`).Bind(dbx.Params{"containerId": containerID}).Row(&projection.Title, &projection.Icon, &projection.IconType, &from)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return projection, err
	}
	// A linked view of a database closed to them says nothing of it.
	if from != "" && !linkedSourceNamed(readerCloser(app, principalID), from) {
		projection.Title, projection.Icon, projection.IconType = "", "", ""
	}
	err = app.DB().NewQuery(`
		SELECT [[favorite]], [[revision]] FROM {{leafen_database_favorites}}
		WHERE [[container_id]] = {:containerId} AND [[principal_id]] = {:principalId}
	`).Bind(dbx.Params{"containerId": containerID, "principalId": principalID}).Row(&projection.Favorite, &projection.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return projection, err
}

// authorizeDatabaseHistoryContents authorizes reading a database's past on
// its page: the page's history readers (authorizePageHistoryContents), or
// someone who comments on or edits the database by its own shares, its "⋯"
// offering "버전 기록" to a guest given content edit or edit on a database
// alone and not to one given read.
func authorizeDatabaseHistoryContents(app core.App, principalID, pageID, containerID string) (pageAuthorization, error) {
	authorization, err := authorizePageHistoryContents(app, principalID, pageID)
	if err == nil || pageAccessHeld(err) != "" || !isPermissionDenied(err) && !errors.Is(err, errPageHistoryReadOnly) {
		return authorization, err
	}
	shared, sharedErr := authorizeInlineDatabase(app, principalID, pageID, containerID, pageAccessRoleView)
	if isPermissionDenied(sharedErr) {
		return pageAuthorization{}, err
	}
	if sharedErr != nil {
		return pageAuthorization{}, sharedErr
	}
	if shared.apartFromHold().AccessRole < pageAccessRoleComment {
		return pageAuthorization{}, errPageHistoryReadOnly
	}
	return shared, nil
}

// workspaceActivityDatabaseCache starts the page decisions an updates read
// keeps (workspaceActivityPage) for one database's own sources: someone its
// page is closed to who comments on or edits the database by its own shares
// reads its updates — its version history — its page standing for it in that
// read alone, which lists nothing but the database's own updates.
func workspaceActivityDatabaseCache(app core.App, principalID string, sources []string) (map[string]*pageAuthorization, error) {
	cache := map[string]*pageAuthorization{}
	for _, sourceID := range sources {
		database, err := dataSourceOwnDatabase(app, sourceID)
		if err != nil {
			return nil, err
		}
		if database.ContainerID == "" || cache[database.PageID] != nil {
			continue
		}
		authorization, err := authorizeInlineDatabase(app, principalID, database.PageID, database.ContainerID, pageAccessRoleComment)
		if isPermissionDenied(err) || err == nil && authorization.DatabaseOnly == "" {
			continue
		}
		if err != nil {
			return nil, err
		}
		cache[database.PageID] = &authorization
	}
	return cache, nil
}

// databaseReadAlone reports whether someone reads a database by its own
// shares, its name and place theirs to read though its page is closed.
func databaseReadAlone(app core.App, principalID, pageID, containerID string) bool {
	_, err := authorizeInlineDatabase(app, principalID, pageID, containerID, pageAccessRoleView)
	return err == nil
}

// databaseSharedWithPrincipals reports whether a database of a page in the
// workspace is shared on its own with any of the principals, its page still
// there to be read: such a share makes them the workspace's guest as a page
// shared with them does (databaseShareGuestWorkspacesSQL), whose updates of
// that database and notices are theirs to read.
func databaseSharedWithPrincipals(app core.App, principals pageSharePrincipals, workspaceID string) (bool, error) {
	params := dbx.Params{"workspaceId": workspaceID}
	var count int
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM (
			SELECT 1 FROM {{leafen_database_shares}} [[share]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[share]].[[page_id]]
			WHERE (` + principals.condition("[[share]]", "workspaceId", params) + `)
				AND [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[deletion_job_id]] = ''
			LIMIT 1
		)`).Bind(params).Row(&count)
	return count == 1, err
}

// authorizeImportedDatabaseAlone admits an import adding to a database of a
// page — a CSV merged into it, its rows added and a column's new property
// made, or a file taken in as its row — for someone the page refused who
// edits the database alone by its own shares, as its "⋯" offers "CSV와
// 병합" and "가져오기" to a guest given edit on a database alone. Someone
// given its content alone to edit
// isn't: a merge may make properties, its structure. Any other refusal, or a
// source that isn't one of the database's own on the page, stays as it was.
func authorizeImportedDatabaseAlone(
	app core.App, principalID, pageID, sourceID string, authorization pageAuthorization, err error,
) (pageAuthorization, error) {
	shared, sharedErr := authorizeSourceEditedAlone(app, principalID, pageID, sourceID, authorization, err)
	if sharedErr == nil && shared.ContentOnly {
		return pageAuthorization{}, err
	}
	return shared, sharedErr
}

// authorizeSourceEditedAlone admits someone a page refused who edits a data
// source's own database alone, by its own shares or its page's content edit,
// ContentOnly saying which of it. Any other refusal, or a source that isn't
// one of a database's own on the page, stays as it was.
func authorizeSourceEditedAlone(
	app core.App, principalID, pageID, sourceID string, authorization pageAuthorization, err error,
) (pageAuthorization, error) {
	if sourceID == "" || !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) {
		return authorization, err
	}
	database, lookupErr := dataSourceOwnDatabase(app, sourceID)
	if lookupErr != nil || database.ContainerID == "" || database.PageID != pageID {
		return pageAuthorization{}, cmp.Or(lookupErr, err)
	}
	shared, sharedErr := authorizeInlineDatabase(app, principalID, pageID, database.ContainerID, pageAccessRoleEdit)
	if isPermissionDenied(sharedErr) && pageAccessHeld(sharedErr) == "" {
		return pageAuthorization{}, err
	}
	return shared, sharedErr
}
