package app

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a token held to chosen pages reaches is judged for many pages at once
// where it is asked of many: a search's matches are checked as the token
// reads them (workspace_search_query.go), and one page each — a read for
// it and one for every page above it — took a NAS-class server 1.6 s and
// more over 2,000 matches outside its pages (2026-12-05). The pages and
// those above them are read a level at a time for all of them, once a read
// scope: a search has just read the pages it judges (readablePageIDs).

// mcpAuthorityReachedIDs is, of pages' IDs, those a token reaches
// (mcpAuthorityReachesPage). A database held in a page's body has no page of
// its own, and search finds it under its own ID (workspace_search_databases.go):
// it is reached through the page holding it, as fetch opens it
// (readMCPDatabaseContainer) and as its items are reached. An ID naming
// neither reaches nothing.
func mcpAuthorityReachedIDs(app core.App, authority mcpAuthority, ids []string) (map[string]bool, error) {
	reached := make(map[string]bool, len(ids))
	if !authority.PagesNarrowed {
		for _, id := range ids {
			reached[id] = true
		}
		return reached, nil
	}
	if len(ids) == 0 {
		return reached, nil
	}
	starts, err := mcpReachPages(app, ids)
	if err != nil {
		return nil, err
	}
	if len(starts) < len(ids) {
		if err := mcpReachDatabasesThroughPages(app, ids, starts); err != nil {
			return nil, err
		}
	}
	return mcpAuthorityReachedFrom(app, authority, starts)
}

// mcpReachDatabasesThroughPages starts each ID naming no page but a database
// held in a page's body at the page holding it, the page search reads it
// through (loadSearchDatabaseEntries).
func mcpReachDatabasesThroughPages(app core.App, ids []string, starts map[string]*core.Record) error {
	unpaged := make([]string, 0, len(ids)-len(starts))
	for _, id := range ids {
		if starts[id] == nil {
			unpaged = append(unpaged, id)
		}
	}
	entries, err := loadSearchDatabaseEntries(app, unpaged)
	if err != nil {
		return err
	}
	holders := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.Template {
			holders = append(holders, entry.PageID)
		}
	}
	if len(holders) == 0 {
		return nil
	}
	pages, err := mcpReachPages(app, holders)
	if err != nil {
		return err
	}
	for id, entry := range entries {
		if holder := pages[entry.PageID]; holder != nil && !entry.Template {
			starts[id] = holder
		}
	}
	return nil
}

