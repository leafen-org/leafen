package app

import "strings"

// workspaceSearchTitleScore is a folded title's tier as a search ranked by
// title finds it (workspace_search_tiers.go): the keywords themselves, a
// title starting with them and holding them as they are asked, one holding
// them by the keywords' one rule (workspace_search_keywords.go), or none,
// a page then found by its body — or, keeping to titles, one holding them by
// their forms or holding some (workspaceSearchTitleOnlyTier). So keeping to titles keeps the same pages
// whatever the sort: newest first and titles only, "11/23" lists the titles
// "23 … 11" and "11 … 23" too, as the best matches do ("19/37" keeps "w 37
// apart 19" and "w 19 apart 37" newest first).
func workspaceSearchTitleScore(title, query string, keywords workspaceSearchKeywords, titleOnly bool) int64 {
	if title == query {
		return workspaceSearchTierExact
	}
	if all, some := keywords.match(title); !all {
		switch {
		case titleOnly && keywords.hasMorphemes() && keywords.matchForms(title):
			return workspaceSearchTierFormTitle
		case titleOnly && some:
			return workspaceSearchTierSomeTitle
		}
		return workspaceSearchTierBody
	}
	if strings.HasPrefix(title, query) {
		return workspaceSearchTierStarts
	}
	return workspaceSearchTierTitle
}
