package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A site search's window walks the site's pages in its order after the
// cursor: first those whose titles hold the query, then those whose bodies
// alone do (publicSiteSearchBodies) — the cursor's first letter says which.

// loadPublicContentSearchRows reads a window of a site search's pages after
// the cursor: by best match, those whose titles hold the words first, then
// those their bodies alone hold, each in the site's order, so a window read
// on goes on in the order the first began; sorted by time, in that order
// (loadPublicSiteSearchRowsByTime).
func loadPublicContentSearchRows(
	app core.App,
	authorization publicVisibilityAuthorization,
	keptEdits map[string]publicRowEdits,
	query, sort, cursor string,
) ([]storedPublicContentPage, error) {
	// A body holds the query's keywords as the app's search reads them; a query of no word, nothing.
	loose := strings.TrimSpace(workspaceSearchMatchFor(foldSearchText(query)).Loose)
	bodies := &publicSiteSearchBodies{app: app, authorization: authorization, loose: loose}
	if _, byTime := publicSiteSearchTimeOrders[sort]; byTime {
		return loadPublicSiteSearchRowsByTime(app, authorization, keptEdits, query, bodies, sort, cursor)
	}
	rows, limit := []storedPublicContentPage{}, maxPublicContentSearchResults+1
	stage, after, _ := strings.Cut(cursor, "\x00")
	for _, part := range []string{"0", "1"} {
		if part < stage || len(rows) >= limit || part == "1" && (loose == "" || foldSearchText(query) == "") {
			continue
		}
		from, walk := "", limit-len(rows)
		if part == stage {
			from = after
		}
		if part == "1" {
			first, err := bodies.firstWalk()
			if err != nil || bodies.none() {
				return rows, err
			}
			walk = first
		}
		for {
			window, err := loadPublicSiteSearchMembers(app, authorization, query, part, from, walk)
			if err != nil {
				return nil, err
			}
			if part == "0" {
				rows = append(rows, window...)
				break
			}
			held, err := bodies.holding(window)
			if err != nil {
				return nil, err
			}
			for _, row := range window {
				if held[row.ID] && len(rows) < limit {
					rows = append(rows, row)
				}
			}
			if len(rows) >= limit || len(window) < walk {
				break
			}
			_, from, _ = strings.Cut(window[len(window)-1].SortKey, "\x00")
			walk = min(walk*2, publicSiteSearchBodyWalkMost)
		}
	}
	return rows, nil
}

// loadPublicSiteSearchMembers reads up to `limit` of a site search's pages
// after `from` in the site's order: those whose titles hold the query
// (part "0"), or the pages, not database items, whose titles don't ("1").
func loadPublicSiteSearchMembers(
	app core.App,
	authorization publicVisibilityAuthorization,
	query, part, from string,
	limit int,
) ([]storedPublicContentPage, error) {
	window := []storedPublicContentPage{}
	err := app.DB().NewQuery(`
		SELECT ` + publicContentPageSummaryColumns + `,
			{:part} || char(0) || [[member]].[[position]] || char(0) || [[member]].[[page_id]] AS [[sort_key]]
		FROM {{leafen_public_share_graph_memberships}} [[member]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[member]].[[page_id]]
		WHERE [[member]].[[share_link_id]] = {:authorityId}
			AND [[member]].[[root_page_id]] = {:rootPageId}
			AND [[member]].[[source_revision]] = {:sourceRevision}
			AND [[member]].[[state]] = 'complete' AND ` + publicRootShownSQL("[[member]]") + `
			AND [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[owner]] = {:ownerId}
			AND [[page]].[[notion_import_staging]] = 0 AND [[page]].[[in_trash]] = 0
			AND (instr(leafen_folded([[page]].[[title]]), {:query}) > 0) = ({:part} = '0')
			AND ({:part} = '0' OR [[page]].[[data_source_id]] = '')
			AND ([[member]].[[position]] || char(0) || [[member]].[[page_id]]) > {:cursor}
		ORDER BY [[member]].[[position]], [[member]].[[page_id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"authorityId": authorization.AuthorityID, "rootPageId": authorization.RootPageID, "rootContainerId": authorization.RootContainerID,
		"sourceRevision": authorization.SourceRevision, "workspaceId": authorization.WorkspaceID,
		"ownerId": authorization.Workspace.GetString("owner"), "query": foldSearchText(query),
		"part": part, "cursor": from, "limit": limit,
	}).All(&window)
	return window, err
}
