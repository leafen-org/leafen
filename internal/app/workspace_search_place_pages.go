package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A search kept to chosen pages or teamspaces asked of its matches whether
// each is inside them, by the pages above it: a time sort of the pages it
// walked in their times' order, in the walk's own query
// (workspace_search_time_narrow.go), one ranked by title of all its matches
// (workspace_search_narrowed.go). A common word kept to thirty pages asked so
// of most of the workspace's pages, two to four seconds and two calls by
// time, one and a half seconds by title, on a small server at thirty thousand
// pages (2026-12-14). Where the place is small, its pages are read from it
// instead — the chosen pages and the plain pages under them, or the plain
// pages in the chosen teamspaces and under them, a level at a time by the
// index of the pages' parents — and the search asks only the matches among
// them; the filter's own rule still decides each.
//
// A plain page is placed by its parent (pageAncestryParentSQL), so those
// levels hold every page inside such a place while no database stands in
// it: a database's pages are placed through the page holding its data
// source, and a database in a page's body is found by that page. A place
// holding one, a chosen page that isn't a plain page of the workspace, or a
// place of more than workspaceSearchPlacePagesMost pages is asked as before.

// workspaceSearchPlacePagesMost is the most pages a place is read from.
const workspaceSearchPlacePagesMost = workspaceSearchTimeWalkFrom

// workspaceSearchPlacePage is a page read of a place: its ID, and its data
// source for a database's page.
type workspaceSearchPlacePage struct {
	ID           string `db:"id"`
	DataSourceID string `db:"data_source_id"`
}

// workspaceSearchPlacePages is the pages of a workspace that a filter's
// chosen pages, or else its teamspaces, may keep, read from the place, and
// whether it was read so (above): none when it keeps to neither.
func workspaceSearchPlacePages(app core.App, workspaceID string, filter workspaceSearchFilter) ([]string, bool, error) {
	if len(filter.In) == 0 && len(filter.Teamspaces) == 0 {
		return nil, false, nil
	}
	// The chosen pages themselves, each a page of the workspace, or else the
	// pages in the chosen teamspaces.
	chosen, condition := filter.Teamspaces, `[[teamspace_id]] IN (SELECT [[value]] FROM json_each({:ids}))`
	if len(filter.In) > 0 {
		chosen, condition = slices.Compact(slices.Sorted(slices.Values(filter.In))), `[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`
	}
	level, whole, err := readWorkspaceSearchPlaceLevel(app, workspaceID, condition, chosen, workspaceSearchPlacePagesMost)
	if err != nil || !whole || len(filter.In) > 0 && len(level) != len(chosen) {
		return nil, false, err
	}
	read := map[string]bool{}
	pages := []string{}
	for len(level) > 0 {
		ids := make([]string, 0, len(level))
		for _, page := range level {
			if page.DataSourceID != "" {
				return nil, false, nil
			}
			if !read[page.ID] {
				read[page.ID] = true
				ids = append(ids, page.ID)
			}
		}
		pages = append(pages, ids...)
		if len(ids) == 0 {
			break
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, false, err
		}
		// A page of this level holding a database — a data source placed by
		// it, or a database in its body — whose pages and entries are placed
		// by it.
		var holds bool
		if err := app.DB().NewQuery(`
			SELECT EXISTS (SELECT 1 FROM {{leafen_data_sources}} WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids})))
				OR EXISTS (SELECT 1 FROM {{leafen_database_containers}} WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids})))
		`).Bind(dbx.Params{"ids": string(encoded)}).Row(&holds); err != nil {
			return nil, false, err
		}
		if holds {
			return nil, false, nil
		}
		if level, whole, err = readWorkspaceSearchPlaceLevel(app, workspaceID, `[[parent_id]] IN (SELECT [[value]] FROM json_each({:ids}))`,
			ids, workspaceSearchPlacePagesMost-len(pages)); err != nil || !whole {
			return nil, false, err
		}
	}
	return pages, true, nil
}

// readWorkspaceSearchPlaceLevel reads the pages of a workspace a condition
// over its IDs picks, up to most of them, and whether those are all.
func readWorkspaceSearchPlaceLevel(app core.App, workspaceID, condition string, ids []string, most int) ([]workspaceSearchPlacePage, bool, error) {
	if len(ids) == 0 {
		return nil, true, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, false, err
	}
	level := []workspaceSearchPlacePage{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[data_source_id]] FROM {{leafen_pages}}
		WHERE [[workspace]] = {:workspaceId} AND ` + condition + ` LIMIT {:limit}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "ids": string(encoded), "limit": max(most, 0) + 1}).All(&level); err != nil {
		return nil, false, err
	}
	return level, len(level) <= most, nil
}

// keepToPlace keeps a time sort's walk to the matches among the pages its
// filter's place holds, read from the place where it is small
// (workspaceSearchPlacePages): those few are read by their IDs.
func (walk *workspaceSearchTimeWalk) keepToPlace(filter workspaceSearchFilter) error {
	if walk.none {
		return nil
	}
	pages, read, err := workspaceSearchPlacePages(walk.app, walk.workspaceID, filter)
	if err != nil || !read {
		return err
	}
	encoded, err := json.Marshal(pages)
	if err != nil {
		return err
	}
	rows := []int64{}
	if err := walk.app.DB().NewQuery(`
		SELECT [[fts_row]] FROM {{leafen_search_pages}} WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&rows); err != nil {
		return err
	}
	slices.Sort(rows)
	walk.set = workspaceSearchRowsBoth(walk.set, slices.Compact(rows))
	if encoded, err = json.Marshal(walk.set); err != nil {
		return err
	}
	walk.rows, walk.many, walk.held = string(encoded), false, &workspaceSearchTimeHeld{}
	return nil
}
