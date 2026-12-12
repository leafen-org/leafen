package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// People's name is its page's title — its data source's, one value as any
// full-page database's of one source (full_page_database_name.go) — which
// the server gives it as "People" and its workspace's owner may change as
// any database's name: from its title on its screen, or through MCP or the
// API, the owner alone writing People's pages (people_database_access.go).
// Every place naming People names it so — its screen and its path, the
// library and favorites, a mention, search, an agent's fetch — and "People"
// while it has none: its record gives the workspace's owners edit and its
// members read, its title open to type on for its owner, "People" its
// placeholder. Before, People's screen, its path
// and the library said "People" whatever it was named, while search and an
// agent said the name it was given.

// peopleDatabaseName is the name a People database page shows.
func peopleDatabaseName(page *core.Record) string {
	if title := strings.TrimSpace(page.GetString("title")); title != "" {
		return title
	}
	return peopleDatabaseTitle
}

// peopleDatabaseNameOf is the name of a workspace's People, "People" while
// the server hasn't made it.
func peopleDatabaseNameOf(app core.App, workspaceID string) (string, error) {
	database, has, err := loadPeopleDatabase(app, workspaceID)
	if err != nil || !has {
		return peopleDatabaseTitle, err
	}
	page, err := app.FindRecordById(pagesCollection, database.PageID)
	if errors.Is(err, sql.ErrNoRows) {
		return peopleDatabaseTitle, nil
	}
	if err != nil {
		return peopleDatabaseTitle, err
	}
	return peopleDatabaseName(page), nil
}
