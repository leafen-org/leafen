package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's share window says each person once, at what they have. Its page
// opens it too, so someone shared with on both had two lines, the database's
// saying less than they could do: shared to read the table, with full access
// to its page, they read "Can view" and changed and shared it all the same.
// As a page under a page (ownShareCoveredSQL), a share of the database's own
// no wider than its page gives the same one is listed in its page's row alone,
// and one that is wider has a line of its own and none in that row. The share
// stays, and has its line back once the page gives them less. A private page's
// owner is among its page's people there, where the reader is shown them, and
// has no line besides. What a line's menu heads with, and the reader's own
// line, is what they have by authorizeInlineDatabase, whatever gives it.

// databaseShareCoveredSQL is true when the database's own share bound as own
// gives no more than a share of its page, or of a page above that reaches it
// — the JSON list {:pages} —, gives the same one: to edit, where it lets
// them make pages in it besides, which only whoever edits does anyway. So is
// one with {:holderId}, who holds the page whole (publicMutationFullAccessHolder).
func databaseShareCoveredSQL(own string) string {
	return `(` + coveringPageShareSQL(own, `MAX(`+pageShareRankSQL(own)+`, `+own+`.[[makes_pages]] * `+pageShareRoleRankSQL("'edit'")+`)`) + `
		OR ` + own + `.[[principal_type]]='user' AND ` + own + `.[[principal_id]]={:holderId})`
}

// databaseWindowPages is the pages whose shares a database's window lists in
// its page's row, as databaseShareCoveredSQL reads them: its page and those
// above it, none for someone the page is closed to, who is shown no such row.
func databaseWindowPages(app core.App, authorization pageAuthorization) (string, error) {
	if authorization.DatabaseOnly != "" {
		return "[]", nil
	}
	ids, err := loadPageAccessAncestorIDs(app, authorization.Workspace.WorkspaceID, authorization.Page.Id)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(ids)
	return string(encoded), err
}

// databaseShareLines is whom the database's window gives a line of their own,
// by the keys its page's row knows people by (inheritedPersonKey).
func databaseShareLines(
	ctx context.Context, app core.App, authorization pageAuthorization, containerID, holderID string,
) (map[string]bool, error) {
	pages, err := databaseWindowPages(app, authorization)
	if err != nil {
		return nil, err
	}
	people := []struct {
		Type string `db:"principal_type"`
		ID   string `db:"principal_id"`
		User string `db:"principal_user"`
	}{}
	err = app.DB().NewQuery(`
		SELECT [[permission]].[[principal_type]],[[permission]].[[principal_id]],
			COALESCE([[user]].[[id]],[[invited]].[[id]],'') AS [[principal_user]]
		FROM {{leafen_database_shares}} [[permission]]
		` + publicMutationPrincipalJoinsSQL + `
		WHERE [[permission]].[[workspace_id]]={:workspaceId} AND [[permission]].[[page_id]]={:pageId}
			AND [[permission]].[[container_id]]={:containerId} AND NOT ` + databaseShareCoveredSQL("[[permission]]") + `
	`).WithContext(ctx).Bind(dbx.Params{
		"workspaceId": authorization.Workspace.WorkspaceID, "pageId": authorization.Page.Id, "containerId": containerID, "pages": pages,
		"holderId": holderID,
	}).All(&people)
	lines := make(map[string]bool, len(people))
	for _, person := range people {
		lines[inheritedPersonKey(person.Type, person.ID, person.User)] = true
	}
	return lines, err
}

// inheritedPersonKey is one of a window's people by who they are: the account
// a share names or its address opens to, else the share's own principal.
func inheritedPersonKey(principalType, principalID, userID string) string {
	if userID != "" {
		return userID
	}
	return principalType + "\x00" + principalID
}

// databaseShareOtherAccess is what someone has of the database besides a
// share of its own at ownRole: what its page gives them, or a group of theirs
// it is shared with, where that gives more. Nil for nothing.
func databaseShareOtherAccess(app core.App, authorization pageAuthorization, containerID, person, ownRole string) (*publicMutationOtherAccess, error) {
	reader, pageID := authorization.Workspace.PrincipalID, authorization.Page.Id
	page, err := pageAccessToRead(authorizePageAccessRole(app, person, pageID, pageAccessRoleView))
	if err != nil && !isPermissionDenied(err) {
		return nil, err
	}
	whole, err := authorizeInlineDatabase(app, person, pageID, containerID, pageAccessRoleView)
	if err != nil && !isPermissionDenied(err) {
		return nil, err
	}
	byPage, byAny := publicMutationRoleFor(page.apartFromHold().AccessRole), databaseReaderRole(whole)
	if shareRoleRank(byAny) > max(shareRoleRank(byPage), shareRoleRank(ownRole)) {
		names, err := databaseContainerNamesFor(app, readerCloser(app, reader), []string{containerID})
		return &publicMutationOtherAccess{Source: publicMutationOtherAccessPage, Label: names[containerID].Title, Role: byAny, Database: true}, err
	}
	if byPage == "" {
		return nil, nil
	}
	label := closedNameAbove
	if authorization.DatabaseOnly == "" {
		label = pageTitleAsRead(app, reader, authorization.Page)
	}
	return &publicMutationOtherAccess{Source: publicMutationOtherAccessPage, Label: label, Role: byPage}, nil
}

// databaseReaderRole is an authorization's role on a database as its share
// window names it: content edit apart from edit.
func databaseReaderRole(authorization pageAuthorization) string {
	if authorization.ContentOnly {
		return publicMutationRoleContentEdit
	}
	return publicMutationRoleFor(authorization.apartFromHold().AccessRole)
}
