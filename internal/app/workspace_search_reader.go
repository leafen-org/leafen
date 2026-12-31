package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A search shows its reader a found page as they read it. The index keeps
// a page's sub-pages' titles as lines of it, so a page is found by a
// sub-page's title; a reader who may not open a sub-page doesn't see it on
// the page, and no such reader finds the page by that title. Such a page is read again
// without the line: kept while what the reader reads of it still answers the
// keywords, its line and highlights from that. A database page's title, and
// a full-page database's, holds its mentions' words only as it is shown
// (database_row_search.go, page_name_mentions.go): shown to a reader, a
// mention in it of a page closed to them reads in marks, as their sidebar
// shows it, "Untitled" to an agent (mcp_reader_mentions.go). Search keeps no
// mention's words, so nothing else of a found page names a page closed to
// its reader.

// workspaceSearchClosedLines is, of found pages, those holding the line of a
// sub-page closed to the reader, with those sub-pages. A sub-page living
// under the page and following its sharing opens wherever the page does;
// only the others are asked: a sub-page whose sharing was unlinked from the
// page's (schema_baseline.json), and the sub-page block of a page
// living elsewhere, which the page's references keep (schema_baseline.json).
// Neither reads a page's every sub-page block: a page of thousands of them
// took its own time to read its blocks' contents (2026-11-09). A wiki home's
// links to its pages, lines of it too (searchPageChildLines), are all asked, from
// its references: a wiki's page is its database's, not under the home. So is
// the line of a linked database's own page they read without a name
// (madeNameUnreadPages), which opens to them on the page and is told apart
// (workspaceSearchSubPageLines).
func workspaceSearchClosedLines(app core.App, reader wordsReader, workspaceID string, pageIDs []string) (map[string]map[string]bool, error) {
	closed, unnamed, err := workspaceSearchSubPageLines(app, reader, workspaceID, pageIDs)
	for pageID, lines := range unnamed {
		if closed[pageID] == nil {
			closed[pageID] = lines
		} else {
			maps.Copy(closed[pageID], lines)
		}
	}
	return closed, err
}

// workspaceSearchSubPageLines is, of found pages, those holding the line of a
// sub-page the reader doesn't read there, with those sub-pages: the ones
// closed to them, and the ones that open and are read without a name.
func workspaceSearchSubPageLines(app core.App, reader wordsReader, workspaceID string, pageIDs []string) (closed, unnamed map[string]map[string]bool, err error) {
	closed, unnamed = map[string]map[string]bool{}, map[string]map[string]bool{}
	if len(pageIDs) == 0 {
		return closed, unnamed, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, nil, err
	}
	lines := []struct {
		PageID  string `db:"page_id"`
		ChildID string `db:"child_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[child]].[[parent_id]] AS [[page_id]], [[child]].[[id]] AS [[child_id]]
		FROM {{leafen_pages}} [[child]] INDEXED BY [[idx_leafen_pages_workspace_parent]]
		WHERE [[child]].[[workspace]] = {:workspaceId} AND [[child]].[[parent_id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND (EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} [[unlink]] WHERE [[unlink]].[[page_id]] = [[child]].[[id]])
				OR [[child]].[[kind]] = {:database} AND EXISTS (SELECT 1 FROM {{leafen_database_containers}} [[container]]
					WHERE [[container]].[[page_id]] = [[child]].[[id]] AND [[container]].[[kind]] = {:linked}))
		UNION
		SELECT [[reference]].[[source_page_id]], [[reference]].[[target_page_id]]
		FROM {{leafen_block_page_references}} [[reference]] INDEXED BY [[idx_leafen_block_page_references_source]]
		JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[reference]].[[block_id]]
		WHERE [[reference]].[[source_page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND ([[block]].[[type]] = {:type} OR ` + wikiPageLinkSQL("[[block]]") + `)
	`).Bind(dbx.Params{
		"ids": string(encoded), "workspaceId": workspaceID, "type": graphBlockTypeChildPage,
		"database": pageKindDatabase, "linked": databaseContainerKindLinked,
	}).All(&lines); err != nil {
		return nil, nil, err
	}
	if len(lines) == 0 {
		return closed, unnamed, nil
	}
	children := make([]string, 0, len(lines))
	for _, line := range lines {
		children = append(children, line.ChildID)
	}
	open, err := reader.opens(app, children)
	if err != nil {
		return nil, nil, err
	}
	var closes searchMentionCloser
	nameless := madeNameUnreadPages(app, func() searchMentionCloser {
		if closes == nil {
			closes = reader.closes(app)
		}
		return closes
	}, slices.DeleteFunc(children, func(id string) bool { return !open[id] }))
	for _, line := range lines {
		unread := closed
		if open[line.ChildID] {
			if unread = unnamed; !nameless[line.ChildID] {
				continue
			}
		}
		if unread[line.PageID] == nil {
			unread[line.PageID] = map[string]bool{}
		}
		unread[line.PageID][line.ChildID] = true
	}
	return closed, unnamed, nil
}