// mcpReachPages is the pages of the IDs there are, by ID: read together, and
// kept for a read scope (primeRecordsRemembered).
func mcpReachPages(app core.App, ids []string) (map[string]*core.Record, error) {
	pages := make(map[string]*core.Record, len(ids))
	if _, scoped := app.(accessMemoHolder); !scoped {
		records, err := app.FindRecordsByIds(pagesCollection, ids)
		for _, record := range records {
			pages[record.Id] = record
		}
		return pages, err
	}
	if err := primeRecordsRemembered(app, pagesCollection, ids); err != nil {
		return nil, err
	}
	for _, id := range ids {
		page, err := findRecordRemembered(app, pagesCollection, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		pages[id] = page
	}
	return pages, nil
}

// reachesWorkspaces is whether a connection reaches a workspace: one it was
// given, though the call at hand is held to another of them (within). nil is
// for every workspace its person is in: a connection made for all of them,
// none refused it, and a person reading for themselves.
func (authority mcpAuthority) reachesWorkspaces() func(workspaceID string) bool {
	if authority.whole != nil {
		authority = *authority.whole
	}
	if authority.asPerson || authority.AllWorkspaces && len(authority.clientUnapproved) == 0 && len(authority.keyPolicyRefused) == 0 {
		return nil
	}
	return func(workspaceID string) bool { return slices.Contains(authority.WorkspaceIDs, workspaceID) }
}

// mcpAuthorityKeepInWorkspaces takes out of pages a connection's person may
// open those of a workspace the connection doesn't reach: a mention there
// names what the connection can't fetch.
func mcpAuthorityKeepInWorkspaces(app core.App, authority mcpAuthority, open map[string]bool) error {
	reaches := authority.reachesWorkspaces()
	ids := make([]string, 0, len(open))
	for id, opens := range open {
		if opens {
			ids = append(ids, id)
		}
	}
	if reaches == nil || len(ids) == 0 {
		return nil
	}
	pages, err := mcpReachPages(app, ids)
	if err == nil && len(pages) < len(ids) {
		err = mcpReachDatabasesThroughPages(app, ids, pages)
	}
	if err != nil {
		return err
	}
	for _, id := range ids {
		if page := pages[id]; page == nil || !reaches(page.GetString("workspace")) {
			delete(open, id)
		}
	}
	return nil
}

// mcpAuthorityKeepReached leaves, of pages a token's person may read or
// open, those the token reaches: in a workspace it was given, and where it is
// held to chosen pages, under them.
func mcpAuthorityKeepReached(app core.App, authority mcpAuthority, open map[string]bool) (map[string]bool, error) {
	if err := mcpAuthorityKeepInWorkspaces(app, authority, open); err != nil {
		return nil, err
	}
	if !authority.PagesNarrowed || len(open) == 0 {
		return open, nil
	}
	ids := make([]string, 0, len(open))
	for id, opens := range open {
		if opens {
			ids = append(ids, id)
		}
	}
	reached, err := mcpAuthorityReachedIDs(app, authority, ids)
	if err != nil {
		return nil, err
	}
	for id := range open {
		if !reached[id] {
			delete(open, id)
		}
	}
	return open, nil
}

// mcpAuthorityReachedFrom is, of the pages asked about (keyed by what was
// asked), those a token reaches: each climbs from its page to the one above
// it (pageAncestryParentID — a database page's is the page holding its
// database) until a chosen page, which it reaches, or the top, a page it
// can't read or one it passed already, which it doesn't. Every climb's next
// pages are read together.
func mcpAuthorityReachedFrom(app core.App, authority mcpAuthority, starts map[string]*core.Record) (map[string]bool, error) {
	reached := make(map[string]bool, len(starts))
	type climb struct {
		at   *core.Record
		seen map[string]bool
	}
	climbs := make(map[string]*climb, len(starts))
	for asked, page := range starts {
		if page != nil {
			climbs[asked] = &climb{at: page, seen: map[string]bool{}}
		}
	}
	for len(climbs) > 0 {
		above := map[string][]string{}
		for asked, each := range climbs {
			each.seen[each.at.Id] = true
			if slices.Contains(authority.PageIDs, each.at.Id) {
				reached[asked] = true
				delete(climbs, asked)
				continue
			}
			parentID, err := pageAncestryParentID(app, each.at)
			// dropped read: unread, the page is taken as outside what the connection reaches, the narrower side
			if err != nil || parentID == "" || each.seen[parentID] {
				delete(climbs, asked)
				continue
			}
			above[parentID] = append(above[parentID], asked)
		}
		if len(above) == 0 {
			break
		}
		parentIDs := make([]string, 0, len(above))
		for parentID := range above {
			parentIDs = append(parentIDs, parentID)
		}
		byID, err := mcpReachPages(app, parentIDs)
		if err != nil {
			return nil, err
		}
		for parentID, asked := range above {
			for _, each := range asked {
				// A page above that isn't there is outside, the narrower side.
				if parent, found := byID[parentID]; found {
					climbs[each].at = parent
				} else {
					delete(climbs, each)
				}
			}
		}
	}
	return reached, nil
}

// keepReached leaves, of a batch of a search's matches, those its reader may
// find for where they lie: all of them for a person, and for a token held to
// chosen pages those under its pages (mcpAuthorityReachedIDs). A search asks
// it of each batch first, so a match outside a token's pages costs no other
// read: each batch was read as its person reads it first (readablePageIDs,
// its liveness, what is hidden), and a page-scoped search with 2,000 matches
// outside its pages took about 1.1 s a call on a NAS-class server
// (2026-12-05). The reader's opens still asks it of what is kept.
func (reader wordsReader) keepReached(app core.App, candidates []workspaceSearchCandidate) ([]workspaceSearchCandidate, error) {
	if reader.token == nil || !reader.token.PagesNarrowed || len(candidates) == 0 {
		return candidates, nil
	}
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.PageID)
	}
	reached, err := mcpAuthorityReachedIDs(app, *reader.token, ids)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(candidates), func(candidate workspaceSearchCandidate) bool {
		return !reached[candidate.PageID]
	}), nil
}
