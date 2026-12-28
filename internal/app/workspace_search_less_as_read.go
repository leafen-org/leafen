package app

import "slices"

// A page the index says holds every keyword may hold only some of them as
// the search's reader reads it, the others standing on it in the line of a
// sub-page closed to them (workspace_search_reader.go). Left out of the pages
// holding every keyword and listed nowhere else, it told its reader what the
// sub-page's title says: with a word nothing holds in place of the title's,
// the page is found among those matching some. So it is listed there too,
// where such a word lists it (2026-12-28).

// workspaceSearchLessRead is a ranked search's pages holding less as they
// are read, read once: by the tier each is listed in, in their rows' order.
type workspaceSearchLessRead struct {
	read  bool
	pages map[int64][]workspaceSearchApartPage
}

// workspaceSearchLessBatch is how many pages holding every keyword one look
// reads the closed lines of.
const workspaceSearchLessBatch = 1000

// lessAsRead is, of the pages holding every keyword by the index — as
// written or by their forms — those on which the search's reader reads only
// some, listed in a tier of the pages matching some. A search comes to those
// tiers past every page asked here. A page whose words are apart is among
// that tier's rows already, by its title.
func (tiers workspaceSearchTiers) lessAsRead(tier int64) ([]workspaceSearchApartPage, error) {
	less := tiers.less
	if less.read {
		return less.pages[tier], nil
	}
	defer tiers.rows.timed()()
	less.read, less.pages = true, map[int64][]workspaceSearchApartPage{}
	written, err := tiers.rows.rows(tiers.match.Every)
	if err != nil {
		return nil, err
	}
	every := written
	if tiers.match.FormLoose != "" {
		forms, err := tiers.rows.rows(tiers.match.FormLoose)
		if err != nil {
			return nil, err
		}
		every = workspaceSearchRowsEither(written, forms)
	}
	for rows := range slices.Chunk(every, workspaceSearchLessBatch) {
		pages, err := tiers.rowsPages(rows)
		if err != nil {
			return nil, err
		}
		lines, err := tiers.closedLinesOn(pages)
		if err != nil {
			return nil, err
		}
		for _, page := range pages {
			closed, holds := lines[page.PageID]
			if !holds {
				continue
			}
			read, err := tiers.reading.readAs(tiers.app, page.PageID, closed)
			if err != nil {
				return nil, err
			}
			keywords := tiers.reading.keywords
			if read.Deleted || !workspaceSearchRowsHas(written, page.Row) && keywords.matchPageForms(read.Title, read.Body) {
				continue
			}
			if stands := keywords.someTierOf(read); stands != 0 {
				less.pages[stands] = append(less.pages[stands], workspaceSearchApartPage{PageID: page.PageID, Row: page.Row, Title: page.Title})
			}
		}
	}
	return less.pages[tier], nil
}

// closedLinesOn is, of pages the index found, those the search's reader may
// find that hold the line of a sub-page closed to them, with those sub-pages
// (workspaceSearchClosedLines).
func (tiers workspaceSearchTiers) closedLinesOn(pages []workspaceSearchTierRow) (map[string]map[string]bool, error) {
	ids := make([]string, 0, len(pages))
	for _, page := range pages {
		ids = append(ids, page.PageID)
	}
	hidden, err := tiers.reading.closed.hidden(tiers.app, ids)
	if err != nil {
		return nil, err
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return hidden[id] })
	lines, err := workspaceSearchClosedLines(tiers.app, tiers.reading.reader, tiers.workspaceID, ids)
	if err != nil || len(lines) == 0 {
		return nil, err
	}
	holding := make([]string, 0, len(lines))
	for id := range lines {
		holding = append(holding, id)
	}
	open, err := tiers.reading.reader.opens(tiers.app, holding)
	if err != nil {
		return nil, err
	}
	for _, id := range holding {
		if !open[id] {
			delete(lines, id)
		}
	}
	return lines, nil
}

// someTierOf is the tier of the pages matching some keywords by their words
// that a page stands in as it is read, or 0 for one holding every keyword or
// none.
func (keywords workspaceSearchKeywords) someTierOf(read searchPageProjection) int64 {
	if all, some := keywords.matchPage(read.Title, read.Body); all || !some {
		return 0
	}
	if _, titled := keywords.match(read.Title); titled {
		return workspaceSearchTierSomeTitle
	}
	return workspaceSearchTierSome
}