// workspaceSearchReadAs reads a page's search words again as a reader some
// of its sub-pages are closed to reads them.
func workspaceSearchReadAs(app core.App, workspaceID, pageID string, lines map[string]bool) (searchPageProjection, error) {
	return buildSearchPageAs(app, storedSearchDirty{PageID: pageID, WorkspaceID: workspaceID, Version: 1},
		subPageLinesCloser(lines))
}

// subPageLinesCloser closes to a reader the lines of the sub-pages named.
func subPageLinesCloser(lines map[string]bool) searchMentionCloser {
	return func(mention, targetID string) mentionReach {
		if mention == "page" && lines[targetID] {
			return mentionClosed
		}
		return mentionOpens
	}
}

// workspaceSearchReading is one search's reading of its found pages for its
// reader: the pages it read again and keeps, by page, and every one it read
// so (readAs).
type workspaceSearchReading struct {
	reader      wordsReader
	workspaceID string
	plainQuery  string
	keywords    workspaceSearchKeywords
	tiered      bool
	reads       map[string]searchPageProjection
	again       map[string]searchPageProjection
	// standings reads how pages found by their paths stand to the reader
	// (pathStandings), set by the tiers that find them.
	standings func(pageIDs []string) (map[string]int64, error)
	// closed tells what is certainly closed to the reader
	// (workspace_search_hidden.go).
	closed *workspaceSearchHiddenReader
}

func newWorkspaceSearchReading(app core.App, reader wordsReader, workspaceID string, match workspaceSearchMatch, plainQuery string, tiered bool) (*workspaceSearchReading, error) {
	closed, err := newWorkspaceSearchHiddenReader(app, workspaceID, reader.principalID)
	return &workspaceSearchReading{reader: reader, workspaceID: workspaceID, plainQuery: plainQuery, keywords: match.Keywords,
		tiered: tiered, reads: map[string]searchPageProjection{}, again: map[string]searchPageProjection{}, closed: closed}, err
}

// readAs reads a page again without its lines closed to the reader, once a
// search.
func (reading *workspaceSearchReading) readAs(app core.App, pageID string, lines map[string]bool) (searchPageProjection, error) {
	if read, again := reading.again[pageID]; again {
		return read, nil
	}
	read, err := workspaceSearchReadAs(app, reading.workspaceID, pageID, lines)
	if err == nil {
		reading.again[pageID] = read
	}
	return read, err
}

