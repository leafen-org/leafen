package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceSearchPlace is where a page is: itself and the pages above it,
// and the teamspaces they are in.
type workspaceSearchPlace struct {
	Ancestors  []string
	Teamspaces []string
}

// workspaceSearchPlaces are the pages above pages, through database pages to
// the pages above them, to the top however deep (pageAncestryParentSQL):
// each page's one above it is read once, whichever pages are asked, so
// asking where thousands of matches are reads each of them and the few pages
// they share above them.
type workspaceSearchPlaces struct {
	app   core.App
	pages map[string]workspaceSearchPlaced
}

// workspaceSearchPlaced is a page's own part of its place: the page above
// it, "" at the top, its teamspace and data source; found is false for an ID
// of no page record.
type workspaceSearchPlaced struct {
	ID           string `db:"id"`
	Above        string `db:"above"`
	TeamspaceID  string `db:"teamspace_id"`
	DataSourceID string `db:"data_source_id"`
	found        bool
}

func newWorkspaceSearchPlaces(app core.App) *workspaceSearchPlaces {
	return &workspaceSearchPlaces{app: app, pages: map[string]workspaceSearchPlaced{}}
}

// read reads pages and those above them, a level at a time, those not read yet.
func (places *workspaceSearchPlaces) read(ids []string) error {
	for {
		unread := []string{}
		for _, id := range ids {
			if _, read := places.pages[id]; !read && id != "" {
				places.pages[id] = workspaceSearchPlaced{ID: id}
				unread = append(unread, id)
			}
		}
		if len(unread) == 0 {
			return nil
		}
		encoded, err := json.Marshal(unread)
		if err != nil {
			return err
		}
		rows := []workspaceSearchPlaced{}
		if err := places.app.DB().NewQuery(`
			SELECT [[page]].[[id]], ` + pageAncestryParentSQL("[[page]]") + ` AS [[above]], [[page]].[[teamspace_id]], [[page]].[[data_source_id]]
			FROM json_each({:ids}) [[asked]] CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[asked]].[[value]]
		`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
			return err
		}
		ids = make([]string, 0, len(rows))
		for _, row := range rows {
			row.found = true
			places.pages[row.ID] = row
			ids = append(ids, row.Above)
		}
	}
}

// reaches is whether a page read, or one above it, is one that some wants;
// each page is reached once, so a chain that comes back on itself ends.
func (places *workspaceSearchPlaces) reaches(id string, wants func(page workspaceSearchPlaced) bool) bool {
	reached := map[string]bool{}
	for id != "" && !reached[id] {
		reached[id] = true
		page := places.pages[id]
		page.ID = id
		if wants(page) {
			return true
		}
		id = page.Above
	}
	return false
}

// place is where a page read is.
func (places *workspaceSearchPlaces) place(id string) workspaceSearchPlace {
	place := workspaceSearchPlace{}
	places.reaches(id, func(page workspaceSearchPlaced) bool {
		place.Ancestors = append(place.Ancestors, page.ID)
		if page.TeamspaceID != "" && !slices.Contains(place.Teamspaces, page.TeamspaceID) {
			place.Teamspaces = append(place.Teamspaces, page.TeamspaceID)
		}
		return false
	})
	return place
}

// loadWorkspaceSearchPlaces reads where each anchor page is.
func loadWorkspaceSearchPlaces(app core.App, anchors []string) (map[string]workspaceSearchPlace, error) {
	read := newWorkspaceSearchPlaces(app)
	if err := read.read(anchors); err != nil {
		return nil, err
	}
	places := make(map[string]workspaceSearchPlace, len(anchors))
	for _, anchor := range anchors {
		places[anchor] = read.place(anchor)
	}
	return places, nil
}

// keepsPlace is whether a filter's pages and teamspaces keep a match, by its
// ID, the page read it is placed by and its own teamspace: one of the pages
// or inside one, and in one of the teamspaces, itself or by a page above it.
func (filter workspaceSearchFilter) keepsPlace(places *workspaceSearchPlaces, id, anchor, teamspaceID string) bool {
	inside := len(filter.In) == 0 || slices.Contains(filter.In, id) ||
		places.reaches(anchor, func(page workspaceSearchPlaced) bool { return slices.Contains(filter.In, page.ID) })
	return inside && (len(filter.Teamspaces) == 0 || slices.Contains(filter.Teamspaces, teamspaceID) ||
		places.reaches(anchor, func(page workspaceSearchPlaced) bool { return slices.Contains(filter.Teamspaces, page.TeamspaceID) }))
}

// keepPlaced leaves out of matches the plain pages a filter's pages and
// teamspaces don't keep, before anything else is read of them. A database
// item, database or template is kept for its facts to place
// (applyWorkspaceSearchFilter).
func (filter workspaceSearchFilter) keepPlaced(places *workspaceSearchPlaces, candidates []workspaceSearchCandidate) ([]workspaceSearchCandidate, error) {
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.PageID)
	}
	if err := places.read(ids); err != nil {
		return nil, err
	}
	kept := make([]workspaceSearchCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		page := places.pages[candidate.PageID]
		if !page.found || page.DataSourceID != "" || filter.keepsPlace(places, page.ID, page.ID, page.TeamspaceID) {
			kept = append(kept, candidate)
		}
	}
	return kept, nil
}

// keepsFacts is whether a filter keeps a match by what its own facts say:
// who made and last edited it, its data source, when it was created and
// last edited, and whether it is a template.
func (filter workspaceSearchFilter) keepsFacts(fact workspaceSearchCandidateFacts) bool {
	switch {
	case filter.withoutTemplates && fact.Template:
		return false
	case len(filter.CreatedBy) > 0 && !slices.Contains(filter.CreatedBy, fact.CreatedBy):
		return false
	case len(filter.EditedBy) > 0 && !slices.Contains(filter.EditedBy, fact.LastEditedBy):
		return false
	case len(filter.DataSources) > 0 && !slices.Contains(filter.DataSources, fact.DataSourceID):
		return false
	case (filter.After > 0 || filter.Before > 0) &&
		!workspaceSearchWithin(filter.After, filter.Before, fact.created) &&
		!workspaceSearchWithin(filter.After, filter.Before, fact.updated):
		return false
	}
	return workspaceSearchWithin(filter.CreatedAfter, filter.CreatedBefore, fact.created) &&
		workspaceSearchWithin(filter.EditedAfter, filter.EditedBefore, fact.updated)
}
