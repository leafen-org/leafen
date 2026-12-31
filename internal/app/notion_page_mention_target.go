package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page mention names a page or, as in Notion, a database row page. Both
// are read through this owner: a request's public ID resolves to the one it
// names, and every write and read authorizes the target again for the
// identity at hand.

type notionPageMentionTarget struct {
	InternalID string
	PublicID   string
	Title      string
	RowPage    bool
	// CellTitled is a database page's, whose title is its title cell's.
	CellTitled bool
}

// titleFor is the title a mention of the page says it by to who closer reads
// for: a database page's by its cell, and what in it is closed to them
// "Untitled".
func (target notionPageMentionTarget) titleFor(app core.App, closer func() searchMentionCloser) string {
	if target.CellTitled {
		return databaseRowPageTitleAsMentioned(app, closer, target.InternalID)
	}
	return mentionedNameFor(app, closer, "page", target.InternalID, target.InternalID, target.Title)
}

// principalMentionCloser is the mentions closed to someone who writes on a
// page of a workspace, allows narrowing the pages they reach
// (authorizePageMentionTarget).
func principalMentionCloser(app core.App, principalID, workspaceID string, allows func(pageAuthorization) bool) func() searchMentionCloser {
	closes := memoMentionCloser(func(pageID string) bool {
		_, allowed, err := authorizePageMentionTarget(app, principalID, "", workspaceID, pageID, allows)
		return err != nil || !allowed
	}, app)
	return func() searchMentionCloser { return closes }
}

// A request names a row page by its stored public ID, and a page made from a
// block by its own ID, which only the mention owner can resolve; until then
// the mention carries it behind this prefix, which no internal ID has.
const notionPageMentionRowPrefix = "notion-row-page:"

// resolveNotionPageMentionID turns a request's page mention ID, internal or
// a pending row public ID, into the internal page or row ID.
func resolveNotionPageMentionID(app core.App, pageID string) (string, bool) {
	publicID, pending := strings.CutPrefix(pageID, notionPageMentionRowPrefix)
	if !pending {
		return pageID, pageID != ""
	}
	identity, err := resolveNotionObjectIdentity(app, notionObjectIdentityRowPage, publicID)
	if err == nil {
		return identity.InternalID, true
	}
	// A page made from a block answers with its own ID.
	if pageID, err := resolveNotionPageRecordID(app, publicID); err == nil {
		return pageID, true
	}
	return "", false
}

// authorizeNotionPageMentionTarget finds the page or row page the identity
// may read in its workspace; `allowed` is false for anything else.
func authorizeNotionPageMentionTarget(
	app core.App,
	identity notionOAuthBearerIdentity,
	ownerID, workspaceID, internalID string,
) (notionPageMentionTarget, bool, error) {
	return authorizePageMentionTarget(app, identity.PrincipalID, ownerID, workspaceID, internalID,
		func(page pageAuthorization) bool { return identity.reachesNamed(app, page) })
}

// notionIdentityCloses is the mentions a Public API connection's reading
// leaves unnamed: a page, or a database through the page holding it, it
// can't reach. Its words read "Untitled", as Notion's API gives a mention of
// a page an integration has no access to (mcp_reader_mentions.go).
func notionIdentityCloses(app core.App, identity notionOAuthBearerIdentity) searchMentionCloser {
	return memoMentionCloser(func(pageID string) bool {
		_, allowed, err := authorizeNotionPageMentionTarget(app, identity, "", identity.WorkspaceID, pageID)
		return err != nil || !allowed
	}, app)
}

// notionDatabaseMentionPublicID is the ID a database mention names its
// database by to a connection: its public ID in the connection's workspace,
// or the ID written for one that isn't there or not in it.
func notionDatabaseMentionPublicID(app core.App, workspaceID, databaseID string) (string, error) {
	database, found, err := loadNotionMentionedDatabase(app, databaseID)
	if err != nil {
		return "", err
	}
	if !found || database.WorkspaceID != workspaceID {
		return databaseID, nil
	}
	return ensureNotionObjectIdentity(app, notionObjectIdentityDatabase, workspaceID, databaseID)
}

// notionMentionedDatabase is where a mentioned database stands: the owner
// and workspace it is in, the page holding it, and whether it is in the
// trash — itself, or as a source database whose block left its page, which
// the app's trash keeps and restores (deleted_databases.go) and Notion's
// keeps as a database in the trash (seen 2026-11-13: a database a page
// Markdown write deleted reads in_trash, its mentions by kind and name).
type notionMentionedDatabase struct {
	Owner       string `db:"owner"`
	WorkspaceID string `db:"workspace_id"`
	PageID      string `db:"page_id"`
	Trashed     bool   `db:"trashed"`
}

