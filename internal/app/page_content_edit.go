package app

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A full-page database is shared as its page is, and its page's shares may
// give content edit, as a database's own may (database_share_access.go): its
// items made, changed and put in the trash with their values and pages, while
// its views, properties, name, icon, cover and description stay as they are.
//
// On the page itself the role stands between comment and edit
// (pageAccessRoleContentEdit): whoever has it does to the page what a
// commenter does, so every change of the page that asks for edit refuses
// them, and none has to know the role. A database standing on the page takes
// it as edit of its content (authorizeInlineDatabase,
// pageAuthorization.ContentOnly), which is where its items' changes are
// decided, and what is under a full-page database — its items' pages, and
// theirs — takes it as edit (roleGivenBelowSQL). Turned back into a page, a
// page keeps the shares it gave: a commenter's of it, and content edit of
// the database it holds as a block.

// pageShareRoleRankSQL ranks a stored role, an SQL expression, as
// pageAccessRole does.
func pageShareRoleRankSQL(role string) string {
	return `CASE ` + role + ` WHEN 'view' THEN 1 WHEN 'comment' THEN 2 WHEN 'content_edit' THEN 3
		WHEN 'edit' THEN 4 WHEN 'full_access' THEN 5 ELSE 0 END`
}

// roleGivenBelowSQL is what a role a page's sharing gives there, an SQL
// expression, gives on the pages under it, the page an SQL expression too.
func roleGivenBelowSQL(role, page string) string {
	return `CASE ` + role + ` WHEN 'content_edit' THEN
		CASE (SELECT [[sharing_page]].[[kind]] FROM {{leafen_pages}} [[sharing_page]] WHERE [[sharing_page]].[[id]] = ` + page + `)
			WHEN '` + pageKindDatabase + `' THEN 'edit' ELSE 'comment' END
		ELSE ` + role + ` END`
}

type contentEditBelowMemoKey struct{ pageID string }

// roleGivenBelow is roleGivenBelowSQL for a role read already.
func roleGivenBelow(app core.App, role pageAccessRole, pageID string) (pageAccessRole, error) {
	if role != pageAccessRoleContentEdit {
		return role, nil
	}
	return remembered(app, contentEditBelowMemoKey{pageID}, func() (pageAccessRole, error) {
		kind := ""
		err := app.DB().NewQuery(`SELECT [[kind]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": pageID}).Row(&kind)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return pageAccessRoleNone, err
		}
		if kind == pageKindDatabase {
			return pageAccessRoleEdit, nil
		}
		return pageAccessRoleComment, nil
	})
}

// errContentEditOffDatabase refuses content edit on a page that is no
// full-page database of its own.
var errContentEditOffDatabase = publicMutationRefused("role is content_edit only for a full-page database with items of its own: " +
	"give view, comment, edit or full_access")

// refuseOffDatabase refuses what a change of a page's share asks that only a
// full-page database's page gives: content edit, and page making for its
// readers (share_page_making.go).
func refuseOffDatabase(app core.App, page *core.Record, input publicMutationInput) error {
	if err := refuseContentEditOffDatabase(app, page, input.Role); err != nil {
		return err
	}
	return refusePageMakingOffDatabase(app, page, input)
}

// refuseContentEditOffDatabase refuses a role given on a page that the page
// can't give: content edit is a database's, a full-page one's here.
func refuseContentEditOffDatabase(app core.App, page *core.Record, role string) error {
	if role != publicMutationRoleContentEdit {
		return nil
	}
	gives, err := pageGivesContentEdit(app, page)
	if err == nil && !gives {
		err = errContentEditOffDatabase
	}
	return err
}

// pageGivesContentEdit is whether a page's shares may give content edit: a
// full-page database's with a database of its own on it, not one linked from
// elsewhere, whose items are shared where they are.
func pageGivesContentEdit(app core.App, page *core.Record) (bool, error) {
	if !isFullPageDatabase(page) {
		return false, nil
	}
	standing, err := databasesStandingOnPage(app, page.Id)
	return len(standing) > 0, err
}

// standingDatabaseSQL holds for a container bound as container that is a
// database of its own sources, not one linked from elsewhere, out of the
// trash.
const standingDatabaseSQL = `[[container]].[[kind]] = 'source'
	AND EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} [[member]]
		WHERE [[member]].[[container_id]] = [[container]].[[id]] AND [[member]].[[source_container_id]] = '')
	AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} [[trashed]] WHERE [[trashed]].[[container_id]] = [[container]].[[id]])`

// databasesStandingOnPage are the databases of a page with sources of their
// own.
func databasesStandingOnPage(app core.App, pageID string) ([]string, error) {
	standing := []string{}
	err := app.DB().NewQuery(`SELECT [[container]].[[id]] FROM {{leafen_database_containers}} [[container]]
		WHERE [[container]].[[page_id]] = {:page} AND ` + standingDatabaseSQL + ` ORDER BY [[container]].[[id]]`).
		Bind(dbx.Params{"page": pageID}).Column(&standing)
	return standing, err
}

// refuseDatabaseOffPage refuses a database that doesn't stand on the page.
func refuseDatabaseOffPage(app core.App, pageID, containerID string) error {
	standing, err := remembered(app, standingDatabasesMemoKey{pageID}, func() ([]string, error) {
		return databasesStandingOnPage(app, pageID)
	})
	if err == nil && !slices.Contains(standing, containerID) {
		err = permissionDenied()
	}
	return err
}

type standingDatabasesMemoKey struct{ pageID string }

// shareRoleHereRankSQL ranks what a share bound as share, on a page or one
// above it, gives on that page, an SQL expression.
func shareRoleHereRankSQL(share, page string) string {
	return `CASE WHEN ` + share + `.[[page_id]] = ` + page + ` THEN ` + pageShareRoleRankSQL(share+`.[[role]]`) + `
		ELSE ` + pageShareRoleRankSQL(roleGivenBelowSQL(share+`.[[role]]`, share+`.[[page_id]]`)) + ` END`
}
