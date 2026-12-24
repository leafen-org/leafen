package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database named where a tool takes pages and databases (notion-move-pages'
// page_or_database_ids): Notion's moves a database as it moves a page. In
// Leafen a database of its own is a page whose content is the database, and
// the ID an agent is given for it is the database's (its container's, the
// one its address and notion-create-database name) or a data source's
// (collection://…). A move took that ID for a page's, found none, and refused
// with "each page to move is one this account can read" (an agent's own
// database in a trial, 2026-11-29). The database's own page is what the
// screen's Move to moves, so the tool moves that page; a database inside a
// page's content is a block of that page, and the refusal says so.

// mcpDatabaseOwnPage is the page a database the agent names stands as: for a
// database of its own, that page (database true, inline false); for one in a
// page's content, the page it is in (inline true); database false for an ID
// that names no database.
func mcpDatabaseOwnPage(app core.App, id string) (pageID string, database, inline bool, err error) {
	containerID := mcpAddressUnwrapped(id)
	if sourceID, ok := strings.CutPrefix(containerID, mcpDataSourceURLPrefix); ok {
		if containerID, err = mcpOwningDatabaseContainer(app, sourceID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", false, false, err
		}
		if containerID == "" {
			return "", false, false, nil
		}
	} else if resolved, found := resolveMCPDatabaseID(app, containerID); found {
		// A database's ID in any form the database tools take.
		containerID = resolved
	}
	err = app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_containers}}
		WHERE [[id]] = {:id} LIMIT 1`).Bind(dbx.Params{"id": containerID}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) || pageID == "" {
		return "", false, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	return pageID, true, mcpFullPageDatabaseContainer(app, pageID) != containerID, nil
}

// mcpMoveTargetsAsPages names each database in a move by its own page, with
// the ID the agent named it by for each such page, and refuses one in a
// page's content, or one asked into a database. One the connection doesn't
// reach stays as written, answered as an ID that names nothing.
func mcpMoveTargetsAsPages(app core.App, authority mcpAuthority, ids, written []string, intoDataSource bool) ([]string, map[string]string, error) {
	pages, named := append([]string(nil), ids...), map[string]string{}
	for index, id := range ids {
		if strings.TrimSpace(id) == "" {
			continue
		}
		// A page's own ID stands as it is.
		// dropped read: an ID only; unread, it is looked for as a database's next
		if _, err := app.FindRecordById(pagesCollection, id); err == nil {
			continue
		}
		pageID, database, inline, err := mcpDatabaseOwnPage(app, id)
		if err != nil {
			return nil, nil, failedBecause(errMCPToolFailed, err)
		}
		switch {
		case !database || !mcpAuthorityReachesPageID(app, authority, pageID) || !mcpAccountOpens(app, authority, mcpPage(pageID)):
			continue
		case inline:
			return nil, nil, mcpInvalid("%s is a database in a page's content, not a page of its own: name the page it is in (%s)", written[index], pageID)
		case intoDataSource:
			return nil, nil, mcpInvalid("%s is a database: it moves under a page (new_parent page_id) or to the top of your private pages, not into a database", written[index])
		}
		pages[index], named[pageID] = pageID, written[index]
	}
	return pages, named, nil
}
