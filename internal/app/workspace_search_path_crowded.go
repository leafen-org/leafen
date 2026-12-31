package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// More places than a search reads (workspaceSearchPathMatches) may be titled
// with a keyword, or stand under such titles. Those closed to its reader
// take no place of one they open: others' private pages titled with a common
// word took every place, and a page of the reader's own was found by no
// title above it, nor told so (2026-12-28). A search with fewer reads them
// all and asks nothing here.

// workspaceSearchPathWindows is how many windows of workspaceSearchPathMatches
// titles such a search looks through for a keyword.
const workspaceSearchPathWindows = 4

// titledPlaces is the places whose titles hold a keyword of the terms, each
// with those it holds, a bit each: up to workspaceSearchPathMatches of a term
// that hold places and that its reader may open. Of the others it read,
// hidden marks those no title is passed down from, which take no place.
func (tiers workspaceSearchTiers) titledPlaces(terms []string, hidden map[string]bool) (map[string]uint64, error) {
	titled, holds := map[string]uint64{}, map[int64]string{}
	for unit, term := range terms {
		match, first := workspaceSearchTitleMatch(term), []workspaceSearchTierRow{}
		if err := tiers.app.DB().NewQuery(`
			SELECT [[fts]].[[rowid]] AS [[row]], [[projection]].[[page_id]]
			FROM {{leafen_search_pages_fts}} [[fts]]
			CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
				ON [[projection]].[[fts_row]] = [[fts]].[[rowid]]
			WHERE {{leafen_search_pages_fts}} MATCH {:titled}
			ORDER BY [[fts]].[[rowid]] LIMIT {:bound}
		`).Bind(dbx.Params{
			"titled": workspaceSearchScopedMatch(tiers.workspaceID, match), "bound": workspaceSearchPathMatches,
		}).All(&first); err != nil {
			return nil, err
		}
		window := make([]int64, 0, len(first))
		for _, row := range first {
			titled[row.PageID] |= 1 << unit
			window = append(window, row.Row)
		}
		if len(first) < workspaceSearchPathMatches {
			continue
		}
		for kept, looked := 0, 1; ; looked++ {
			holders, err := tiers.placesHolding(window, holds)
			if err != nil {
				return nil, err
			}
			if err := tiers.tellClosed(holders, hidden); err != nil {
				return nil, err
			}
			for _, id := range holders {
				if !hidden[id] && kept < workspaceSearchPathMatches {
					titled[id] |= 1 << unit
					kept++
				}
			}
			if kept == workspaceSearchPathMatches || looked == workspaceSearchPathWindows {
				break
			}
			// The titles past the first, from the term's rows read whole, once.
			rows, err := tiers.rows.term(match)
			if err != nil {
				return nil, err
			}
			from := looked * workspaceSearchPathMatches
			if from >= len(rows) {
				break
			}
			window = rows[from:min(len(rows), from+workspaceSearchPathMatches)]
		}
		// Of the first read, those holding nothing pass their titles to none.
		for _, row := range first {
			if _, told := hidden[row.PageID]; !told {
				hidden[row.PageID] = true
			}
		}
	}
	return titled, nil
}

// placesHolding is, of the places of some of the index's rows, those holding
// others (pathsUnder), in the rows' order. holds keeps each row's place, ""
// for one holding none, so a word asked as its start and whole reads it once.
func (tiers workspaceSearchTiers) placesHolding(rows []int64, holds map[int64]string) ([]string, error) {
	asked := make([]int64, 0, len(rows))
	for _, row := range rows {
		if _, read := holds[row]; !read {
			holds[row] = ""
			asked = append(asked, row)
		}
	}
	if len(asked) > 0 {
		encoded, err := json.Marshal(asked)
		if err != nil {
			return nil, err
		}
		found := []workspaceSearchTierRow{}
		if err := tiers.app.DB().NewQuery(`
			SELECT [[projection]].[[fts_row]] AS [[row]], [[projection]].[[page_id]] FROM json_each({:rows}) [[matched]]
			CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
				ON [[projection]].[[fts_row]] = [[matched]].[[value]]
			WHERE EXISTS (SELECT 1 FROM {{leafen_pages}} [[child]]
					WHERE [[child]].[[workspace]] = {:workspaceId} AND [[child]].[[parent_id]] = [[projection]].[[page_id]])
				OR EXISTS (SELECT 1 FROM {{leafen_database_containers}} [[held]]
					WHERE [[held]].[[page_id]] = [[projection]].[[page_id]] AND [[held]].[[kind]] = 'source')
				OR EXISTS (SELECT 1 FROM {{leafen_database_containers}} [[itself]]
					WHERE [[itself]].[[id]] = [[projection]].[[page_id]] AND [[itself]].[[kind]] = 'source')
		`).Bind(dbx.Params{"rows": string(encoded), "workspaceId": tiers.workspaceID}).All(&found); err != nil {
			return nil, err
		}
		for _, place := range found {
			holds[place.Row] = place.PageID
		}
	}
	holding := make([]string, 0, len(rows))
	for _, row := range rows {
		if holds[row] != "" {
			holding = append(holding, holds[row])
		}
	}
	return holding, nil
}

