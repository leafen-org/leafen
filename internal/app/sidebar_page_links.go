package app

import (
	"sort"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The sidebar lists a page's links to pages under it, each where it stands in
// the body among the sub-pages and databases: one in a toggle, one
// repeated, one to a
// sub-page of its own and one to a page in the trash each listed again, by the
// linked page's icon with the link's arrow. A link to a database is listed so
// too, by the database's icon, its views under it.

// bootstrapSidebarBodies lists what the pages this batch carries hold in
// their bodies that the sidebar lists under them: databases
// (bootstrapInlineDatabases) and links to pages.
func bootstrapSidebarBodies(app core.App, readerID string, pageIDs map[string]bool) ([]inlineDatabaseProjection, []sidebarPageLinkProjection, error) {
	databases, err := bootstrapInlineDatabases(app, readerID, pageIDs)
	if err != nil {
		return nil, nil, err
	}
	links, err := bootstrapPageLinks(app, readerID, pageIDs, databases)
	return databases, links, err
}

type sidebarLinkRow struct {
	BlockID     string `db:"block_id"`
	PageID      string `db:"page_id"`
	WorkspaceID string `db:"workspace_id"`
	TargetID    string `db:"target_id"`
	// DatabaseID is the database a link names (databaseContainerId) when it
	// names no page.
	DatabaseID string `db:"database_id"`
	// RowTarget is a database's page, which the page list doesn't hold.
	RowTarget bool `db:"row_target"`
}

// bootstrapPageLinks lists the pages' links to pages and databases, each in
// its place. A page's own list holds the pages it links to, so only a database
// page's link and a database's carry a name, read for the reader; one they
// can't open isn't listed. A wiki's link standing for its page's block is the
// page, listed as one.
func bootstrapPageLinks(app core.App, readerID string, pageIDs map[string]bool, databases []inlineDatabaseProjection) ([]sidebarPageLinkProjection, error) {
	ids := make([]any, 0, len(pageIDs))
	for id := range pageIDs {
		ids = append(ids, id)
	}
	target := `CASE WHEN json_valid([[block]].[[content]]) THEN COALESCE(NULLIF(json_extract([[block]].[[content]], '$.childPageId'), ''),
		json_extract([[block]].[[content]], '$.pageId'), '') ELSE '' END`
	database := `CASE WHEN json_valid([[block]].[[content]]) THEN COALESCE(json_extract([[block]].[[content]], '$.databaseContainerId'), '') ELSE '' END`
	rows := []sidebarLinkRow{}
	for start := 0; start < len(ids); start += 500 {
		window := ids[start:min(start+500, len(ids))]
		batch := []sidebarLinkRow{}
		if err := app.DB().NewQuery(`
			SELECT [[block]].[[id]] AS [[block_id]], [[block]].[[page_id]], [[block]].[[workspace_id]], ` + target + ` AS [[target_id]],
				` + database + ` AS [[database_id]], ([[target]].[[id]] IS NULL OR ([[target]].[[data_source_id]] != '' AND NOT EXISTS (SELECT 1 FROM {{leafen_data_sources}} [[wiki]]
					WHERE [[wiki]].[[id]] = [[target]].[[data_source_id]] AND [[wiki]].[[wiki]] = 1))) AS [[row_target]]
			FROM {{leafen_blocks}} [[block]] INDEXED BY [[idx_leafen_blocks_search_projection]]
			JOIN {{leafen_pages}} [[holder]] ON [[holder]].[[id]] = [[block]].[[page_id]] AND [[holder]].[[kind]] != 'database'
			LEFT JOIN {{leafen_pages}} [[target]] ON [[target]].[[id]] = ` + target + `
			WHERE [[block]].[[page_id]] IN (` + inlineDatabaseInList("page", window) + `) AND [[block]].[[type]] = 'link_to_page'
				AND ` + notWikiPageLinkSQL("[[block]]") + `
		`).Bind(inlineDatabaseInParams("page", window)).All(&batch); err != nil {
			return nil, err
		}
		rows = append(rows, batch...)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	held := map[string]map[string]bool{}
	for _, row := range rows {
		if held[row.PageID] == nil {
			held[row.PageID] = map[string]bool{}
		}
		held[row.PageID][row.BlockID] = true
	}
	marks := map[string]bool{}
	for _, database := range databases {
		marks[database.ContainerID] = true
	}
	places, err := sidebarBodyPlaces(app, held, marks)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rows, func(left, right int) bool {
		if rows[left].PageID != rows[right].PageID {
			return rows[left].PageID < rows[right].PageID
		}
		return places[rows[left].BlockID].order < places[rows[right].BlockID].order
	})
	read := map[string]*pageLinkTarget{}
	links := make([]sidebarPageLinkProjection, 0, len(rows))
	for _, row := range rows {
		place, placed := places[row.BlockID]
		if !placed || row.TargetID == "" && row.DatabaseID == "" {
			continue
		}
		link := sidebarPageLinkProjection{
			PageID: row.PageID, WorkspaceID: row.WorkspaceID, BlockID: row.BlockID, TargetPageID: row.TargetID,
			AfterPageID: place.afterPage, AfterContainerID: place.afterBlock,
		}
		if row.TargetID == "" || row.RowTarget {
			key := row.TargetID + "\x00" + row.DatabaseID
			named, ok := read[key]
			if !ok {
				current := pageAuthorization{Workspace: workspaceAuthorization{WorkspaceID: row.WorkspaceID}}
				var resolved pageLinkTarget
				var err error
				if row.TargetID != "" {
					resolved, err = resolvePageLinkPage(app, readerID, current, row.TargetID)
				} else {
					resolved, err = resolvePageLinkDatabase(app, readerID, current, row.DatabaseID)
				}
				if err != nil {
					return nil, err
				}
				named = &resolved
				read[key] = named
			}
			if !named.Available {
				continue
			}
			link.Title, link.Icon, link.IconType = named.Title, named.Icon, named.IconType
			if named.BlockID != "" {
				// A database: one a page link leads to (a full-page one turned
				// inline) too, by the page holding it.
				link.TargetPageID, link.DatabaseID, link.SourceTitles = named.PageID, named.BlockID, named.SourceTitles
			} else {
				link.Row, link.HasContent = true, named.HasContent
			}
		}
		links = append(links, link)
	}
	return links, nil
}
