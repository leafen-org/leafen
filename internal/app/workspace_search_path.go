package app

import (
	"encoding/json"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A page is found by its path too: the titles of the pages and databases
// above it hold keywords for it. Its path and its own words together hold every keyword — the
// row "W388 fd row Brindavo" of the database "W388 Zelquor fulldb" answers
// "zelquor brindavo" — or, for several keywords, its path holds some while
// its own words hold none ("W388 fd plain row"), found after the pages
// matching some by their own words — an inline database's rows by its name
// and a wiki's pages by the wiki's too.

// workspaceSearchPathUnits bounds the keywords a path is read for, one bit each.
const workspaceSearchPathUnits = 32

// workspaceSearchPathRead is what a search finds by its pages' paths, read
// once: the pages whose path and words hold every keyword — those whose
// titles hold some first ("W388 fd row Brindavo" before "W388 fd body
// row") — and those whose path holds
// some of them, each by page. Their paths are as the index has them, whoever
// asks: how each stands to the search's reader is asked of the pages about to
// be listed alone (workspace_search_path_reader.go), so a page whose path may
// come to hold only some of them to a reader is in both lists.
type workspaceSearchPathRead struct {
	read bool
	all  []workspaceSearchCandidate
	some []workspaceSearchCandidate
	// complete is the pages of all, listed those of both; unread are those the
	// index says hold some keywords in their own words, of which their reader
	// reads none.
	complete map[string]bool
	listed   map[string]bool
	unread   map[string]bool
	// titled and own are the keywords the titled pages' titles and the pages'
	// own words hold, from the places a place is reached from.
	titled map[string]uint64
	own    map[string]uint64
	from   map[string][]string
	// units is how they are held.
	units workspaceSearchPathUnitsRead
	// opened is what the titles judged for the reader hold, of those open to
	// them, by place.
	opened map[string]uint64
	judged map[string]bool
	// told is the titled places judged where there are more than are read
	// (workspace_search_path_crowded.go).
	told map[string]bool
}

// workspaceSearchPathUnitsRead is the keywords a path is read for as bits:
// all of them, the quoted phrases, and for a word before the last typed the
// unit past the others that holds it whole.
type workspaceSearchPathUnitsRead struct {
	every   uint64
	phrases uint64
	whole   map[int]int
}

// some is the units held as the pages matching some hold them, a word before
// the last typed by its whole unit.
func (units workspaceSearchPathUnitsRead) some(bits uint64) uint64 {
	for unit, at := range units.whole {
		bits = bits&^(1<<unit) | (bits>>at&1)<<unit
	}
	return bits & units.every
}

// of is the pages a path tier lists, in order.
func (path *workspaceSearchPathRead) of(tier int64) []workspaceSearchCandidate {
	if tier == workspaceSearchTierSomePath {
		return path.some
	}
	return path.all
}

// pathMatches reads, once, the pages found by their paths. A place is a page
// whose title holds a keyword, or one under it however deep: what it holds is
// under it too — its sub-pages, the databases in its body, its database's
// templates and items, an item's sub-pages — and passes on the keywords its
// path and title hold, an item those of its database's name besides. A page
// holding every keyword in its own words, as the search's reader reads them,
// isn't one: its words find it.
func (tiers workspaceSearchTiers) pathMatches() (*workspaceSearchPathRead, error) {
	path := tiers.path
	if path.read {
		return path, nil
	}
	defer tiers.rows.timed()()
	path.read, path.complete, path.listed, path.unread = true, map[string]bool{}, map[string]bool{}, map[string]bool{}
	path.opened, path.judged, path.told = map[string]uint64{}, map[string]bool{}, map[string]bool{}
	units := tiers.match.TitleTerms
	if len(units) == 0 || len(units) > workspaceSearchPathUnits || len(units) != len(tiers.match.LooseTerms) {
		return path, nil
	}
	// Among the pages matching some keywords a word before the last typed is
	// held whole (workspaceSearchKeywords.someWhole): its whole terms are read
	// too, each a unit past the others (wholeUnits, by its unit).
	titledTerms, ownTerms := append([]string{}, units...), append([]string{}, tiers.match.LooseTerms...)
	wholeUnits := map[int]int{}
	if len(tiers.match.SomeTitleTerms) == len(units) && len(tiers.match.SomeLooseTerms) == len(units) {
		for unit, term := range tiers.match.SomeTitleTerms {
			if term != units[unit] {
				wholeUnits[unit] = len(titledTerms)
				titledTerms, ownTerms = append(titledTerms, term), append(ownTerms, tiers.match.SomeLooseTerms[unit])
			}
		}
	}
	hidden := map[string]bool{}
	titled, err := tiers.titledPlaces(titledTerms, hidden)
	if err != nil {
		return nil, err
	}
	above, from, crowded, err := tiers.pathsUnder(titled, hidden)
	if err == nil && crowded {
		var closed bool
		if closed, err = tiers.closedLeftOut(hidden); err == nil && closed {
			above, from, _, err = tiers.pathsUnder(titled, hidden)
		}
	}
	if err != nil || len(above) == 0 {
		return path, err
	}
	candidates := make([]string, 0, len(above))
	for id := range above {
		candidates = append(candidates, id)
	}
	encoded, err := json.Marshal(candidates)
	if err != nil {
		return nil, err
	}
	places := []workspaceSearchTierRow{}
	if err := tiers.app.DB().NewQuery(`
		SELECT [[fts_row]] AS [[row]], [[page_id]] FROM {{leafen_search_pages}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"workspaceId": tiers.workspaceID, "ids": string(encoded)}).All(&places); err != nil {
		return nil, err
	}
	// Each keyword's rows are read once for the search
	// (workspace_search_row_sets.go), then kept to the places' rows: asked of
	// the places' rows one at a time, the index read a start of a word's
	// every match again for each, most of a time sort's seven seconds on a
	// NAS over five hundred places (2026-11-13).
	own := map[string]uint64{}
	for unit, term := range ownTerms {
		rows, err := tiers.rows.term(term)
		if err != nil {
			return nil, err
		}
		for _, place := range places {
			if workspaceSearchRowsHas(rows, place.Row) {
				own[place.PageID] |= 1 << unit
			}
		}
	}
	path.units = workspaceSearchPathUnitsRead{
		every: uint64(1)<<len(units) - 1, phrases: uint64(1)<<tiers.match.Phrases - 1, whole: wholeUnits,
	}
	path.titled, path.own, path.from = titled, own, from
	if err := tiers.ownAsRead(path); err != nil {
		return nil, err
	}
	every := path.units.every
	for _, place := range places {
		id := place.PageID
		if own[id]&every == every {
			continue
		}
		if (above[id]|own[id])&every == every {
			titledFirst := int64(1)
			if titled[id]&every != 0 {
				titledFirst = 0
			}
			path.all = append(path.all, workspaceSearchCandidate{PageID: id, Score: workspaceSearchTierPath, Row: titledFirst})
			path.complete[id], path.listed[id] = true, true
		}
		if tiers.bySomePath(above[id], own[id]) {
			path.some = append(path.some, workspaceSearchCandidate{PageID: id, Score: workspaceSearchTierSomePath})
			path.listed[id] = true
		}
	}
	for _, found := range [][]workspaceSearchCandidate{path.all, path.some} {
		sort.Slice(found, func(left, right int) bool { return workspaceSearchBefore(found[left], found[right], true) })
	}
	return path, nil
}

// pathsUnder is, for each place under the titled ones, the keywords the
// titles above it hold, read a level at a time; a place reached again by
// another way holds those of both. Each way down is read from the level's
// places one by one, each found by its key: kept as a list to look in, the
// level's two thousand places were sorted into one five times a level, a
// third of a search's reading of paths on a NAS (2026-11-13). from is the
// places each is reached from, every way kept: one may be closed to a reader
// where another is open. A title hidden names is passed on to none, nor is
// one certainly closed to the search's reader (titlesHidden). crowded is
// whether there were more places than are read
// (workspace_search_path_crowded.go).
func (tiers workspaceSearchTiers) pathsUnder(titled map[string]uint64, hidden map[string]bool) (
	above map[string]uint64, from map[string][]string, crowded bool, err error,
) {
	above, from = map[string]uint64{}, map[string][]string{}
	// What each place of a level passes on from above it, its title besides.
	passes := map[string]uint64{}
	for id := range titled {
		if !hidden[id] {
			passes[id] = 0
		}
	}
	for len(passes) > 0 {
		// In order, so the places past the bound left out are the same at
		// each call of a search.
		parents := make([]string, 0, len(passes))
		for id := range passes {
			parents = append(parents, id)
		}
		sort.Strings(parents)
		encoded, err := json.Marshal(parents)
		if err != nil {
			return nil, nil, false, err
		}
		held := []struct {
			ID       string `db:"id"`
			ParentID string `db:"parent_id"`
			// Opens is whether what it holds is under it: a page's, a
			// database's or an item's, not a template's.
			Opens bool `db:"opens"`
		}{}
		if err := tiers.app.DB().NewQuery(`
			SELECT [[page]].[[id]], [[page]].[[parent_id]], TRUE AS [[opens]]
			FROM json_each({:ids}) [[place]]
			CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[parent_id]] = [[place]].[[value]]
			UNION ALL
			SELECT [[container]].[[id]], [[container]].[[page_id]], TRUE FROM json_each({:ids}) [[place]]
			CROSS JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[page_id]] = [[place]].[[value]]
				AND [[container]].[[kind]] = 'source' AND [[container]].[[workspace_id]] = {:workspaceId}
			UNION ALL
			SELECT [[template]].[[id]], [[template]].[[page_id]], FALSE FROM json_each({:ids}) [[place]]
			CROSS JOIN {{leafen_pages}} [[placed]] ON [[placed]].[[id]] = [[place]].[[value]]
			CROSS JOIN {{leafen_database_templates}} [[template]] ON [[template]].[[workspace_id]] = {:workspaceId}
				AND [[template]].[[owner]] = [[placed]].[[owner]] AND [[template]].[[page_id]] = [[placed]].[[id]]
			UNION ALL
			SELECT [[row_page]].[[row_id]], [[row_page]].[[container_page_id]], TRUE FROM json_each({:ids}) [[place]]
			CROSS JOIN {{leafen_pages}} [[placed]] ON [[placed]].[[id]] = [[place]].[[value]]
			CROSS JOIN {{leafen_database_row_pages}} [[row_page]] ON [[row_page]].[[owner]] = [[placed]].[[owner]]
				AND [[row_page]].[[workspace_id]] = {:workspaceId} AND [[row_page]].[[container_page_id]] = [[placed]].[[id]]
				AND ` + databaseReadPageSQL("[[row_page]].[[data_source_id]]", "[[row_page]].[[container_page_id]]") + ` = [[placed]].[[id]]
			UNION ALL
			SELECT [[row_page]].[[row_id]], [[container]].[[id]], TRUE FROM json_each({:ids}) [[place]]
			CROSS JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[place]].[[value]]
				AND [[container]].[[kind]] = 'source'
			CROSS JOIN {{leafen_database_container_sources}} [[member]] ON [[member]].[[workspace_id]] = {:workspaceId}
				AND [[member]].[[container_id]] = [[container]].[[id]]
			CROSS JOIN {{leafen_database_row_pages}} [[row_page]] ON [[row_page]].[[owner]] = [[member]].[[owner]]
				AND [[row_page]].[[workspace_id]] = {:workspaceId} AND [[row_page]].[[container_page_id]] IN ([[container]].[[page_id]],
					(SELECT [[stand]].[[other]] FROM (` + heldDatabaseStandsSQL + `) [[stand]] WHERE [[stand]].[[source_id]] = [[member]].[[data_source_id]]))
				AND [[row_page]].[[data_source_id]] = [[member]].[[data_source_id]]
		`).Bind(dbx.Params{"workspaceId": tiers.workspaceID, "ids": string(encoded)}).All(&held); err != nil {
			return nil, nil, false, err
		}
		holding := make([]string, 0, len(held))
		for _, place := range held {
			holding = append(holding, place.ParentID)
		}
		if err := tiers.titlesHidden(titled, holding, hidden); err != nil {
			return nil, nil, false, err
		}
		next := map[string]uint64{}
		for _, place := range held {
			// An item is under its database's page and its database, whose
			// name its path names.
			reached := passes[place.ParentID]
			if !hidden[place.ParentID] {
				reached |= titled[place.ParentID]
			}
			before, seen := above[place.ID]
			if reached == 0 {
				continue
			}
			if !seen && len(above) >= workspaceSearchPathMatches {
				crowded = true
				continue
			}
			if !slices.Contains(from[place.ID], place.ParentID) {
				from[place.ID] = append(from[place.ID], place.ParentID)
			}
			if seen && before|reached == before {
				continue
			}
			above[place.ID] = before | reached
			if place.Opens {
				next[place.ID] = above[place.ID]
			}
		}
		passes = next
	}
	return above, from, crowded, nil
}