// closedLeftOut marks hidden, of the titled places that hold others, those
// closed to the search's reader not told so yet, and says whether there are
// any.
func (tiers workspaceSearchTiers) closedLeftOut(hidden map[string]bool) (bool, error) {
	ids := []string{}
	for id, marked := range hidden {
		if !marked {
			ids = append(ids, id)
		}
	}
	if err := tiers.tellClosed(ids, hidden); err != nil {
		return false, err
	}
	return slices.ContainsFunc(ids, func(id string) bool { return hidden[id] }), nil
}

// tellClosed tells in hidden, of titled places holding others, whether each
// is closed to the search's reader, once each: the pages certainly closed
// (workspaceSearchHiddenReader.hiddenIn), those outside what an agent's token
// reaches, and, judged one by one, those that likely are — someone else's
// private page, or one of a teamspace that gives the reader nothing, with
// something shared on it or above it, and an item or a database read through
// a page of these. Any other is taken as open here, and judged as pages under
// it are listed (pathStandings).
func (tiers workspaceSearchTiers) tellClosed(placeIDs []string, hidden map[string]bool) error {
	told, reading := tiers.path.told, tiers.reading
	asked := make([]string, 0, len(placeIDs))
	for _, id := range placeIDs {
		if !told[id] {
			told[id], hidden[id] = true, hidden[id]
			asked = append(asked, id)
		}
	}
	if token := reading.reader.token; token != nil && token.PagesNarrowed {
		reached, err := mcpAuthorityReachedIDs(tiers.app, *token, asked)
		if err != nil {
			return err
		}
		asked = slices.DeleteFunc(asked, func(id string) bool {
			hidden[id] = hidden[id] || !reached[id]
			return !reached[id]
		})
	}
	if len(asked) == 0 {
		return nil
	}
	encoded, err := json.Marshal(asked)
	if err != nil {
		return err
	}
	// Each place with the page it is read through.
	places := []struct {
		ID           string `db:"id"`
		PageID       string `db:"page_id"`
		TeamspaceID  string `db:"teamspace_id"`
		PrivateOwner string `db:"private_owner_id"`
	}{}
	if err := tiers.app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[id]] AS [[page_id]], [[page]].[[teamspace_id]], [[page]].[[private_owner_id]] FROM json_each({:ids}) [[place]]
		CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[place]].[[value]] AND [[page]].[[data_source_id]] = ''
		UNION ALL
		SELECT [[row_page]].[[row_id]], [[holder]].[[id]], [[holder]].[[teamspace_id]], [[holder]].[[private_owner_id]] FROM json_each({:ids}) [[place]]
		CROSS JOIN {{leafen_database_row_pages}} [[row_page]] ON [[row_page]].[[row_id]] = [[place]].[[value]]
		CROSS JOIN {{leafen_pages}} [[holder]] ON [[holder]].[[id]] = ` + databaseReadPageSQL("[[row_page]].[[data_source_id]]", "[[row_page]].[[container_page_id]]") + `
		UNION ALL
		SELECT [[container]].[[id]], [[holder]].[[id]], [[holder]].[[teamspace_id]], [[holder]].[[private_owner_id]] FROM json_each({:ids}) [[place]]
		CROSS JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[place]].[[value]] AND [[container]].[[kind]] = 'source'
		CROSS JOIN {{leafen_pages}} [[holder]] ON [[holder]].[[id]] = [[container]].[[page_id]]
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&places); err != nil {
		return err
	}
	pageIDs, roles, shut := map[string]bool{}, map[string]pageAccessRole{}, map[string]bool{}
	for _, place := range places {
		pageIDs[place.PageID] = true
		if _, read := roles[place.TeamspaceID]; read || place.TeamspaceID == "" {
			continue
		}
		role, err := effectiveTeamspaceTopRole(tiers.app, reading.reader.principalID, tiers.workspaceID, place.TeamspaceID)
		if err != nil {
			return err
		}
		if roles[place.TeamspaceID] = role; role == pageAccessRoleNone {
			shut[place.TeamspaceID] = true
		}
	}
	closed, err := reading.closed.hiddenIn(tiers.app, slices.Sorted(maps.Keys(pageIDs)), shut)
	if err != nil {
		return err
	}
	judged := []string{}
	for _, place := range places {
		switch {
		case closed[place.PageID] && place.ID == place.PageID:
			hidden[place.ID] = true
		case closed[place.PageID] || shut[place.TeamspaceID] || place.TeamspaceID == "" && place.PrivateOwner != reading.reader.principalID:
			judged = append(judged, place.ID)
		}
	}
	if len(judged) == 0 {
		return nil
	}
	open, err := reading.reader.opensAbove(tiers.app, judged)
	for _, id := range judged {
		hidden[id] = hidden[id] || !open[id]
	}
	return err
}
