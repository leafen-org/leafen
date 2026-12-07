package app

import (
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An agent's search fills its page with results its answer lists, and says
// it has more only while one is left, so the call that gives the last one
// says it is done, with no next_cursor. A match the answer doesn't list — a
// page gone since it matched, an untitled empty page or database
// notion-search leaves out — leaves its place on the page to the next, and
// those after it are read in turn, the search going on where they run out,
// until the page is full and one more is listed, or none is left. An agent's
// search finds no template (advanceMCPSearch), as its answer lists none, and
// a token held to chosen pages nothing outside them. It went by the match
// after the page alone, and an agent that followed next_cursor got one or
// two empty pages more after the last result: a workspace's templates
// matched after its pages (2026-12-05). And it filled its page from what its
// step found alone, which came short or empty, with next_cursor, while
// matches no answer lists came first or between (2026-12-05).

// mcpSearchAheadBudget is how long a call goes on reading past what its step
// found, to fill its page and then for a listed match after it; past it, it
// answers the page it has and says it has more, as an agent's next call finds
// out. The matches after a page are mostly listed and read at once; the time
// is for the few matches no answer lists that may come among them.
const mcpSearchAheadBudget = 400 * time.Millisecond

// mcpSearchPage is a page of a workspace's search: its results, the reads
// of their passages, and how many of its run's matches it took, the last of
// them where a later page starts.
type mcpSearchPage struct {
	run     mcpSearchRun
	results []mcpSearchResult
	reads   []contentRead
	taken   int
	last    workspaceSearchCandidate
	// full says it holds as many results as asked for; more, short of that,
	// that the search may hold more it had no time to read.
	full, more bool
}

// fill makes a run's page: the listed results of its matches in order, read
// a page's room at a time, searching on where they run out, until it holds
// limit, none is left or until passes. lists is what of a result the answer
// lists, nil for every one shown.
func (run mcpSearchRun) fill(
	app core.App, authority mcpAuthority, lists func(mcpSearchResult) bool, limit int, until time.Time,
) (mcpSearchPage, error) {
	page := mcpSearchPage{
		run: run, results: []mcpSearchResult{}, reads: []contentRead{},
		last: workspaceSearchCandidate{Score: run.from.Score, PageID: run.from.PageID, Row: run.from.Row},
	}
	for len(page.results) < limit {
		found := page.run.step.Found
		if page.taken == len(found) {
			if !page.run.step.HasMore {
				return page, nil
			}
			next, searched, err := page.run.extended(app, limit, until)
			if err != nil {
				return mcpSearchPage{}, err
			}
			if !searched {
				page.more = true
				return page, nil
			}
			page.run = next
			continue
		}
		batch := found[page.taken:min(page.taken+limit-len(page.results), len(found))]
		rows, err := page.run.read(batch)
		if err != nil {
			return mcpSearchPage{}, err
		}
		results, reads, err := page.run.results(app, authority, page.run.shown(rows))
		if err != nil {
			return mcpSearchPage{}, err
		}
		for _, result := range results {
			if lists == nil || lists(result) {
				page.results = append(page.results, result)
			}
		}
		page.reads = append(page.reads, reads...)
		page.taken, page.last = page.taken+len(batch), batch[len(batch)-1]
	}
	page.full = true
	return page, nil
}

// listedAfter reports whether a run's search holds a match its answer lists
// after its first from found: the others it found, the one after them, and
// the search on from there until until. lists is what of a result the answer
// lists, nil for every one shown.
func (run mcpSearchRun) listedAfter(
	app core.App, authority mcpAuthority, lists func(mcpSearchResult) bool, from, limit int, until time.Time,
) (bool, error) {
	for {
		left := append(slices.Clone(run.step.Found[from:]), run.step.Ahead...)
		listed, err := run.listsAny(app, authority, lists, left)
		if err != nil || listed {
			return listed, err
		}
		if !run.step.HasMore {
			return false, nil
		}
		from = len(run.step.Found) + len(run.step.Ahead)
		next, searched, err := run.extended(app, limit, until)
		if err != nil {
			return false, err
		}
		if !searched {
			return true, nil
		}
		run = next
	}
}

// listsAny reports whether the answer lists any of matches the step found,
// read a few at a time, the first alone: one listed ends it.
func (run mcpSearchRun) listsAny(
	app core.App, authority mcpAuthority, lists func(mcpSearchResult) bool, matches []workspaceSearchCandidate,
) (bool, error) {
	for size := 1; len(matches) > 0; size *= 2 {
		batch := matches[:min(size, len(matches))]
		matches = matches[len(batch):]
		rows, err := run.read(batch)
		if err != nil {
			return false, err
		}
		if rows = run.shown(rows); len(rows) == 0 {
			continue
		}
		if lists == nil {
			return true, nil
		}
		results, _, err := run.results(app, authority, rows)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(results, lists) {
			return true, nil
		}
	}
	return false, nil
}

// extended is a run whose search has more with the matches after those it
// found among them: the one after them it found already, or else the next it
// finds searching on, until until — each read by the step that found it, as
// that step's reader read it. false when it couldn't search on in time.
func (run mcpSearchRun) extended(app core.App, limit int, until time.Time) (mcpSearchRun, bool, error) {
	if len(run.step.Ahead) > 0 {
		// It may have more after that one: the next extension searches.
		run.step.Found = append(slices.Clone(run.step.Found), run.step.Ahead...)
		run.step.Ahead, run.step.Last = nil, run.step.Found[len(run.step.Found)-1]
		return run, true, nil
	}
	known := run.step.Found
	seen := make(map[string]bool, len(known))
	for _, match := range known {
		seen[match.PageID] = true
	}
	// A page settled again while it is searched may stand at a later row
	// (findWorkspaceSearchWithin): it is found once, where it was first.
	from := run.step.Last
	for {
		if !time.Now().Before(until) {
			return run, false, nil
		}
		next, err := run.beyond(app, from, limit, time.Until(until))
		if err != nil {
			return run, false, err
		}
		if next.step.Indexing {
			return run, false, nil
		}
		matches := append(slices.Clone(next.step.Found), next.step.Ahead...)
		fresh := slices.DeleteFunc(slices.Clone(matches), func(match workspaceSearchCandidate) bool { return seen[match.PageID] })
		if len(fresh) == 0 && next.step.HasMore {
			from = matches[len(matches)-1]
			continue
		}
		own, later := run.step.read, next.step.read
		next.step.Found, next.step.Ahead = append(slices.Clone(known), fresh...), nil
		if len(next.step.Found) > 0 {
			next.step.Last = next.step.Found[len(next.step.Found)-1]
		}
		next.step.read = func(found []workspaceSearchCandidate) ([]storedWorkspaceSearchResult, error) {
			earlier, rest := []workspaceSearchCandidate{}, []workspaceSearchCandidate{}
			for _, match := range found {
				if seen[match.PageID] {
					earlier = append(earlier, match)
				} else {
					rest = append(rest, match)
				}
			}
			byPage := map[string]storedWorkspaceSearchResult{}
			for _, part := range []struct {
				read    func([]workspaceSearchCandidate) ([]storedWorkspaceSearchResult, error)
				matches []workspaceSearchCandidate
			}{{own, earlier}, {later, rest}} {
				if len(part.matches) == 0 {
					continue
				}
				rows, err := part.read(part.matches)
				if err != nil {
					return nil, err
				}
				for _, row := range rows {
					byPage[row.PageID] = row
				}
			}
			ordered := make([]storedWorkspaceSearchResult, 0, len(byPage))
			for _, match := range found {
				if row, ok := byPage[match.PageID]; ok {
					ordered = append(ordered, row)
				}
			}
			return ordered, nil
		}
		return next, true, nil
	}
}

// beyond is the step of a run's search after a match, checking for a budget
// at most.
func (run mcpSearchRun) beyond(app core.App, last workspaceSearchCandidate, limit int, budget time.Duration) (mcpSearchRun, error) {
	next := run
	next.from.Score, next.from.PageID, next.from.Row = last.Score, last.PageID, last.Row
	step, err := findWorkspaceSearchWithin(budget, app, run.authorization, run.reader, run.plainQuery, run.match,
		next.from, workspaceSearchIndexCursor{}, false, limit, run.filter)
	if err != nil {
		return mcpSearchRun{}, failedBecause(errMCPToolFailed, err)
	}
	next.step = step
	return next, nil
}