// loadNotionMentionedDatabase finds a source database by its own ID, in the
// trash or out of it; false for one neither holds, and for one deleted for
// good from the trash, in its 30 days (database_mention_held.go).
func loadNotionMentionedDatabase(app core.App, containerID string) (notionMentionedDatabase, bool, error) {
	found := []notionMentionedDatabase{}
	err := app.DB().NewQuery(`
		SELECT [[container]].[[owner]], [[container]].[[workspace_id]], [[container]].[[page_id]], EXISTS (
			SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]]
			WHERE [[trash]].[[container_id]] = [[container]].[[id]]
		) AS [[trashed]]
		FROM {{leafen_database_containers}} AS [[container]]
		WHERE [[container]].[[id]] = {:id} AND [[container]].[[kind]] = 'source'
			AND EXISTS (
				SELECT 1 FROM {{leafen_database_container_sources}} AS [[membership]]
				WHERE [[membership]].[[container_id]] = [[container]].[[id]]
			)
			AND NOT ` + databaseHeldSQL("[[container]].[[id]]") + `
		UNION ALL
		SELECT [[owner]], [[workspace_id]], [[page_id]], 1 AS [[trashed]]
		FROM {{leafen_deleted_databases}} WHERE [[block_id]] = {:id} AND NOT ` + deletionHeldSQL("{:id}") + `
		LIMIT 1
	`).Bind(dbx.Params{"id": containerID}).All(&found)
	if err != nil || len(found) == 0 {
		return notionMentionedDatabase{}, false, err
	}
	return found[0], true, nil
}

// authorizePageMentionTarget finds the page or row page the principal may
// read in the workspace (and content owner, when given); `allows` narrows
// the pages a scoped credential may reach.
func authorizePageMentionTarget(
	app core.App,
	principalID, ownerID, workspaceID, internalID string,
	allows func(pageAuthorization) bool,
) (notionPageMentionTarget, bool, error) {
	visible := func(page pageAuthorization) bool {
		return (ownerID == "" || page.Workspace.OwnerID == ownerID) && page.Workspace.WorkspaceID == workspaceID &&
			(allows == nil || allows(page))
	}
	page, err := authorizePage(app, principalID, internalID, permissionWorkspaceRead)
	if err == nil {
		if !visible(page) {
			return notionPageMentionTarget{}, false, nil
		}
		publicID, err := notionPagePublicID(app, internalID)
		if err != nil {
			return notionPageMentionTarget{}, false, nil
		}
		return notionPageMentionTarget{
			InternalID: internalID, PublicID: publicID, Title: strings.TrimSpace(page.Page.GetString("title")),
			CellTitled: page.Page.GetString("data_source_id") != "",
		}, true, nil
	}
	if !isPermissionDenied(err) {
		return notionPageMentionTarget{}, false, err
	}
	row, err := authorizeDatabaseRowPage(app, principalID, internalID, permissionWorkspaceRead)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return notionPageMentionTarget{}, false, nil
	}
	if err != nil {
		return notionPageMentionTarget{}, false, err
	}
	pending, err := notionDatabaseRowPageDeletionPending(app, row)
	if err != nil || pending {
		return notionPageMentionTarget{}, false, err
	}
	container, err := authorizePage(app, principalID, row.ContainerPageID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return notionPageMentionTarget{}, false, nil
	}
	if err != nil {
		return notionPageMentionTarget{}, false, err
	}
	if container.Page.GetBool("in_trash") || !visible(container) {
		return notionPageMentionTarget{}, false, nil
	}
	publicID, err := ensureNotionObjectIdentity(app, notionObjectIdentityRowPage, workspaceID, internalID)
	if err != nil {
		return notionPageMentionTarget{}, false, err
	}
	return notionPageMentionTarget{
		InternalID: internalID, PublicID: publicID, CellTitled: true, RowPage: true,
	}, true, nil
}

// pageMentionTargetNow is the title now of a page or database page, by its
// ID, and the workspace it is in; false for one nothing answers to. It reads
// for whom the mention's reader or writer was already checked.
func pageMentionTargetNow(app core.App, pageID string) (string, string, bool) {
	stored := struct {
		Workspace    string `db:"workspace"`
		Title        string `db:"title"`
		DataSourceID string `db:"data_source_id"`
	}{}
	// dropped read: names only; unread, the mention keeps its written words
	if pageID == "" || app.DB().NewQuery(`
		SELECT [[workspace]], [[title]], [[data_source_id]] FROM {{leafen_pages}} WHERE [[id]] = {:id}
	`).Bind(dbx.Params{"id": pageID}).One(&stored) != nil {
		return "", "", false
	}
	if stored.DataSourceID != "" {
		return databaseRowPageTitle(app, pageID), stored.Workspace, true
	}
	return strings.TrimSpace(stored.Title), stored.Workspace, true
}

