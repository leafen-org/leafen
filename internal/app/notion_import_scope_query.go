package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// What a connection reaches whose title matches search words. Notion's
// search gives far more than titles that match, in an order of its own: a
// synthetic page's exact title came third of 138 results, the others mostly
// holding none of its words (2026-11-16, two pages of 100). So the scope
// reads Notion's results to their end, or as far as it may in one answer,
// and keeps the titles that match, the ones the words name first: the title
// itself, then a title they begin, then one holding them, then one holding
// each word, each kind in Notion's order — as Notion's own search puts a
// page whose title is the words first. Words and titles are compared
// composed (NFC) and without case. Every part of one search keeps only the
// titles that match: a part going on from a cursor gave Notion's results as
// they were, a hundred-odd titles none of whose words were asked for, once
// none of its own matched (2026-12-09). When a search's first part finds no
// title that matches, Notion's own first results stay, so a misspelt word
// still finds something on the import screen, where the person sees what
// they are; the agent's sources tool lists none of them and says why a page
// may not be found (notionScopeUnmatched says it is so).

// notionImportScopeQueryPages is how many of Notion's pages, of the most it
// gives at once, one search reads at most, and notionImportScopeQueryBudget
// how long it goes on reading, before it answers saying where to go on.
const (
	notionImportScopeQueryPages  = 10
	notionImportScopeQueryBudget = 8 * time.Second
)

// searchRootsMatching is Notion's search for query at any depth, from
// cursor, in the data source version: a database of several data sources is
// one item, named as Notion names it.
func (client notionProviderClient) searchRootsMatching(ctx context.Context, cursor, query string) (notionImportScope, error) {
	items := []notionImportRoot{}
	sources := map[string]int{}
	scope := notionImportScope{}
	first, started, continued := -1, time.Now(), cursor != ""
	for read := 0; read < notionImportScopeQueryPages && (read == 0 || time.Since(started) < notionImportScopeQueryBudget); read++ {
		payload := map[string]any{"page_size": notionImportScopeWalkItems, "query": query}
		if cursor != "" {
			payload["start_cursor"] = cursor
		}
		var page struct {
			Results    []notionScopeSearchResult `json:"results"`
			NextCursor *string                   `json:"next_cursor"`
			HasMore    bool                      `json:"has_more"`
		}
		err := client.requestVersion(ctx, notionProviderDataSourceAPIVersion, http.MethodPost, "/v1/search", payload, &page)
		if err != nil && read > 0 && (ctx.Err() != nil || notionProviderNamedWait(err)) {
			// Out of time after a page or more, or Notion asks to wait past
			// it: answer with what was read.
			break
		}
		if err != nil {
			return notionImportScope{}, err
		}
		if len(page.Results) > notionImportScopeWalkItems {
			return notionImportScope{}, errors.New(errorCodeNotionImportProviderFailed)
		}
		for _, result := range page.Results {
			if result.inTrash() {
				continue
			}
			switch result.Object {
			case "page":
				items = append(items, notionImportRoot{ID: result.ID, Title: result.title(), Kind: "page"})
			case "data_source":
				key := notionScopeID(result.Parent.DatabaseID)
				if result.Parent.Type != "database_id" || key == "" {
					continue
				}
				if sources[key]++; sources[key] == 1 {
					result.Object = "database"
					items = append(items, notionImportRoot{ID: result.Parent.DatabaseID, Title: result.title(), Kind: "database"})
				}
			}
		}
		if first < 0 {
			first = len(items)
		}
		scope.HasMore, scope.NextCursor = page.HasMore && page.NextCursor != nil, ""
		if !scope.HasMore {
			break
		}
		cursor = *page.NextCursor
		scope.NextCursor = cursor
	}
	client.nameScopeDatabases(ctx, items, sources)
	scope.Items = notionScopeRanked(items, query)
	if len(scope.Items) == 0 && !continued {
		scope.Items = items[:max(first, 0)]
	}
	return scope, nil
}

// notionScopeRanked keeps the roots whose title matches query, the closest
// first.
func notionScopeRanked(items []notionImportRoot, query string) []notionImportRoot {
	tiers := make([][]notionImportRoot, 4)
	for _, item := range items {
		if tier := notionScopeTitleTier(item.Title, query); tier >= 0 {
			tiers[tier] = append(tiers[tier], item)
		}
	}
	ranked := []notionImportRoot{}
	for _, tier := range tiers {
		ranked = append(ranked, tier...)
	}
	return ranked
}

// notionScopeTitleTier is how closely a title matches query: 0 the title
// itself, 1 one the words begin, 2 one holding them, 3 one holding each
// word, or -1 for one that doesn't match.
func notionScopeTitleTier(title, query string) int {
	fold := func(text string) string { return strings.ToLower(norm.NFC.String(strings.TrimSpace(text))) }
	words, folded := fold(query), fold(title)
	switch {
	case words == "":
		return -1
	case folded == words:
		return 0
	case strings.HasPrefix(folded, words):
		return 1
	case strings.Contains(folded, words):
		return 2
	case notionScopeHoldsEach(folded, strings.Fields(words)):
		return 3
	}
	return -1
}

// notionScopeUnmatched says the roots a search for query gave are Notion's
// own results, none of whose titles match it (searchRootsMatching).
func notionScopeUnmatched(items []notionImportRoot, query string) bool {
	if strings.TrimSpace(query) == "" || len(items) == 0 {
		return false
	}
	for _, item := range items {
		if notionScopeTitleTier(item.Title, query) >= 0 {
			return false
		}
	}
	return true
}

// notionScopeUnmatchedNext is the agent's sources answer when no title
// holds the words in a search's first part, listing none of Notion's own
// first results: other pages of the person's, which an agent took for the
// search's answer, unable to tell why the page asked for wasn't among them
// (2026-12-11). It says why a page may not be found and the ways on, as it
// does when Notion's search gave nothing.
const notionScopeUnmatchedNext = "No title Notion's search gave holds these words, so none is listed. " +
	"A page isn't found when the connection doesn't reach it (it isn't under the connection's content access, on Notion's page of the person's connections), " +
	"when it is in Notion's trash, or when its title says it in other words. " +
	"Ask the person for the title as Notion shows it, and whether that page is under the connection's content access; " +
	"or call without query to list what the connection reaches at the top."

func notionScopeHoldsEach(title string, words []string) bool {
	if len(words) < 2 {
		return false
	}
	for _, word := range words {
		if !strings.Contains(title, word) {
			return false
		}
	}
	return true
}
