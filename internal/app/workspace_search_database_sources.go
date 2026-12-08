package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database with two or more sources is listed by search once for each
// source, as Notion's search lists it (seen 2026-11-11: "A 및 B / 🗄 A" and
// "A 및 B / 🗄 B", each source's own icon in place of the cylinder where it
// has one (seen 2026-11-15), the database's own name before the "/" once it
// has one, no "데이터베이스" after it) — one held in a page's body and a
// full-page one alike (seen 2026-12-08 in Chrome at 1440: an untitled
// full-page database of two "qzxalpha 및 qzxbeta / 🗄 qzxalpha" and "… /
// 🗄 qzxbeta", one named "qzxnamed / 🗄 qzxgamma"; its row opens it at that
// source's view). The result names its sources in order, each with the
// first view showing it there, which its row opens, and says whether the
// database has a name of its own; without one the reader's language lists
// its sources' names (untitledDatabaseSourcesName), one it shows from another
// database by its linked view's name, which the source says (Linked,
// database_source_titles.go). Only its own sources are listed by a row: one
// it shows from another database lists none, whether its reader may open that
// one or not, as Notion's (seen 2026-12-08 in two tabs: "qzxnamed" with a
// linked "w3498 plain rows" listed "qzxnamed / 🗄 qzxgamma" and "… / 🗄
// qzxdelta" for "qzxnamed", "qzx" and "plain rows" alike, to the owner of
// both).

// workspaceSearchDatabaseOf is the database a result lists apart: one held
// in a page's body, which opens alone as its own page, and a full-page one of
// several sources, whose own page holds it (PageID is the result's); none
// for any other page, a database's item or template, or a full-page
// database whose database is a view block.
func workspaceSearchDatabaseOf(
	app core.App, closer func() searchMentionCloser, row storedWorkspaceSearchResult, page pageResponse,
) (*workspaceSearchDatabaseResult, error) {
	if row.InlineDatabase {
		database := &workspaceSearchDatabaseResult{ContainerID: row.PageID, PageID: row.ParentID}
		if err := fillWorkspaceSearchDatabaseSources(app, closer, database); err != nil || len(database.Sources) == 0 {
			return database, err
		}
		names, err := inlineDatabaseNamesOfSeveral(app, closer, []string{database.ContainerID})
		database.Named = names[database.ContainerID].Title != ""
		return database, err
	}
	if page.Kind != pageKindDatabase || page.ViewBlock || row.RowContainerPageID != "" || row.Template {
		return nil, nil
	}
	containerID := ""
	if err := app.DB().NewQuery(`SELECT ` + fullPageDatabaseContainerSQL + ` FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:id}`).
		Bind(dbx.Params{"id": row.PageID}).Row(&containerID); err != nil || containerID == "" {
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return nil, err
	}
	return fullPageSearchDatabase(app, closer, row.PageID, containerID, page.Title != "")
}

// fullPageSearchDatabase is a full-page database's own database as search
// lists it, named by its page's title; none while it holds one source.
func fullPageSearchDatabase(app core.App, closer func() searchMentionCloser, pageID, containerID string, named bool) (*workspaceSearchDatabaseResult, error) {
	database := &workspaceSearchDatabaseResult{ContainerID: containerID, PageID: pageID, Named: named}
	if err := fillWorkspaceSearchDatabaseSources(app, closer, database); err != nil || len(database.Sources) == 0 {
		return nil, err
	}
	return database, nil
}

