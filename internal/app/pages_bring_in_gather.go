package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Before a line of what is shared is written, it is known which pages,
// databases, items and templates go, so that no line names one that doesn't:
// what is in the trash or under what is, an item the sharer or a site's
// visitor isn't shown, a teamspace that keeps its pages from the web or from
// exports. What goes is each of those that stands where it was found, on one
// that goes; the rest of the lines are of them.

// takenHeld is what goes.
type takenHeld struct {
	pages, sources, rows, templates, teamspaces map[string]bool
	// databases are their blocks, by which a mention names one.
	databases map[string]bool
	// left are the properties that stay behind, by their data source.
	left map[string]map[string]bool
	// names are the properties' names, of their data sources, and people those
	// that hold people.
	names  map[string]string
	of     map[string]string
	people []takenPlace
	// links takes out of a line what names a database that doesn't go, as an
	// archive's lines lose one out of everyone's sight.
	links *workspaceExportGoneLinks
	// stays counts what stays behind.
	stays map[string]int
	// comments and suggestions are how many each page has.
	comments, suggestions map[string]int
}

// takenLine is what is read ahead of an item's line.
type takenLine struct {
	ID           string `json:"id"`
	PageID       string `json:"pageId"`
	ParentID     string `json:"parentId"`
	DataSourceID string `json:"dataSourceId"`
	BlockID      string `json:"blockId"`
	Kind         string `json:"kind"`
	TargetID     string `json:"targetId"`
	TeamspaceID  string `json:"teamspaceId"`
	Type         string `json:"type"`
	Name         string `json:"name"`
	InTrash      bool   `json:"inTrash"`
	TrashedAt    string `json:"trashedAt"`
	DeletedAt    string `json:"deletedAt"`
	Undone       bool   `json:"undone"`
	Body         struct {
		Suggestion json.RawMessage `json:"suggestion"`
	} `json:"body"`
}

// takenPlace is where something found stands: on a page, an item or a
// template, or, of an item, in a data source.
type takenPlace struct{ id, on, source string }

