package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notion-update-page given a database's ID, which notion-create-database,
// notion-fetch and notion-search name a database by. A database on a page of
// its own is that page: its icon, cover, title, width, small text, font and
// verification are the page's, so the update is made there, as
// notion-move-pages and notion-duplicate-page take the same ID (mcp_moved_databases.go).
// Told "this account can't change it", an agent took the database it had just
// made for one it had no permission on (2026-12-22). A database in a page's
// content has no page of its own, and none has a body: the refusal says that,
// and what to write to instead. Only a database the connection reaches is
// said to be one; any other ID goes on, and is answered as a page that isn't
// there.

// mcpPageBodyCommands are the commands that write a page's body.
var mcpPageBodyCommands = map[string]bool{"replace_content": true, "insert_content": true, "update_content": true}

// mcpUpdatedPageID is the page an update's page_id names, by its own ID or
// by that of the database the page is.
func mcpUpdatedPageID(ctx context.Context, app core.App, input notionMCPUpdatePageInput) (string, error) {
	named := mcpLocalID(app, input.PageID)
	// dropped read: a page's ID stands as it is; unread, it is looked for as a database's next
	if _, err := app.FindRecordById(pagesCollection, named); err == nil {
		return named, nil
	}
	pageID, database, inline, err := mcpDatabaseOwnPage(app, named)
	if err != nil {
		return "", failedBecause(errMCPToolFailed, err)
	}
	if !database {
		return named, nil
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return "", err
	}
	if _, err := authorizePage(app, authority.PrincipalID, pageID, permissionWorkspaceRead); storageFailure(err) {
		return "", failedBecause(errMCPToolFailed, err)
	} else if err != nil {
		return named, nil
	}
	if !mcpAuthorityReachesPageID(app, authority, pageID) {
		return "", errMCPOutsideTokenPages
	}
	switch command := strings.TrimSpace(input.Command); {
	case mcpPageBodyCommands[command]:
		return "", mcpInvalid("that ID is a database's, and a database has no body of its own to write: its rows are pages with " +
			"bodies of their own — notion-create-pages with parent data_source_id adds one, and notion-update-page with a row's " +
			"page_id writes its body; notion-update-data-source changes the database's properties")
	case inline:
		return "", mcpInvalid("that ID is a database in a page's content, which has no page of its own: the page it is in (%s) takes the "+
			"icon, cover, width, small text, font and verification; notion-update-data-source changes the database's name and properties, "+
			"and its is_inline: false gives it a page of its own", pageID)
	case mcpNamesOtherThanTitle(input.Properties):
		return "", mcpInvalid("that ID is a database's, whose own page takes only title: a column's value is set on one of its rows, " +
			"with notion-update-page and the row's page_id; notion-update-data-source changes the columns themselves")
	}
	return pageID, nil
}

// mcpNamesOtherThanTitle says whether properties name anything but a page's
// title.
func mcpNamesOtherThanTitle(properties map[string]any) bool {
	for name := range properties {
		if name != "title" {
			return true
		}
	}
	return false
}