// keep leaves out, of found pages the reader may read, those a title above
// them or a line closed to them found, and reads again those it keeps that
// hold such a line, until it keeps as many as are wanted. One found by every
// keyword that holds only some of them as it is read is listed among the
// pages matching some: in their tiers (lessAsRead), or, by time, where each
// is listed once, where it is.
func (reading *workspaceSearchReading) keep(app core.App, candidates []workspaceSearchCandidate, want int) ([]workspaceSearchCandidate, error) {
	candidates, err := reading.byPath(candidates)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.PageID)
	}
	candidates = reading.namedFound(app, candidates, ids)
	closed, err := workspaceSearchClosedLines(app, reading.reader, reading.workspaceID, ids)
	if err != nil || len(closed) == 0 {
		return candidates, err
	}
	kept := make([]workspaceSearchCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if len(kept) == want {
			break
		}
		lines, holds := closed[candidate.PageID]
		if !holds {
			kept = append(kept, candidate)
			continue
		}
		read, err := reading.readAs(app, candidate.PageID, lines)
		if err != nil {
			return nil, err
		}
		if read.Deleted {
			continue
		}
		if !reading.answers(candidate, read) {
			if candidate.Row, err = reading.standsLess(candidate, read); err != nil {
				return nil, err
			}
			if candidate.Row == 0 {
				continue
			}
		}
		reading.reads[candidate.PageID] = read
		kept = append(kept, candidate)
	}
	return kept, nil
}

// namedFound leaves out, of found pages, those their reader reads without a
// name (madeNameUnreadPages) found by the words of the name they were made
// with — by their title, not a page above them — as a site's search does
// (publicSearchNamed): the source's name closed to them finds nothing.
func (reading *workspaceSearchReading) namedFound(app core.App, candidates []workspaceSearchCandidate, ids []string) []workspaceSearchCandidate {
	if reading.keywords.empty() {
		return candidates
	}
	unnamed := map[string]bool{}
	for id, name := range reading.namesRead(app, ids) {
		if all, some := reading.keywords.matchPage(name, ""); !all && !some {
			unnamed[id] = true
		}
	}
	if len(unnamed) == 0 {
		return candidates
	}
	found := make([]workspaceSearchCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if tier := candidate.tier(reading.tiered); !unnamed[candidate.PageID] || tier == workspaceSearchTierPath || tier == workspaceSearchTierSomePath {
			found = append(found, candidate)
		}
	}
	return found
}

// namesRead is, of the pages, those whose names the search's reader isn't to
// find them by as the index keeps them, each with the words they find it by:
// none, reading it without a name (madeNameUnreadPages), or, a page kept for
// search with its source's whole name before it left out the words of the
// pages that name mentions, those left without them.
func (reading *workspaceSearchReading) namesRead(app core.App, ids []string) map[string]string {
	names := map[string]string{}
	for id, read := range madeNamesAsRead(app, reading.closer(app), ids, true) {
		if read == "" || holdsMentionMarks(read) {
			names[id] = withoutMentionMarks(read)
		}
	}
	return names
}

// byPath leaves out, of found pages, those a path holding the keywords for
// the index alone found (pathStandings): a title above them closed to the
// reader. By their tiers, one its path still finds in a later tier is listed
// there, so it stays out of the pages holding some by their words only while
// its path finds it before them; by time, where each is listed once, it is
// found in the tier it stands in.
func (reading *workspaceSearchReading) byPath(candidates []workspaceSearchCandidate) ([]workspaceSearchCandidate, error) {
	if reading.standings == nil {
		return candidates, nil
	}
	pathTier := func(tier int64) bool { return tier == workspaceSearchTierPath || tier == workspaceSearchTierSomePath }
	ids := []string{}
	for _, candidate := range candidates {
		if tier := candidate.tier(reading.tiered); pathTier(tier) || reading.tiered && workspaceSearchSomeTier(tier) {
			ids = append(ids, candidate.PageID)
		}
	}
	if len(ids) == 0 {
		return candidates, nil
	}
	standings, err := reading.standings(ids)
	if err != nil {
		return nil, err
	}
	kept := make([]workspaceSearchCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		tier, stands := candidate.tier(reading.tiered), standings[candidate.PageID]
		switch {
		case !pathTier(tier):
			if reading.tiered && stands == workspaceSearchTierPath && workspaceSearchSomeTier(tier) {
				continue
			}
		case reading.tiered:
			if stands != tier {
				continue
			}
		case stands == 0:
			continue
		default:
			candidate.Row = stands
		}
		kept = append(kept, candidate)
	}
	return kept, nil
}