// visitedSearchDatabases are, of the pages a person visited, the full-page
// databases of several sources, each as search lists it: the search window's
// lead shows such a database by its sources' rows as its results do, as
// Notion's lead does (searchLead.ts). A database held in a page's body leads
// once its reader opened it alone, a visit of its own (database_visits.go),
// and not for its page's visit, as Notion's (seen 2026-12-08 in Chrome, two
// tabs).
func visitedSearchDatabases(app core.App, closer func() searchMentionCloser, pageIDs []string) (map[string]*workspaceSearchDatabaseResult, error) {
	databases := map[string]*workspaceSearchDatabaseResult{}
	if len(pageIDs) == 0 {
		return databases, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	found := []struct {
		ID        string `db:"id"`
		Title     string `db:"title"`
		Container string `db:"container"`
	}{}
	// A database whose database is a view block lists no sources, as its result doesn't.
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[title]], ` + fullPageDatabaseContainerSQL + ` AS [[container]]
		FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[page]].[[kind]] = {:kind}
			AND NOT ` + viewBlockDatabasePageSQL + `
	`).Bind(dbx.Params{"ids": string(encoded), "kind": pageKindDatabase}).All(&found); err != nil {
		return nil, err
	}
	for _, page := range found {
		if page.Container == "" {
			continue
		}
		database, err := fullPageSearchDatabase(app, closer, page.ID, page.Container, strings.TrimSpace(page.Title) != "")
		if err != nil {
			return nil, err
		}
		if database != nil {
			databases[page.ID] = database
		}
	}
	return databases, nil
}

// fillWorkspaceSearchDatabaseSources names the sources of a found database
// that holds several, as its reader reads their names.
func fillWorkspaceSearchDatabaseSources(app core.App, closer func() searchMentionCloser, database *workspaceSearchDatabaseResult) error {
	_, sources, err := pagePathContainer(app, database.ContainerID)
	if err != nil || len(sources) < 2 {
		return err
	}
	for _, source := range sources {
		row := workspaceSearchDatabaseSource{
			DataSourceID: source.ID, Title: source.name(closer).Title, Linked: source.Linked,
		}
		// One it shows from another database lists no row of its own (searchHitRows), and opens at no view of it.
		if !source.Linked {
			row.ViewID = pagePathView(app, database.ContainerID, source.ID)
		}
		// Its own icon after the "/", the cylinder where it has none (seen 2026-11-15).
		if source.Icon != "" && source.IconType != "" && source.IconType != graphDataSourceIconNone {
			row.Icon, row.IconType = source.Icon, source.IconType
		}
		database.Sources = append(database.Sources, row)
	}
	return nil
}

// searchSeveralSourceWords are the words of the sources' names a database of
// several sources is found by, each source's row being found by its own name;
// none for a database of one source, which its name finds.
func searchSeveralSourceWords(app core.App, containerID string) (string, error) {
	_, sources, err := pagePathContainer(app, containerID)
	if err != nil || len(sources) < 2 {
		return "", err
	}
	words := ""
	for _, source := range sources {
		words += " " + searchWordsOf(decodeStoredTextSpans(source.Spans), source.Title)
	}
	return words, nil
}

// searchUntitledDatabaseWords are the words an untitled full-page database
// is found by: its sources' names, as the one rule names it by them
// (databaseNameFrom) and as Notion's search finds it by them (seen
// 2026-11-18: an untitled full-page database of two sources found by
// either's name); none for one with a title or of one source, which its
// title names.
func searchUntitledDatabaseWords(app core.App, page *core.Record, title string) string {
	if strings.TrimSpace(title) != "" {
		return ""
	}
	containerID := ""
	// dropped read: search words only; unread, the database's sources' names aren't added
	if app.DB().NewQuery(`SELECT `+fullPageDatabaseContainerSQL+` FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:id}`).
		Bind(dbx.Params{"id": page.Id}).Row(&containerID) != nil || containerID == "" {
		return ""
	}
	names, err := databaseContainerNames(app, []string{containerID})
	// dropped read: search words only; unread, the database's sources' names aren't added
	if err != nil {
		return ""
	}
	words := []string{}
	for _, source := range names[containerID].Sources {
		words = append(words, searchWordsOf(source.Spans, source.Title))
	}
	return strings.Join(words, " ")
}

// searchNamedDatabaseSourceWords are the words a full-page database of
// several sources with a title is found by besides its title: its sources'
// names (searchSeveralSourceWords), each source's row being found by its own,
// as Notion's search finds "qzxnamed / 🗄 qzxdelta" by "qzxdelta" (seen
// 2026-12-08); none for an untitled one, which they name
// (searchUntitledDatabaseWords), or one of one source, which its title names.
func searchNamedDatabaseSourceWords(app core.App, page *core.Record, title string) string {
	if strings.TrimSpace(title) == "" {
		return ""
	}
	containerID := ""
	// dropped read: search words only; unread, the database's sources' names aren't added
	if app.DB().NewQuery(`SELECT `+fullPageDatabaseContainerSQL+` FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:id}`).
		Bind(dbx.Params{"id": page.Id}).Row(&containerID) != nil || containerID == "" {
		return ""
	}
	words, err := searchSeveralSourceWords(app, containerID)
	// dropped read: search words only; unread, the database's sources' names aren't added
	if err != nil {
		return ""
	}
	return words
}
