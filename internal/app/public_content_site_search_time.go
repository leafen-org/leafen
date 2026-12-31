package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A site's search sorts its results by best match, or by when its pages were
// last edited or made, newest or oldest first, as the app's search does: the
// server sorts, and each window goes on where the one before ended. Sorted
// in the browser instead, the search read every window to its end before it
// could show the first rows in order, each window asking the index again.

// publicSiteSearchTimeOrders are the times a site search sorts by besides the
// best match: when each page was last edited or made, newest or oldest first,
// pages of one time by their IDs.
var publicSiteSearchTimeOrders = map[string]struct {
	column string
	newest bool
}{
	publicSiteSearchSortEditedNewest:  {"updated", true},
	publicSiteSearchSortEditedOldest:  {"updated", false},
	publicSiteSearchSortCreatedNewest: {"created", true},
	publicSiteSearchSortCreatedOldest: {"created", false},
}

// publicSiteSearchSortKnown is whether a site search's sort is one it sorts
// by: none, the best match, or a time.
func publicSiteSearchSortKnown(sort string) bool {
	_, byTime := publicSiteSearchTimeOrders[sort]
	return byTime || sort == "" || sort == publicSiteSearchSortBest
}

// storedPublicSiteSearchMember is a site's page a search sorted by time
// walks, and whether its title holds the query.
type storedPublicSiteSearchMember struct {
	storedPublicContentPage
	Titled bool `db:"titled"`
}

// loadPublicSiteSearchRowsByTime reads a window of a site search sorted by
// time after the cursor (the time, the page): the site's pages in that order
// whose titles hold the words, or whose bodies do, as a window by best match
// asks (publicSiteSearchBodies).
func loadPublicSiteSearchRowsByTime(
	app core.App, authorization publicVisibilityAuthorization, keptEdits map[string]publicRowEdits,
	query string, bodies *publicSiteSearchBodies, sort, cursor string,
) ([]storedPublicContentPage, error) {
	order := publicSiteSearchTimeOrders[sort]
	rows, limit := []storedPublicContentPage{}, maxPublicContentSearchResults+1
	_, from, _ := strings.Cut(cursor, "\x00")
	byBody := bodies.loose != "" && foldSearchText(query) != ""
	walk := publicSiteSearchBodyWalkFirst
	if byBody {
		first, err := bodies.firstWalk()
		if err != nil {
			return nil, err
		}
		walk, byBody = first, !bodies.none()
	}
	for ; ; walk = min(walk*2, publicSiteSearchBodyWalkMost) {
		window, err := loadPublicSiteSearchMembersByTime(app, authorization, keptEdits, query, order.column, order.newest, byBody, from, walk)
		if err != nil {
			return nil, err
		}
		unsure := []storedPublicContentPage{}
		for _, member := range window {
			if !member.Titled {
				unsure = append(unsure, member.storedPublicContentPage)
			}
		}
		held := map[string]bool{}
		if len(unsure) > 0 {
			if held, err = bodies.holding(unsure); err != nil {
				return nil, err
			}
		}
		for _, member := range window {
			if (member.Titled || held[member.ID]) && len(rows) < limit {
				rows = append(rows, member.storedPublicContentPage)
			}
		}
		if len(rows) >= limit || len(window) < walk {
			return rows, nil
		}
		_, from, _ = strings.Cut(window[len(window)-1].SortKey, "\x00")
	}
}

// loadPublicSiteSearchMembersByTime reads up to `limit` of a site search's
// pages after `from` (the time, the page) in the order of their `column`
// times: those whose titles hold the query, and, with `bodies`, the pages,
// not database items, whose titles don't.
func loadPublicSiteSearchMembersByTime(
	app core.App, authorization publicVisibilityAuthorization, keptEdits map[string]publicRowEdits,
	query, column string, newest, bodies bool, from string, limit int,
) ([]storedPublicSiteSearchMember, error) {
	time, page, _ := strings.Cut(from, "\x00")
	after, direction := ">", "ASC"
	if newest {
		after, direction = "<", "DESC"
	}
	params := dbx.Params{
		"authorityId": authorization.AuthorityID, "rootPageId": authorization.RootPageID, "rootContainerId": authorization.RootContainerID,
		"sourceRevision": authorization.SourceRevision, "workspaceId": authorization.WorkspaceID,
		"ownerId": authorization.Workspace.GetString("owner"), "query": foldSearchText(query), "bodies": bodies,
		"time": time, "page": page, "limit": limit,
	}
	at := `[[page]].[[` + column + `]]`
	if column == "updated" {
		at = publicSiteSearchEditedSQL(keptEdits, params)
	}
	window := []storedPublicSiteSearchMember{}
	err := app.DB().NewQuery(`
		SELECT ` + publicContentPageSummaryColumns + `,
			't' || char(0) || ` + at + ` || char(0) || [[member]].[[page_id]] AS [[sort_key]],
			instr(leafen_folded([[page]].[[title]]), {:query}) > 0 AS [[titled]]
		FROM {{leafen_public_share_graph_memberships}} [[member]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[member]].[[page_id]]
		WHERE [[member]].[[share_link_id]] = {:authorityId}
			AND [[member]].[[root_page_id]] = {:rootPageId}
			AND [[member]].[[source_revision]] = {:sourceRevision}
			AND [[member]].[[state]] = 'complete' AND ` + publicRootShownSQL("[[member]]") + `
			AND [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[owner]] = {:ownerId}
			AND [[page]].[[notion_import_staging]] = 0 AND [[page]].[[in_trash]] = 0
			AND (instr(leafen_folded([[page]].[[title]]), {:query}) > 0 OR {:bodies} AND [[page]].[[data_source_id]] = '')
			AND ({:time} = '' OR ` + at + ` ` + after + ` {:time}
				OR ` + at + ` = {:time} AND [[member]].[[page_id]] > {:page})
		ORDER BY ` + at + ` ` + direction + `, [[member]].[[page_id]] LIMIT {:limit}
	`).Bind(params).All(&window)
	return window, err
}
