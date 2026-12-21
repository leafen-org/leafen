package app

import (
	"database/sql"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a guest invite link's routes say of a page or workspace they won't
// take (page_guest_links.go), by what the ID names for the person: told only
// "it isn't there, or you haven't full access", an administrator who made a
// database heard the page wasn't there (2026-11-29). A page they can open but
// haven't full access to says the access they have and the one a link needs;
// a database's data source, or a database inside a page, says the page to
// give instead, to someone who opens it; a workspace they are a guest in
// says only its members make links. What they can't open stays not found,
// as every page they can't reach is. A full-page database, its rows and a page holding a database are
// pages, which the link takes by their own IDs or the one in their address
// (native_api_body_id_aliases.go).

// pageGuestLinkPageRefusal is err, the page pageID refused for the person, as
// a guest invite link's route says it: needing says what needs full access
// to it, and instead what someone with full access can do.
func pageGuestLinkPageRefusal(app core.App, actorID, pageID, needing, instead string, err error) error {
	err = pageGuestLinkMissingIf(err, pageGuestLinkPageKind, pageID)
	var missing pageGuestLinkMissing
	if !errors.As(err, &missing) {
		return err
	}
	page, findErr := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(findErr, sql.ErrNoRows) {
		said, sayErr := pageGuestLinkDatabaseNamed(app, actorID, pageID)
		missing.said = said
		return refusedUnlessStorage(missing, sayErr)
	}
	if findErr != nil {
		return findErr
	}
	role, roleErr := pageAccessRoleOf(app, actorID, pageID)
	if roleErr != nil {
		return roleErr
	}
	if role == pageAccessRoleNone || role >= pageAccessRoleFullAccess {
		return missing
	}
	return pageGuestLinkRefused{kind: pageGuestLinkPageKind, id: pageID, cause: err, said: fmt.Sprintf(
		"You have %s access to page %s (%q), and %s needs full access to it: someone with full access can %s, or give you full access.",
		pageAccessRoleName(role), pageID, closedMentionsInTitle(pageTitleAsRead(app, actorID, page), accountLanguageEn), needing, instead)}
}

// pageGuestLinkDatabaseNamed says what to give for an ID that names a
// database's data source, or a database inside a page, rather than a page,
// to a person who opens the page it is on; "" otherwise.
func pageGuestLinkDatabaseNamed(app core.App, actorID, id string) (string, error) {
	holder := struct {
		PageID string `db:"page_id"`
		Kind   string `db:"kind"`
		Title  string `db:"title"`
		Source bool   `db:"source"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[named]].[[page_id]], [[page]].[[kind]], [[page]].[[title]], [[named]].[[source]] FROM (
			SELECT [[page_id]], 0 AS [[source]] FROM {{leafen_database_containers}} WHERE [[id]] = {:container}
			UNION ALL SELECT [[page_id]], 1 AS [[source]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source}
		) AS [[named]] JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[named]].[[page_id]]
		ORDER BY [[named]].[[source]] LIMIT 1`).Bind(dbx.Params{
		"container": nativeOwnID(app, notionObjectIdentityDatabase, nativeIDWithDashes(id)), "source": nativeDataSourceID(app, id),
	}).One(&holder)
	// dropped read: words only; unread, the refusal says the page isn't there
	if err != nil || holder.PageID == "" {
		return "", nil
	}
	holder.Title = closedMentionsInTitle(rowTitleAsRead(app, actorID, holder.PageID, holder.Title), accountLanguageEn)
	if role, err := pageAccessRoleOf(app, actorID, holder.PageID); err != nil || role == pageAccessRoleNone {
		return "", err
	}
	what := "a database"
	if holder.Source {
		what = "a database's data source"
	}
	if holder.Kind == pageKindDatabase {
		return fmt.Sprintf("%s is %s, not a page: a guest invite link takes the database's page, %s (%q).",
			id, what, holder.PageID, holder.Title), nil
	}
	return fmt.Sprintf("%s is %s inside page %s (%q), not a page: a guest invite link takes pages, and a guest of that page sees "+
		"the database with it.", id, what, holder.PageID, holder.Title), nil
}

// pageGuestLinkWorkspaceRefusal is err, the workspace refused for the person
// making a link: one they are a guest in says only its members make links.
func pageGuestLinkWorkspaceRefusal(app core.App, actorID, workspaceID string, err error) error {
	err = pageGuestLinkMissingIf(err, pageGuestLinkWorkspaceKind, workspaceID)
	if !errors.As(err, new(pageGuestLinkMissing)) {
		return err
	}
	guest, guestErr := hasBootstrapGuestShare(app, actorID, workspaceID)
	if guestErr != nil {
		return guestErr
	}
	if !guest {
		return err
	}
	return pageGuestLinkRefused{kind: pageGuestLinkWorkspaceKind, id: workspaceID, cause: err, said: fmt.Sprintf(
		"You're a guest in workspace %s: guest invite links are made by its members, who can make one for the pages you share.", workspaceID)}
}
