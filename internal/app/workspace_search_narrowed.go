package app

import "slices"

// A search ranked by title kept by a filter to a few of its matches — those
// inside one page, made by one person — passes over most of them. Handed
// them a few at a time, each asked whether it stands and may be read before
// the filter was asked of it, a common word kept to one small place went
// through hundreds of batches over as many calls, two minutes and more at
// thirty thousand pages (2026-12-13). So the filter is asked first, of many
// matches at once, more at each look while it keeps few, and only those it
// keeps are handed on.

// A filter is asked of workspaceSearchNarrowedLook matches at first, and, as
// looks keep few of them, of up to workspaceSearchNarrowedMost at once. A
// narrowed call checks for workspaceSearchNarrowedBudgets times the budget of
// another: it goes through thirty thousand matches in less on a small server,
// where a second call would read the rows its words hold again.
const (
	workspaceSearchNarrowedLook    = 512
	workspaceSearchNarrowedMost    = 4096
	workspaceSearchNarrowedBudgets = 4
)

// workspaceSearchNarrowed hands on the matches a narrowed search keeps
// (workspaceSearchTiers.narrow), in their order, looking at many at a time.
type workspaceSearchNarrowed struct {
	tiers workspaceSearchTiers
	// look is how many matches the next look reads.
	look int
	// kept are matches kept and not handed on yet, last the last place
	// looked at.
	kept []workspaceSearchCandidate
	last workspaceSearchCandidate
}

// newWorkspaceSearchNarrowed narrows a search to what its reader's token
// reaches and, of that, what its filter keeps.
func newWorkspaceSearchNarrowed(tiers workspaceSearchTiers, reader wordsReader, filter workspaceSearchFilter) *workspaceSearchNarrowed {
	places := newWorkspaceSearchPlaces(tiers.app)
	tiers.wholeRows = true
	// A small place's own pages, read once (workspace_search_place_pages.go):
	// a match outside them is left out before its place is asked.
	var place map[string]bool
	placeRead := false
	tiers.narrow = func(matches []workspaceSearchCandidate) ([]workspaceSearchCandidate, error) {
		if !placeRead {
			pages, small, err := workspaceSearchPlacePages(tiers.app, tiers.workspaceID, filter)
			if err != nil {
				return nil, err
			}
			if placeRead = true; small {
				place = make(map[string]bool, len(pages))
				for _, page := range pages {
					place[page] = true
				}
			}
		}
		if place != nil {
			matches = slices.DeleteFunc(slices.Clone(matches), func(match workspaceSearchCandidate) bool { return !place[match.PageID] })
		}
		reached, err := reader.keepReached(tiers.app, matches)
		if err != nil {
			return nil, err
		}
		return applyWorkspaceSearchFilterAt(tiers.app, filter, places, reached)
	}
	return &workspaceSearchNarrowed{tiers: tiers, look: workspaceSearchNarrowedLook}
}

// after is up to n of the matches kept after a position, which is where the
// one before it left off, with where a later read goes on and whether more
// may follow: none, with more, when a look kept none.
func (narrowed *workspaceSearchNarrowed) after(position workspaceSearchCandidate, n int) (
	batch []workspaceSearchCandidate, last workspaceSearchCandidate, more bool, err error,
) {
	if len(narrowed.kept) == 0 {
		if narrowed.kept, narrowed.last, more, err = narrowed.tiers.after(position, narrowed.look); err != nil || !more {
			return nil, position, false, err
		}
		if len(narrowed.kept)*4 < narrowed.look {
			narrowed.look = min(narrowed.look*4, workspaceSearchNarrowedMost)
		}
	}
	batch = narrowed.kept[:min(n, len(narrowed.kept))]
	narrowed.kept = narrowed.kept[len(batch):]
	if len(narrowed.kept) == 0 {
		return batch, narrowed.last, true, nil
	}
	return batch, batch[len(batch)-1], true, nil
}

// narrowsPages is whether a filter leaves out matches by the pages they are:
// where they are, who made or last edited them, when, or their content state.
func (filter workspaceSearchFilter) narrowsPages() bool {
	filter.TitleOnly, filter.Sort = false, workspaceSearchSortBest
	if filter.Content == workspaceSearchContentAll {
		filter.Content = workspaceSearchContentActive
	}
	return filter.narrows()
}
