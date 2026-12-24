package app

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A linked database shown as a page of its own is a database, as the lists,
// search and fetch name it (mcpFullPageDatabaseContainer), and goes to the
// trash with its page by notion-delete-databases, the database it shows
// keeping its rows. notion-delete-pages still takes it as its page, as it
// did before it read as a database: it holds no rows of its own, so there is
// nothing more for the person to see first. A linked view in a page is no
// database of its own: it is taken off its page.

// mcpTrashLinkedViewPage is the page of the linked view on a page of its own
// that an ID or address names, by its page's or its database's; false for
// anything else.
func mcpTrashLinkedViewPage(app core.App, id string) (string, bool) {
	containerID, found := resolveMCPDatabaseID(app, id)
	if !found {
		return "", false
	}
	location, err := loadMCPDatabaseContainerLocationWith(app, containerID, true)
	// dropped read: reads an address only; unread, it is read as a database, as before
	if err != nil || location.Kind != databaseContainerKindLinked ||
		mcpFullPageDatabaseContainer(app, location.PageID) != containerID {
		return "", false
	}
	return location.PageID, true
}

// mcpTrashConfirmLines lists what a delete tool would move, for the person to
// see first: a database with its rows, a linked view with the database it
// shows keeping them.
func mcpTrashConfirmLines(app core.App, authority mcpAuthority, items []mcpTrashItem, kind string, databases bool) []string {
	lines := []string{}
	for _, item := range items {
		// An untitled page as fetch calls it, as its person reads it; the answer's title stays "", as Notion's.
		name := mcpNamedOrCalled(item.Title, func() string {
			page, _ := app.FindRecordById(pagesCollection, item.ID) // dropped read: the line's words only; unread, it is called untitled
			return mcpUntitledPageName(app, mcpReaderCloser(app, authority), authority.PrincipalID, page)
		})
		line := fmt.Sprintf("- %s: %q (id: %s)", kind, name, item.ID)
		switch {
		case databases && item.Database != nil && item.Database.Kind == databaseContainerKindLinked:
			line += ", a linked view on a page of its own: the database it shows keeps its rows"
		case databases:
			line += fmt.Sprintf(", %d row(s)", item.Rows)
		}
		lines = append(lines, line)
	}
	return lines
}
