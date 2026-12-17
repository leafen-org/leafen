package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The pages whose words are apart (workspace_search_apart.go) hold a term in
// their title's row or in a chunk's. Asked of the index by themselves, each
// term was read again for them, and a word asked as its start gathered
// again in full for two long pages: a third of a search on the start of a
// common word (2026-12-13). So where such pages are few, as they mostly
// are, a search reads their chunks' rows with the pages' rows its terms hold
// (workspaceSearchRowSets.term) and tells them from those.

// workspaceSearchApartRows is a workspace's pages whose words are apart, read
// once a search: each with its chunks' rows, by their page.
type workspaceSearchApartRows struct {
	pages  []workspaceSearchApartPage
	chunks map[int64]string
	// scope is the match of their chunks' rows, "" when they are none, or
	// too many to read with every term.
	scope string
}

// apartRows reads once the pages whose words are apart and their chunks' rows.
func (sets *workspaceSearchRowSets) apartRows() (*workspaceSearchApartRows, error) {
	if sets.apartRead != nil {
		return sets.apartRead, nil
	}
	read := &workspaceSearchApartRows{chunks: map[int64]string{}}
	var err error
	if read.pages, err = workspaceSearchApartPages(sets.app, sets.workspaceID); err != nil {
		return nil, err
	}
	if len(read.pages) > 0 && len(read.pages) <= workspaceSearchApartBatch {
		ids := make([]string, 0, len(read.pages))
		for _, page := range read.pages {
			ids = append(ids, page.PageID)
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		rows := []workspaceSearchFoundRow{}
		if err := sets.app.DB().NewQuery(`SELECT [[page_id]], [[fts_row]] AS [[row]] FROM {{leafen_search_chunks}}
			WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
			Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			read.chunks[row.Row] = row.PageID
		}
		read.scope = workspaceSearchPagesMatch(searchPageTerms(ids, workspaceSearchChunkPageToken), "")
	}
	sets.apartRead = read
	return read, nil
}

// readsApart is whether telling a tier's pages whose words are apart read the
// rows its terms hold.
func (sets *workspaceSearchRowSets) readsApart(tier int64) bool {
	return (tier == workspaceSearchTierBody || tier == workspaceSearchTierFormBody) && sets.apartRead != nil && sets.apartRead.scope != ""
}

// apart is, of the workspace's pages whose words are apart, those whose title
// or chunks hold every term, in their rows' order, less those whose row
// holds one of notTitles.
func (sets *workspaceSearchRowSets) apart(terms []string, notTitles ...string) ([]workspaceSearchApartPage, error) {
	if len(terms) == 0 {
		return nil, nil
	}
	read, err := sets.apartRows()
	if err != nil || len(read.pages) == 0 {
		return nil, err
	}
	if read.scope == "" {
		return workspaceSearchApartMatches(sets.app, read.pages, terms, notTitles)
	}
	held := read.pages
	keep := func(keeps func(page workspaceSearchApartPage) bool) {
		kept := make([]workspaceSearchApartPage, 0, len(held))
		for _, page := range held {
			if keeps(page) {
				kept = append(kept, page)
			}
		}
		held = kept
	}
	for _, term := range terms {
		rows, err := sets.term(term)
		if err != nil {
			return nil, err
		}
		inChunks := sets.heldApart[term]
		keep(func(page workspaceSearchApartPage) bool {
			return inChunks[page.PageID] || workspaceSearchRowsHas(rows, page.Row)
		})
	}
	for _, title := range notTitles {
		if len(held) == 0 {
			break
		}
		rows, err := sets.rows(title)
		if err != nil {
			return nil, err
		}
		keep(func(page workspaceSearchApartPage) bool { return !workspaceSearchRowsHas(rows, page.Row) })
	}
	return held, nil
}