// gather settles what goes of what a reading has.
func (taken *takenPages) gather(read func(func(kind string, lines []takenLine) error) error) (*takenHeld, error) {
	held := &takenHeld{
		pages: map[string]bool{}, sources: map[string]bool{}, rows: map[string]bool{}, templates: map[string]bool{}, teamspaces: map[string]bool{},
		databases: map[string]bool{}, left: map[string]map[string]bool{}, names: map[string]string{}, of: map[string]string{}, stays: map[string]int{},
		comments: map[string]int{}, suggestions: map[string]int{},
	}
	var pages, sources, rows, templates, databases []takenPlace
	closedTeamspaces, err := taken.teamspacesKept(held)
	if err != nil {
		return nil, err
	}
	err = read(func(kind string, lines []takenLine) error {
		out, err := taken.keptBack(kind, lines, closedTeamspaces, held)
		if err != nil {
			return err
		}
		for _, line := range lines {
			switch kind {
			case workspaceExportItemPage:
				if !out[line.ID] {
					pages = append(pages, takenPlace{id: line.ID, on: line.ParentID})
				}
			case workspaceExportItemDataSource:
				if !out[line.ID] {
					sources = append(sources, takenPlace{id: line.ID, on: line.PageID})
				}
			case workspaceExportItemRow:
				if !out[line.ID] {
					rows = append(rows, takenPlace{id: line.ID, source: line.DataSourceID})
				}
			case workspaceExportItemTemplate:
				if !out[line.ID] {
					templates = append(templates, takenPlace{id: line.ID, source: line.DataSourceID})
				}
			case workspaceExportItemDatabaseContainer:
				databases = append(databases, takenPlace{id: firstNonempty(line.BlockID, line.ID), on: line.PageID})
			case workspaceExportItemProperty:
				held.names[line.ID], held.of[line.ID] = line.Name, line.DataSourceID
				if line.Type == graphValueTypePerson {
					held.people = append(held.people, takenPlace{id: line.ID, on: line.PageID, source: line.DataSourceID})
				}
				if line.DeletedAt != "" || line.Undone {
					held.leave(line.DataSourceID, line.ID)
				}
			case workspaceExportItemComment:
				counts := held.comments
				if len(line.Body.Suggestion) > 0 && string(line.Body.Suggestion) != "null" {
					counts = held.suggestions
				}
				counts[firstNonempty(line.TargetID, line.PageID)]++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	held.standing(pages, sources, rows, templates)
	for _, database := range databases {
		if held.hosts(database.on) {
			held.databases[database.id] = true
		}
	}
	for on, count := range held.comments {
		if held.hosts(on) {
			held.stays["comments"] += count
		}
	}
	for on, count := range held.suggestions {
		if held.hosts(on) {
			held.stays["suggestions"] += count
		}
	}
	return held, taken.leaveBehind(held)
}

func (held *takenHeld) leave(dataSourceID, propertyID string) {
	if held.left[dataSourceID] == nil {
		held.left[dataSourceID] = map[string]bool{}
	}
	held.left[dataSourceID][propertyID] = true
}

// hosts is whether a page, an item's or a template's body, goes.
func (held *takenHeld) hosts(id string) bool {
	return held.pages[id] || held.rows[id] || held.templates[id]
}

// takenWindow is how many of a reading's items are looked at together.
const takenWindow = 1024

// eachAhead gives what goes by its first fields, kind after kind, without
// its words, values or files.
func (taken *takenPages) eachAhead(give func(kind string, lines []takenLine) error) error {
	filter := newWorkspaceExportPageFilter(taken.job, taken.payload)
	return taken.eachWindow(give, func(cursor string) ([]storedWorkspaceExportInventoryItem, bool, error) {
		if taken.payload.Scope.Kind == workspaceExportScopeWorkspace {
			return loadWorkspaceExportInventoryWindow(taken.app, taken.scope.Workspace, filter, cursor, takenWindow)
		}
		return loadWorkspaceExportScopedInventoryWindow(taken.app, taken.scope.Workspace, taken.job, taken.payload, cursor, takenWindow)
	})
}

// eachWindow gives the items of one window after another by their first fields.
func (taken *takenPages) eachWindow(give func(kind string, lines []takenLine) error,
	load func(cursor string) ([]storedWorkspaceExportInventoryItem, bool, error)) error {
	for cursor, done := "", false; !done; {
		if err := taken.ctx.Err(); err != nil {
			return err
		}
		var items []storedWorkspaceExportInventoryItem
		var err error
		if items, done, err = load(cursor); err != nil {
			return err
		}
		if len(items) == 0 {
			if !done {
				return newWorkspaceExportFailure(errorCodeWorkspaceExportArtifactInvalid)
			}
			return nil
		}
		cursor = items[len(items)-1].SortKey
		for begin := 0; begin < len(items); {
			kind, lines := items[begin].Kind, []takenLine{}
			for ; begin < len(items) && items[begin].Kind == kind; begin++ {
				line := takenLine{}
				if err := json.Unmarshal([]byte(items[begin].Payload), &line); err != nil {
					return err
				}
				line.PageID = firstNonempty(line.PageID, items[begin].PageID)
				lines = append(lines, line)
			}
			if err := give(kind, lines); err != nil {
				return err
			}
		}
	}
	return nil
}

// teamspacesKept are the teamspaces of the workspace that keep their pages
// from the web or from exports; the others go.
func (taken *takenPages) teamspacesKept(held *takenHeld) (map[string]bool, error) {
	kept := map[string]bool{}
	if taken.payload.Scope.Kind != workspaceExportScopeWorkspace {
		return kept, nil
	}
	teamspaces := []struct {
		ID   string `db:"id"`
		Kept bool   `db:"kept"`
	}{}
	if err := taken.app.DB().NewQuery(`SELECT [[id]], [[disable_publishing]] = 1 OR [[disable_export]] = 1 AS [[kept]]
		FROM {{leafen_teamspaces}} WHERE [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"workspace": taken.workspaceID()}).All(&teamspaces); err != nil {
		return nil, err
	}
	for _, teamspace := range teamspaces {
		if teamspace.Kept {
			kept[teamspace.ID] = true
			held.stays["closed"]++
		} else {
			held.teamspaces[teamspace.ID] = true
		}
	}
	return kept, nil
}

// keptBack are those of a window's pages, databases or items that stay behind
// themselves, whatever they stand on.
func (taken *takenPages) keptBack(kind string, lines []takenLine, closedTeamspaces map[string]bool, held *takenHeld) (map[string]bool, error) {
	out := map[string]bool{}
	ids := make([]string, len(lines))
	for index, line := range lines {
		ids[index] = line.ID
		out[line.ID] = line.InTrash || line.TrashedAt != "" || line.TeamspaceID != "" && closedTeamspaces[line.TeamspaceID]
	}
	switch kind {
	case workspaceExportItemDataSource, workspaceExportItemTemplate:
		trashed, err := taken.inTrash(kind, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range trashed {
			out[id] = true
		}
	case workspaceExportItemPage, workspaceExportItemRow:
		if kind == workspaceExportItemRow && taken.shapeOnly {
			for _, id := range ids {
				if !out[id] {
					held.stays["rows"]++
				}
				out[id] = true
			}
			return out, nil
		}
		closed, err := taken.closed(kind, ids, lines)
		if err != nil {
			return nil, err
		}
		for id := range closed {
			if !out[id] && id != taken.scope.PageID {
				out[id] = true
				held.stays["closed"]++
			}
		}
	}
	return out, nil
}

// closed are those of the pages or items the sharer, or the site's visitor,
// isn't shown.
func (taken *takenPages) closed(kind string, ids []string, lines []takenLine) (map[string]struct{}, error) {
	if !taken.published() {
		closed := map[string]struct{}{}
		if kind == workspaceExportItemRow {
			for _, line := range lines {
				if hidden, err := taken.access.rowHiddenIn(line.DataSourceID, line.ID); err != nil {
					return nil, err
				} else if hidden {
					closed[line.ID] = struct{}{}
				}
			}
		}
		return closed, nil
	}
	closed, err := siteCopyRowsApart(taken.app, ids)
	if err != nil || kind == workspaceExportItemRow {
		return closed, err
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	shownSQL, params := publicPageDuplicationChildSQL(taken.site)
	params["ids"] = string(encoded)
	shown := []string{}
	if err := queryColumn(taken.app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_pages}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`+shownSQL).Bind(params), &shown); err != nil {
		return nil, err
	}
	sees := make(map[string]bool, len(shown))
	for _, id := range shown {
		sees[id] = true
	}
	for _, id := range ids {
		if !sees[id] {
			closed[id] = struct{}{}
		}
	}
	return closed, nil
}

// inTrash are the templates deleted, or the data sources of a database that
// was, or whose block was.
func (taken *takenPages) inTrash(kind string, ids []string) ([]string, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	deleted := `SELECT [[template_id]] FROM {{leafen_database_toolbar_template_state}}
		WHERE [[workspace_id]] = {:workspace} AND [[template_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[deleted_at]] != ''`
	if kind == workspaceExportItemDataSource {
		deleted = `SELECT [[source]].[[id]] FROM {{leafen_data_sources}} AS [[source]]
			WHERE [[source]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND (NOT ` + databaseSourceShownSQL("[[source]].[[id]]") + `
				OR [[source]].[[id]] IN (SELECT [[of]].[[value]] FROM {{leafen_deleted_databases}} AS [[deleted]],
					json_each([[deleted]].[[data_source_ids]]) AS [[of]] WHERE [[deleted]].[[workspace_id]] = {:workspace}))`
	}
	trashed := []string{}
	err = queryColumn(taken.app.DB().NewQuery(deleted).Bind(dbx.Params{"ids": string(encoded), "workspace": taken.workspaceID()}), &trashed)
	return trashed, err
}

// standing keeps of what was found what stands on something that goes, from
// the top down.
func (held *takenHeld) standing(pages, sources, rows, templates []takenPlace) {
	for grew := true; grew; {
		grew = false
		take := func(places []takenPlace, into map[string]bool, stands func(takenPlace) bool) []takenPlace {
			return slices.DeleteFunc(places, func(place takenPlace) bool {
				if !stands(place) {
					return false
				}
				into[place.id], grew = true, true
				return true
			})
		}
		// The reading names no page above its top ones.
		pages = take(pages, held.pages, func(page takenPlace) bool { return page.on == "" || held.hosts(page.on) })
		sources = take(sources, held.sources, func(source takenPlace) bool { return held.hosts(source.on) })
		rows = take(rows, held.rows, func(row takenPlace) bool { return held.sources[row.source] })
		templates = take(templates, held.templates, func(template takenPlace) bool { return held.sources[template.source] })
	}
}

// leaveBehind settles which properties stay behind, and readies what takes
// their names and the other databases' out of the lines.
func (taken *takenPages) leaveBehind(held *takenHeld) error {
	links := newWorkspaceExportGoneLinks(taken.app, taken.workspaceID(), true)
	held.links = links
	all := []struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
	}{}
	if err := taken.app.DB().NewQuery(`SELECT [[id]], [[page_id]] FROM {{leafen_data_sources}} WHERE [[workspace_id]] = {:workspace} ORDER BY [[id]]`).
		Bind(dbx.Params{"workspace": taken.workspaceID()}).All(&all); err != nil {
		return err
	}
	on := map[string]bool{}
	for _, source := range all {
		links.inSight[source.ID] = held.sources[source.ID]
		on[source.PageID] = on[source.PageID] || held.sources[source.ID]
	}
	job := storedPageDuplicationJob{ID: takenPagesJobID, ActorID: taken.job.Owner, OwnerID: taken.scope.Workspace.OwnerID, WorkspaceID: taken.workspaceID()}
	if taken.published() {
		job = taken.site
	}
	closed := map[string]struct{}{}
	for _, pageID := range slices.Sorted(maps.Keys(on)) {
		if !on[pageID] {
			continue
		}
		left, err := map[string]struct{}{}, error(nil)
		if taken.published() {
			left, err = siteCopyLeftOutProperties(taken.app, job, pageID)
		}
		if err == nil {
			left, err = withCopyClosed(taken.app, job, pageID, left)
		}
		if err != nil {
			return err
		}
		maps.Copy(closed, left)
	}
	if len(closed) > 0 {
		if err := taken.leaveClosed(held, closed); err != nil {
			return err
		}
	}
	for _, source := range slices.Sorted(maps.Keys(held.sources)) {
		left, err := links.leftOutProperties(source)
		if err != nil {
			return err
		}
		held.stays["relations"] += len(left)
		maps.Copy(left, held.left[source])
	}
	return nil
}

// leaveClosed adds the properties closed to the reader to those left behind.
func (taken *takenPages) leaveClosed(held *takenHeld, closed map[string]struct{}) error {
	encoded, err := json.Marshal(slices.Sorted(maps.Keys(closed)))
	if err != nil {
		return err
	}
	properties := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
	}{}
	if err := taken.app.DB().NewQuery(`SELECT [[id]], [[data_source_id]] FROM {{leafen_database_properties}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) ORDER BY [[id]]`).
		Bind(dbx.Params{"ids": string(encoded)}).All(&properties); err != nil {
		return err
	}
	for _, property := range properties {
		if held.sources[property.DataSourceID] && !held.left[property.DataSourceID][property.ID] {
			held.leave(property.DataSourceID, property.ID)
			held.stays["closed"]++
		}
	}
	return nil
}

// named is whether a page goes by its own ID: one a database is shared from
// stands for the database alone (workspace_export_database_archive.go).
func (taken *takenPages) named(held *takenHeld, id string) bool {
	return held.hosts(id) && (id != taken.scope.PageID || taken.payload.Scope.Kind != workspaceExportScopeDatabase)
}

// closer reads a mention of what doesn't go as one its reader can't open: its
// title stays behind with it, and so it does within the name of one that goes
// (mention_names_inside.go), whoever may read it here.
func (taken *takenPages) closer(held *takenHeld) func() searchMentionCloser {
	closes := memoMentionCloser(func(pageID string) bool { return !taken.named(held, pageID) }, taken.app)
	return func() searchMentionCloser {
		return func(mention, targetID string) mentionReach {
			if mention == "database" && held.databases[targetID] && !held.links.dropped[targetID] {
				if reach := closes(mention, targetID); reach.opens() {
					return reach
				}
				return mentionOpens
			}
			return closes(mention, targetID)
		}
	}
}
