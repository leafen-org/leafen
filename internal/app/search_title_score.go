package app

import "strings"

// searchTitleScore ranks a title a search's keywords find, the lower the
// sooner, as the search API and the lists of sources to link list what
// they find by its title: the title that is the
// search itself, then one starting with it, one holding it, one holding
// every word, and last one holding only some of them
// (workspaceSearchKeywords.match tells which). Both are folded
// (foldSearchText).
func searchTitleScore(query, title string, all bool) int {
	switch {
	case query == "" || title == query:
		return 0
	case !all:
		return 4
	case strings.HasPrefix(title, query):
		return 1
	case strings.Contains(title, query):
		return 2
	default:
		return 3
	}
}
