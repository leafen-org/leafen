package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A site search tells which of the site's pages hold the query's keywords in
// their bodies by the index (workspace_search_chunks.go), as the app's search
// reads them (`loose`, workspaceSearchMatchFor) — each word a word or a
// word's start, a phrase in quotes its words in order, a word of a paired
// script by its pairs — all in one chunk. Held by few of the workspace's
// chunks — no more than the site's pages, four times over, or a thousand —
// the words name their pages at once, and a window walks the site's pages for
// them in long steps; held by more, a window asks the index of the chunks of
// the site's pages it walks alone, a few pages at a time and more each time
// till it is full. Either way a window's work follows the site's size or the
// few chunks holding the words, never how many of the workspace's chunks hold
// a common word: collected for every window, a common word or a word's first
// letter typed read nearly all of them however small the site.

const (
	// publicSiteSearchBodyWalkFirst is how many pages a window first asks
	// the index of; each ask after takes twice as many, at most
	// publicSiteSearchBodyWalkMost.
	publicSiteSearchBodyWalkFirst = 32
	publicSiteSearchBodyWalkMost  = 512
	// publicSiteSearchFewChunks is how many of the workspace's chunks may
	// hold the words for them to name their pages at once, at least; as many
	// as publicSiteSearchFewChunksPerPage for each of the site's pages, past it.
	publicSiteSearchFewChunks        = 1000
	publicSiteSearchFewChunksPerPage = 4
)

// publicSiteSearchBodies is a site search's question of its pages' bodies.
type publicSiteSearchBodies struct {
	app           core.App
	authorization publicVisibilityAuthorization
	loose         string
	// few is the pages whose chunks hold the words, when few do; asked once.
	few   map[string]bool
	asked bool
}

// firstWalk is how many pages a window walks first for their bodies: the
// site's pages in long steps when few chunks hold the words.
func (bodies *publicSiteSearchBodies) firstWalk() (int, error) {
	if err := bodies.askFew(); err != nil {
		return 0, err
	}
	if bodies.few != nil {
		return publicSiteSearchBodyWalkMost, nil
	}
	return publicSiteSearchBodyWalkFirst, nil
}

// none is whether no chunk of the workspace holds the words, once asked.
func (bodies *publicSiteSearchBodies) none() bool {
	return bodies.few != nil && len(bodies.few) == 0
}

// askFew reads the pages of the workspace's chunks holding the words, when
// no more than publicSiteSearchFewChunks do.
func (bodies *publicSiteSearchBodies) askFew() error {
	if bodies.asked {
		return nil
	}
	bodies.asked = true
	pages := 0
	if err := bodies.app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_public_share_graph_memberships}}
		WHERE [[share_link_id]] = {:authorityId} AND [[root_page_id]] = {:rootPageId}
			AND [[source_revision]] = {:sourceRevision} AND [[state]] = 'complete'
	`).Bind(dbx.Params{
		"authorityId": bodies.authorization.AuthorityID, "rootPageId": bodies.authorization.RootPageID,
		"sourceRevision": bodies.authorization.SourceRevision,
	}).Row(&pages); err != nil {
		return err
	}
	most := max(publicSiteSearchFewChunks, pages*publicSiteSearchFewChunksPerPage)
	ids := []string{}
	if err := bodies.app.DB().NewQuery(`
		SELECT [[chunk]].[[page_id]] FROM (
			SELECT [[rowid]] AS [[row]] FROM {{leafen_search_pages_fts}}
			WHERE {{leafen_search_pages_fts}} MATCH {:match} LIMIT {:most}
		) [[hit]]
		CROSS JOIN {{leafen_search_chunks}} [[chunk]] INDEXED BY [[idx_leafen_search_chunks_fts_row]]
			ON [[chunk]].[[fts_row]] = [[hit]].[[row]]
	`).Bind(dbx.Params{"match": bodies.match(nil), "most": most + 1}).Column(&ids); err != nil {
		return err
	}
	if len(ids) <= most {
		bodies.few = map[string]bool{}
		for _, id := range ids {
			bodies.few[id] = true
		}
	}
	return nil
}

// holding is which of the pages hold the words in their bodies.
func (bodies *publicSiteSearchBodies) holding(pages []storedPublicContentPage) (map[string]bool, error) {
	held := map[string]bool{}
	if err := bodies.askFew(); err != nil || len(pages) == 0 {
		return held, err
	}
	if bodies.few != nil {
		for _, page := range pages {
			held[page.ID] = bodies.few[page.ID]
		}
		return held, nil
	}
	ids := []string{}
	err := bodies.app.DB().NewQuery(`
		SELECT DISTINCT [[chunk]].[[page_id]] FROM {{leafen_search_pages_fts}} [[fts]]
		CROSS JOIN {{leafen_search_chunks}} [[chunk]] INDEXED BY [[idx_leafen_search_chunks_fts_row]]
			ON [[chunk]].[[fts_row]] = [[fts]].[[rowid]]
		WHERE {{leafen_search_pages_fts}} MATCH {:match}
	`).Bind(dbx.Params{"match": bodies.match(pages)}).Column(&ids)
	for _, id := range ids {
		held[id] = true
	}
	return held, err
}

// match is what the index is asked: the workspace's chunks holding the words,
// of the pages' chunks alone when pages are named.
func (bodies *publicSiteSearchBodies) match(pages []storedPublicContentPage) string {
	match := workspaceSearchFTSTerm("workspace_token", workspaceSearchChunkScopeToken(bodies.authorization.WorkspaceID))
	if len(pages) > 0 {
		tokens := make([]string, 0, len(pages))
		for _, page := range pages {
			tokens = append(tokens, workspaceSearchFTSTerm("page_token", workspaceSearchChunkPageToken(page.ID)))
		}
		match += " AND (" + strings.Join(tokens, " OR ") + ")"
	}
	return match + " AND {body grams} : (" + bodies.loose + ")"
}
