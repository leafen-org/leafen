package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
)

// The matches a time sort's walk doesn't read — the workspace's database
// items, databases and templates, and its pages whose time isn't as the walk
// reads it — are ranked whole (workspaceSearchTimeWalk.others). Of many
// matches, each was asked whether it is an entry, three questions a match,
// and each of the workspace's pages whose time is otherwise whether it is a
// match, by a list of every match made for the question: on two words most
// pages hold, a quarter of a search on a small server at thirty thousand
// pages (2026-12-13). So, of many matches, the workspace's entries are read
// themselves when they are fewer, and the pages whose time is otherwise are
// kept to the matches as they are read.

// others reads the matches of the rows it reads that a search may show and
// the walk doesn't — the workspace's entries, and its pages whose time isn't
// as the walk reads it — each once, with its title's score
// (workspaceSearchTitleScore), or the tier past the words that lists it
// (workspaceSearchTimeBeyond.listedAs). Any other match not walked is no page
// of the workspace that a search shows: in the trash, of a data source, or
// another workspace's. Walking none, it reads every match.
func (walk workspaceSearchTimeWalk) others() ([]workspaceSearchCandidate, error) {
	rows, err := walk.otherRows()
	if err != nil {
		return nil, err
	}
	// A page has one row in the index; were one settled twice, its best stays.
	best := make(map[string]int, len(rows))
	candidates := make([]workspaceSearchCandidate, 0, len(rows))
	for _, row := range rows {
		tier, found := walk.beyond.listedAs(row.Row, row.PageID, row.Title)
		if !found {
			continue
		}
		score := workspaceSearchTitleScore(row.Title, walk.query, walk.keywords, walk.titleOnly)
		if tier >= 0 {
			score = tier
		}
		if at, seen := best[row.PageID]; seen {
			candidates[at].Score = min(candidates[at].Score, score)
			continue
		}
		best[row.PageID] = len(candidates)
		candidates = append(candidates, workspaceSearchCandidate{PageID: row.PageID, Score: score})
	}
	return candidates, nil
}

// otherRows reads the index rows others ranks, with their pages and titles.
func (walk workspaceSearchTimeWalk) otherRows() ([]workspaceSearchTierRow, error) {
	matched := `SELECT [[projection]].[[fts_row]] AS [[row]], [[projection]].[[page_id]], [[projection]].[[title_folded]] AS [[title]]
		FROM json_each({:rows}) [[matched]]
		CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
			ON [[projection]].[[fts_row]] = [[matched]].[[value]]`
	params := dbx.Params{"rows": walk.rows, "workspaceId": walk.workspaceID}
	rows := []workspaceSearchTierRow{}
	if walk.none {
		err := walk.app.DB().NewQuery(matched).Bind(params).All(&rows)
		return rows, err
	}
	untimedWhere := `[[page]].[[workspace]] = {:workspaceId} AND NOT ` + walk.timedSQL("[[page]]") + `
		AND [[page]].[[in_trash]] = 0 AND [[page]].[[data_source_id]] = ''`
	if !walk.many {
		// Few matches, each by its ID.
		err := walk.app.DB().NewQuery(matched + ` WHERE ` + workspaceSearchTimeEntriesSQL(`[[projection]].[[page_id]]`) + `
			UNION ALL
			SELECT [[projection]].[[fts_row]], [[projection]].[[page_id]], [[projection]].[[title_folded]]
			FROM json_each({:rows}) [[matched]]
			CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
				ON [[projection]].[[fts_row]] = [[matched]].[[value]]
			CROSS JOIN {{leafen_pages}} [[page]] INDEXED BY [[idx_leafen_pages_workspace_id]] ON [[page]].[[id]] = [[projection]].[[page_id]]
			WHERE ` + untimedWhere).Bind(params).All(&rows)
		return rows, err
	}
	// The entries: of fewer than the matches, those of the workspace, kept
	// to the matches; else each match asked.
	var entries int
	if err := walk.app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM (SELECT 1 FROM {{leafen_database_row_pages}} WHERE [[workspace_id]] = {:workspaceId} LIMIT {:bound}))
		+ (SELECT COUNT(*) FROM (SELECT 1 FROM {{leafen_database_containers}} WHERE [[workspace_id]] = {:workspaceId} AND [[kind]] = 'source' LIMIT {:bound}))
		+ (SELECT COUNT(*) FROM (SELECT 1 FROM {{leafen_database_templates}} WHERE [[workspace_id]] = {:workspaceId} LIMIT {:bound}))
	`).Bind(dbx.Params{"workspaceId": walk.workspaceID, "bound": len(walk.set)}).Row(&entries); err != nil {
		return nil, err
	}
	if entries >= len(walk.set) {
		if err := walk.app.DB().NewQuery(matched + ` WHERE ` + workspaceSearchTimeEntriesSQL(`[[projection]].[[page_id]]`)).Bind(params).All(&rows); err != nil {
			return nil, err
		}
	} else {
		held := []workspaceSearchTierRow{}
		if err := walk.app.DB().NewQuery(`
			SELECT [[projection]].[[fts_row]] AS [[row]], [[projection]].[[page_id]], [[projection]].[[title_folded]] AS [[title]]
			FROM (
				SELECT [[row_id]] AS [[id]] FROM {{leafen_database_row_pages}} WHERE [[workspace_id]] = {:workspaceId}
				UNION SELECT [[id]] FROM {{leafen_database_containers}} WHERE [[workspace_id]] = {:workspaceId} AND [[kind]] = 'source'
				UNION SELECT [[id]] FROM {{leafen_database_templates}} WHERE [[workspace_id]] = {:workspaceId}
			) [[entry]]
			CROSS JOIN {{leafen_search_pages}} [[projection]] ON [[projection]].[[page_id]] = [[entry]].[[id]]
		`).Bind(params).All(&held); err != nil {
			return nil, err
		}
		for _, row := range held {
			if workspaceSearchRowsHas(walk.set, row.Row) {
				rows = append(rows, row)
			}
		}
	}
	// The pages whose time is otherwise, few, by looking through the index
	// of the times, kept to the matches.
	untimed := []workspaceSearchTierRow{}
	if err := walk.app.DB().NewQuery(`
		SELECT [[projection]].[[fts_row]] AS [[row]], [[projection]].[[page_id]], [[projection]].[[title_folded]] AS [[title]]
		FROM {{leafen_pages}} [[page]] INDEXED BY [[` + walk.index + `]]
		CROSS JOIN {{leafen_search_pages}} [[projection]] ON [[projection]].[[page_id]] = [[page]].[[id]]
		WHERE ` + untimedWhere).Bind(params).All(&untimed); err != nil {
		return nil, err
	}
	for _, row := range untimed {
		if workspaceSearchRowsHas(walk.set, row.Row) {
			rows = append(rows, row)
		}
	}
	return rows, nil
}
