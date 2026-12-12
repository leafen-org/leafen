package app

import (
	"encoding/hex"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The form tiers list the pages holding a keyword of Korean by its
// morphemes all, not as written (workspace_search_korean_keywords.go): after
// every page holding the keywords as written, those found by their path
// among them, and before the pages matching some — the titles holding them
// so, then any page: for "꿀벌" the title "벌꿀" before a body holding
// "벌꿀", and those before the bodies holding "벌고". A keyword's morphemes
// are a word's other forms:
// the pages holding it as written come first, as "한지" finds the pages
// holding "한지" before those holding the stem 하 its dictionary reads it by.

// workspaceSearchFormTier is whether a tier is a form tier.
func workspaceSearchFormTier(score int64) bool {
	return score == workspaceSearchTierFormTitle || score == workspaceSearchTierFormBody
}

// last is the last tier a search reads.
func (tiers workspaceSearchTiers) last() int64 {
	switch {
	case tiers.match.Some != "":
		return workspaceSearchTierSomePath
	case tiers.match.FormExact != "":
		return workspaceSearchTierFormBody
	}
	return workspaceSearchTierPath
}

// reads is whether a search reads a tier: keeping to titles, only those
// titles find; the form tiers for keywords holding morphemes, those of the
// pages matching some for keywords a page can match some of.
func (tiers workspaceSearchTiers) reads(tier int64) bool {
	switch {
	case tiers.titleOnly && !workspaceSearchTitleOnlyTier(tier):
		return false
	case workspaceSearchFormTier(tier):
		return tiers.match.FormExact != ""
	case workspaceSearchSomeTier(tier) || tier == workspaceSearchTierSomePath:
		return tiers.match.Some != ""
	}
	return true
}

// everyForms is the pages a page matching some isn't: those holding every
// keyword, as written or by their forms; keeping to titles, the titles so.
func (tiers workspaceSearchTiers) everyForms() string {
	if tiers.titleOnly {
		every := workspaceSearchTitleMatch(tiers.match.Exact)
		if tiers.match.FormExact != "" {
			every = "(" + every + ") OR (" + workspaceSearchTitleMatch(tiers.match.FormExact) + ")"
		}
		return every
	}
	if tiers.match.FormLoose == "" {
		return tiers.match.Every
	}
	return "(" + tiers.match.Every + ") OR (" + tiers.match.FormLoose + ")"
}

// formMatch is a form tier's match: the titles holding every keyword by
// their forms, or the pages so, less those holding them as written and, of
// the pages, those the titles' tier found.
func (tiers workspaceSearchTiers) formMatch(tier int64) string {
	titled := workspaceSearchTitleMatch(tiers.match.FormExact)
	if tier == workspaceSearchTierFormTitle {
		every := tiers.match.Every
		if tiers.titleOnly {
			every = workspaceSearchTitleMatch(tiers.match.Exact)
		}
		return "(" + titled + ") NOT (" + every + ")"
	}
	return "((" + tiers.match.FormLoose + ") NOT (" + tiers.match.Every + ")) NOT " + titled
}

// formApartPages reads once the form body tier's pages whose words are
// apart: those holding every keyword by their forms in their title or
// chunks, less those whose titles do and those the body tier read, given.
func (tiers workspaceSearchTiers) formApartPages(literal []workspaceSearchApartPage) ([]workspaceSearchApartPage, error) {
	if !tiers.formApart.read {
		notTitle := "(" + workspaceSearchTitleMatch(tiers.match.Exact) + ") OR (" + workspaceSearchTitleMatch(tiers.match.FormExact) + ")"
		found, err := workspaceSearchApartMatches(tiers.app, tiers.workspaceID, tiers.match.FormLooseTerms, notTitle)
		if err != nil {
			return nil, err
		}
		listed := make(map[string]bool, len(literal))
		for _, page := range literal {
			listed[page.PageID] = true
		}
		pages := []workspaceSearchApartPage{}
		for _, page := range found {
			if !listed[page.PageID] {
				pages = append(pages, page)
			}
		}
		tiers.formApart.read, tiers.formApart.pages = true, pages
	}
	return tiers.formApart.pages, nil
}

// workspaceSearchPagesHoldingMorphemes is, of some pages, those holding
// every morpheme in their row or one of their chunks.
func workspaceSearchPagesHoldingMorphemes(app core.App, pageIDs []string, morphemes []string) (map[string]bool, error) {
	held := map[string]bool{}
	if len(pageIDs) == 0 || len(morphemes) == 0 {
		return held, nil
	}
	for _, id := range pageIDs {
		held[id] = true
	}
	rows := append(searchPageTerms(pageIDs, workspaceSearchPageToken), searchPageTerms(pageIDs, workspaceSearchChunkPageToken)...)
	for _, morpheme := range morphemes {
		tokens := []string{}
		if err := app.DB().NewQuery(`SELECT [[page_token]] FROM {{leafen_search_pages_fts}} WHERE {{leafen_search_pages_fts}} MATCH {:match}`).
			Bind(dbx.Params{"match": workspaceSearchPagesMatch(rows, searchMorphemeTerm(morpheme))}).Column(&tokens); err != nil {
			return nil, err
		}
		found := map[string]bool{}
		for _, token := range tokens {
			if len(token) < 2 {
				continue
			}
			if id, err := hex.DecodeString(token[1:]); err == nil {
				found[string(id)] = true
			}
		}
		for id := range held {
			if !found[id] {
				delete(held, id)
			}
		}
		if len(held) == 0 {
			break
		}
	}
	return held, nil
}
