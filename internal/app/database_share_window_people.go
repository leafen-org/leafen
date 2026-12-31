package app

import (
	"context"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// populateDatabaseSharePermissions lists a window of a database's own shares
// as its share window's rows, the first made first, after the cursor, and
// gives the next cursor while more are left, so every share can be read,
// changed and taken away however many there are — but one its page's row says
// already (databaseShareCoveredSQL), and the reader's own where they have more
// by another way, which their own line says (viewerRole).
func populateDatabaseSharePermissions(
	ctx context.Context, app core.App, authorization pageAuthorization, containerID, permissionCursor string, state *publicMutationState,
) error {
	cursor, err := decodePublicMutationPermissionCursor(
		permissionCursor, authorization.Workspace.PrincipalID, state.WorkspaceID, state.PageID, containerID, state.Revision,
	)
	if err != nil {
		return err
	}
	pages, err := databaseWindowPages(app, authorization)
	if err != nil {
		return err
	}
	stored := []storedPublicMutationPermission{}
	if err := app.DB().NewQuery(`
		SELECT [[permission]].[[id]],[[permission]].[[principal_type]],[[permission]].[[principal_id]],
			` + publicMutationPrincipalColumnsSQL + `,
			[[permission]].[[role]],[[permission]].[[makes_pages]],[[permission]].[[created_at]], '' AS [[rule]], 0 AS [[rule_creator]],
			'' AS [[signup_seal]], '' AS [[invite_mail]]
		FROM {{leafen_database_shares}} [[permission]]
		` + publicMutationPrincipalJoinsSQL + `
		WHERE [[permission]].[[workspace_id]]={:workspaceId} AND [[permission]].[[page_id]]={:pageId}
			AND [[permission]].[[container_id]]={:containerId} AND NOT ` + databaseShareCoveredSQL("[[permission]]") + `
			AND ({:afterId}='' OR [[permission]].[[created_at]]>{:afterCreated}
				OR ([[permission]].[[created_at]]={:afterCreated} AND [[permission]].[[id]]>{:afterId}))
		ORDER BY [[permission]].[[created_at]],[[permission]].[[id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{
		"workspaceId": state.WorkspaceID, "pageId": state.PageID, "containerId": containerID, "pages": pages, "holderId": state.AccessOwner.PrincipalID,
		"afterCreated": cursor.CreatedAt, "afterId": cursor.ID, "limit": publicMutationPermissionWindow + 1,
	}).All(&stored); err != nil {
		return err
	}
	hasMore := len(stored) > publicMutationPermissionWindow
	if hasMore {
		stored = stored[:publicMutationPermissionWindow]
	}
	reader, manages := authorization.Workspace.PrincipalID, authorization.AccessRole >= pageAccessRoleFullAccess
	for _, permission := range stored {
		if permission.PrincipalUser == reader && shareRoleRank(databaseReaderRole(authorization)) > shareRoleRank(permission.Role) {
			continue
		}
		var other *publicMutationOtherAccess
		if permission.PrincipalUser != "" {
			if other, err = databaseShareOtherAccess(app, authorization, containerID, permission.PrincipalUser, permission.Role); err != nil {
				return err
			}
			// Who may change the share reads its role, and what they have in its menu; anyone else the one word they have.
			if !manages && other != nil && shareRoleRank(other.Role) > shareRoleRank(permission.Role) {
				permission.Role = other.Role
			}
		}
		state.Permissions = append(state.Permissions, publicMutationPermission{
			ID: permission.ID, PrincipalType: permission.PrincipalType,
			PrincipalID: permission.PrincipalID, PrincipalLabel: permission.PrincipalLabel,
			PrincipalEmail: permission.PrincipalEmail, PrincipalUserID: permission.PrincipalUser, Role: permission.Role, OtherAccess: other,
			CreatePages: permission.MakesPages && sharePageMakingRole(permission.Role), Guest: permission.Guest, Restricted: permission.Restricted,
		})
	}
	if !hasMore {
		return nil
	}
	last := stored[len(stored)-1]
	next, err := encodePublicMutationPermissionCursor(publicMutationPermissionCursor{
		Version: publicMutationPermissionCursorVersion, PrincipalID: authorization.Workspace.PrincipalID,
		WorkspaceID: state.WorkspaceID, PageID: state.PageID, DatabaseID: containerID, Revision: state.Revision,
		CreatedAt: last.CreatedAt, ID: last.ID,
	})
	if err != nil {
		return err
	}
	state.PermissionsNextCursor = &next
	return nil
}

// readDatabasePageSharePeople reads on, past the first windows its page's
// share window opens with, the page's own shares and everyone each row under
// them gives (a page above, its database, its teamspace), a window at a time,
// so the one row they make in its database's share window counts every one
// of them and names them as it opens. A reader who reads only their own line
// has nothing more.
func readDatabasePageSharePeople(ctx context.Context, app core.App, page pageAuthorization, holder *publicMutationState) error {
	for holder.PermissionsNextCursor != nil {
		next := publicMutationState{
			WorkspaceID: holder.WorkspaceID, PageID: holder.PageID, Revision: holder.Revision, AccessOwner: holder.AccessOwner,
		}
		if err := populatePublicMutationOwnPermissions(ctx, app, page, &next, shareWindowRead{Permission: *holder.PermissionsNextCursor}); err != nil {
			return err
		}
		holder.Permissions = append(holder.Permissions, next.Permissions...)
		holder.PermissionsNextCursor = next.PermissionsNextCursor
	}
	for index := range holder.InheritedGroups {
		group := &holder.InheritedGroups[index]
		if group.Count <= len(group.People) {
			continue
		}
		people, err := readAllInheritedSharePeople(ctx, app, page, group.PageID)
		if err != nil {
			return err
		}
		group.People = people
	}
	return nil
}

// readAllInheritedSharePeople is everyone one row of a page's share window
// gives it, read a window at a time as the row's own list reads on.
func readAllInheritedSharePeople(
	ctx context.Context, app core.App, authorization pageAuthorization, from string,
) ([]publicMutationInheritedPerson, error) {
	people := []publicMutationInheritedPerson{}
	afterAt, afterID := int64(0), ""
	for {
		window, err := inheritedSharePeopleWindow(ctx, app, authorization, from, afterAt, afterID)
		if err != nil {
			return nil, err
		}
		people = append(people, window.People...)
		if window.NextCursor == "" {
			return people, nil
		}
		at, id, ok := parseInheritedSharePeopleCursor(window.NextCursor)
		if !ok || (at == afterAt && id == afterID) {
			return nil, errPublicMutationCursor
		}
		afterAt, afterID = at, id
	}
}

// databasePageShareGroup is the row its page's people make in a database's
// share window: the page's own shares and those above it, under the page's
// title, at the widest of their roles, a private page's owner first — but for
// whoever has a line of their own there: who reads it, the workspace's owner
// holding a teamspace's page, and those a share of the database's own gives
// more (own).
func databasePageShareGroup(
	app core.App, page *core.Record, holder publicMutationState, readerID string, own map[string]bool,
) (publicMutationInheritedGroup, bool) {
	group := publicMutationInheritedGroup{PageID: page.Id, PageTitle: strings.TrimSpace(pageTitleAsRead(app, readerID, page)), People: []publicMutationInheritedPerson{}}
	seen := map[string]bool{readerID: true}
	add := func(person publicMutationInheritedPerson) {
		key := inheritedPersonKey(person.PrincipalType, person.PrincipalID, person.UserID)
		if own[key] || seen[key] || seen[person.PrincipalID] {
			return
		}
		seen[key] = true
		group.People = append(group.People, person)
		if shareRoleRank(person.Role) > shareRoleRank(group.Role) {
			group.Role = person.Role
		}
	}
	if owner := holder.AccessOwner; owner.PrivatePage && owner.PrincipalID != "" {
		add(publicMutationInheritedPerson{
			PrincipalType: publicMutationPrincipalUser, PrincipalID: owner.PrincipalID, UserID: owner.PrincipalID,
			Label: owner.Label, Email: owner.Email, Role: firstNonEmpty(owner.Role, publicMutationRoleFullAccess),
		})
	} else {
		seen[owner.PrincipalID] = true
	}
	for _, permission := range holder.Permissions {
		add(publicMutationInheritedPerson{
			PrincipalType: permission.PrincipalType, PrincipalID: permission.PrincipalID, UserID: permission.PrincipalUserID,
			Label: permission.PrincipalLabel, Email: permission.PrincipalEmail, Role: permission.Role,
			Guest: permission.Guest, Restricted: permission.Restricted,
		})
	}
	for _, above := range holder.InheritedGroups {
		for _, person := range above.People {
			person.FromTitle = firstNonEmpty(person.FromTitle, above.PageTitle)
			add(person)
		}
	}
	group.Count = len(group.People)
	return group, group.Count > 0
}

// readDatabasePageShareRow reads, for a database's share window, its page's
// sharing as the page's own window reads it and its page's people as the one
// row they make there, every one of them counted. The page's line saying it
// differs from its parent's is no part of the database's window and isn't
// read (withoutShareDiffers).
func readDatabasePageShareRow(
	ctx context.Context, app core.App, authorization pageAuthorization, containerID string,
) (pageAuthorization, publicMutationState, publicMutationInheritedGroup, bool, error) {
	page, err := authorizePage(app, authorization.Workspace.PrincipalID, authorization.Page.Id, permissionWorkspaceRead)
	if err != nil {
		return pageAuthorization{}, publicMutationState{}, publicMutationInheritedGroup{}, false, err
	}
	page.AccessRole = max(page.AccessRole, min(authorization.AccessRole, pageAccessRoleEdit))
	holder, err := readPublicMutationState(withoutShareDiffers(ctx), app, page, shareWindowRead{}, true, false)
	if err != nil {
		return pageAuthorization{}, publicMutationState{}, publicMutationInheritedGroup{}, false, err
	}
	if err := readDatabasePageSharePeople(ctx, app, page, &holder); err != nil {
		return pageAuthorization{}, publicMutationState{}, publicMutationInheritedGroup{}, false, err
	}
	own, err := databaseShareLines(ctx, app, authorization, containerID, holder.AccessOwner.PrincipalID)
	if err != nil {
		return pageAuthorization{}, publicMutationState{}, publicMutationInheritedGroup{}, false, err
	}
	group, grouped := databasePageShareGroup(app, page.Page, holder, authorization.Workspace.PrincipalID, own)
	return page, holder, group, grouped, nil
}

// readDatabasePageGroupPeople answers the row its page's people make in a
// database's share window as it opens: every one of them, who the row's
// first ones are followed by (GET /pages/{pageId}/inherited-shares?from=<the
// page>&database=<its ID>). Whoever the window shows no people to is answered
// as for a page's row.
func readDatabasePageGroupPeople(event *core.RequestEvent, userID, pageID, containerID string) error {
	if from := strings.TrimSpace(event.Request.URL.Query().Get("from")); from != pageID {
		return publicMutationRouteError(event, errPublicMutationInheritedFrom, "inherited-from")
	}
	app := withAccessMemo(event.App)
	authorization, err := authorizeInlineDatabase(app, userID, pageID, containerID, pageAccessRoleView)
	if err == nil && authorization.DatabaseOnly != "" {
		err = errPublicMutationNotFound
	}
	if err == nil && authorization.AccessRole < pageAccessRoleFullAccess {
		var seesPeople bool
		if seesPeople, _, err = publicMutationReaderSeesPeople(app, authorization); err == nil && !seesPeople {
			err = errPublicMutationNotFound
		}
	}
	if err != nil {
		return publicMutationRouteError(event, err, "inherited-authorization")
	}
	response := publicMutationInheritedPeopleResponse{People: []publicMutationInheritedPerson{}}
	if err := runReadSnapshot(event.Request.Context(), event.App, func(readApp core.App) error {
		_, _, group, grouped, err := readDatabasePageShareRow(event.Request.Context(), withAccessMemo(readApp), authorization, containerID)
		if grouped {
			response.People = group.People
		}
		return err
	}); err != nil {
		return publicMutationRouteError(event, err, "inherited-read")
	}
	return event.JSON(http.StatusOK, response)
}