// standsLess is the tier a page a time sort found by every keyword stands in
// as its reader reads it, holding only some of them there: by its path, or
// among the pages matching some by its own words. It is 0 for a page nothing
// finds, one found by some already, and a search in tiers, which lists it in
// that tier itself.
func (reading *workspaceSearchReading) standsLess(candidate workspaceSearchCandidate, read searchPageProjection) (int64, error) {
	if reading.tiered || workspaceSearchSomeTier(candidate.Row) {
		return 0, nil
	}
	if reading.standings != nil {
		standings, err := reading.standings([]string{candidate.PageID})
		if err != nil || standings[candidate.PageID] != 0 {
			return standings[candidate.PageID], err
		}
	}
	return reading.keywords.someTierOf(read), nil
}

// closer is the search's reader's closer, made once it is first asked.
func (reading *workspaceSearchReading) closer(app core.App) func() searchMentionCloser {
	var closes searchMentionCloser
	return func() searchMentionCloser {
		if closes == nil {
			closes = reading.reader.closes(app)
		}
		return closes
	}
}

// answers is whether a page read again still answers the keywords as it
// was found (workspace_search_keywords.go): by its title or a page above it
// as it was; by all of them, in a body tier or by a time sort through its own
// words; by their forms, in a form tier; by its phrases and some words,
// among the pages matching some.
func (reading *workspaceSearchReading) answers(candidate workspaceSearchCandidate, read searchPageProjection) bool {
	if reading.keywords.empty() {
		return true
	}
	tier := candidate.tier(reading.tiered)
	if workspaceSearchFormTier(tier) {
		return reading.keywords.matchPageForms(read.Title, read.Body)
	}
	all, some := reading.keywords.matchPage(read.Title, read.Body)
	switch {
	case tier == workspaceSearchTierPath || tier == workspaceSearchTierSomePath:
		return true
	case workspaceSearchSomeTier(tier):
		return some
	case reading.tiered && workspaceSearchTitleTier(tier):
		return true
	}
	return all
}

// show puts found pages as their reader reads them: a page read again shows
// the passage of what they read (workspace_search_passage.go), and a title
// holding a mention's words — a database page's, a database's
// (page_name_mentions.go) — reads a mention closed to them in marks, as
// their sidebar does, or "Untitled" to an agent; a linked database's page
// with no name of its own is named by its source's name now, or by nothing
// where they read it without a name (madeNamesAsRead).
func (reading *workspaceSearchReading) show(app core.App, rows []storedWorkspaceSearchResult) {
	var closes searchMentionCloser
	var screen func() searchMentionCloser
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.PageID)
	}
	made := madeNamesAsRead(app, reading.closer(app), ids, reading.reader.token == nil)
	for index := range rows {
		row := &rows[index]
		if read, again := reading.reads[row.PageID]; again {
			row.passage = workspaceSearchPassageOf(read.Body, reading.plainQuery)
			row.Preview, row.readAs = row.passage.line(), true
		}
		if read, found := made[row.PageID]; found && !row.InlineDatabase {
			row.Title = read
			continue
		}
		if foldSearchText(row.Title) == row.TitleFolded {
			continue
		}
		// A database held in a page's body is named by its first source
		// (workspace_search_databases.go).
		if row.InlineDatabase {
			spans := inlineDatabaseNameSpans(app, row.PageID, row.Title)
			if reading.reader.token == nil {
				if screen == nil {
					screen = readerCloser(app, reading.reader.principalID)
				}
				row.Title = databaseNameAsRead(screen, row.Title, spans)
				continue
			}
			if closes == nil {
				closes = reading.reader.closes(app)
			}
			if words, hid := spansAsRead(closes, spans); hid {
				row.Title = words
			}
			continue
		}
		if reading.reader.token == nil {
			if screen == nil {
				screen = readerCloser(app, reading.reader.principalID)
			}
			row.Title = pageTitleAsReadBy(app, screen, row.PageID, row.Title)
			continue
		}
		if closes == nil {
			closes = reading.reader.closes(app)
		}
		row.Title = mcpRowTitleAsRead(app, closes, row.PageID, row.Title)
	}
}