// databaseRowPageTitleAsMentioned is a row page's title as a mention of it
// reads for its reader: a page or database mentioned in that title by "@"
// and its name now, as Notion's Markdown reads it (seen 2026-11-10: "See
// @Target renamed row"), and one closed to the reader "Untitled"; a reading
// for no one (closer nil) opens every one.
func databaseRowPageTitleAsMentioned(app core.App, closer func() searchMentionCloser, rowID string) string {
	spans, mentions := rowTitleSpans(app, rowID)
	if !mentions {
		return databaseRowPageTitle(app, rowID)
	}
	var title strings.Builder
	for _, span := range spans {
		if span.Mention != "page" && span.Mention != "database" {
			title.WriteString(span.Text)
			continue
		}
		// A reading for no one (a server administrator's) opens every one.
		reach := mentionOpens
		if closer != nil {
			if reach = spanMentionReach(closer(), span); !reach.opens() {
				title.WriteString("@" + notionUnresolvedMentionTitle)
				continue
			}
		}
		name := ""
		if span.Mention == "database" {
			name, _, _ = databaseContainerTitle(app, span.DatabaseID) // dropped read: words only; unread, as one with no name
		} else {
			name, _, _ = pageMentionTargetNow(app, span.PageID)
		}
		if name == "" {
			name = strings.TrimPrefix(strings.TrimSpace(span.Text), "@")
		}
		title.WriteString("@" + reach.said(name, false))
	}
	return strings.TrimSpace(title.String())
}

// databaseRowPageTitle is the plain text of a row's title cell. A database's
// template is a page of its database with no row (database_template_pages_schema.go),
// its title the template's page record's, which follows the template: it
// reads that, as Notion's mention and API name a template by its title (seen
// 2026-11-23: a page's mention of a template read "w2397 템플릿" in Notion's
// screen and in its API's plain_text, where Leafen's read empty).
func databaseRowPageTitle(app core.App, rowID string) string {
	raw := ""
	err := app.DB().NewQuery(`
		SELECT [[value]] FROM {{leafen_database_row_values}}
		WHERE [[row_id]] = {:rowId} AND [[type]] = 'title' LIMIT 1
	`).Bind(dbx.Params{"rowId": rowID}).Row(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		title := ""
		// dropped read: as any read of the title below, unread reads untitled.
		_, _ = queryRow(app.DB().NewQuery(`
			SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = {:rowId} AND [[database_template]]
		`).Bind(dbx.Params{"rowId": rowID}), &title)
		return strings.TrimSpace(title)
	}
	if err != nil {
		return ""
	}
	return databaseRowTitleText(raw)
}

// databaseRowPageTitles are database items' pages' titles, as
// databaseRowPageTitle reads each, for many at once: a paste naming someone
// in a thousand rows titles each notice.
func databaseRowPageTitles(app core.App, rowIDs []string) map[string]string {
	titles := make(map[string]string, len(rowIDs))
	stored := []struct {
		RowID string `db:"row_id"`
		Value string `db:"value"`
	}{}
	if encoded, err := json.Marshal(rowIDs); err == nil && len(rowIDs) > 0 {
		// dropped read: words only; a row unread is read on its own below.
		_ = app.DB().NewQuery(`
			SELECT [[row_id]], [[value]] FROM {{leafen_database_row_values}}
			WHERE [[row_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[type]] = 'title'
			ORDER BY [[row_id]], [[property_id]]
		`).Bind(dbx.Params{"ids": string(encoded)}).All(&stored)
	}
	for _, value := range stored {
		if _, known := titles[value.RowID]; !known {
			titles[value.RowID] = databaseRowTitleText(value.Value)
		}
	}
	for _, rowID := range rowIDs {
		if _, known := titles[rowID]; !known {
			titles[rowID] = databaseRowPageTitle(app, rowID)
		}
	}
	return titles
}

// databaseRowTitleText is the plain text of a stored title value: text, or
// its spans' text.
func databaseRowTitleText(raw string) string {
	var text string
	if json.Unmarshal([]byte(raw), &text) == nil {
		return strings.TrimSpace(text)
	}
	spans := []graphTextSpan{}
	if json.Unmarshal([]byte(raw), &spans) != nil {
		return ""
	}
	var title strings.Builder
	for _, span := range spans {
		title.WriteString(span.Text)
	}
	return strings.TrimSpace(title.String())
}
