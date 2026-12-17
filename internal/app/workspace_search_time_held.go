package app

import "sort"

// A time sort's walk of few rows (workspaceSearchTimeWalkFrom) reads them
// once, in order, and goes on from what it read: read again for each look of
// the walk, every row was asked again, and a search of two rare words, few
// rows each but most of them of the pages holding one, read them two and
// three times over (2026-12-13).

// workspaceSearchTimeRow is a page the walk reads: its ID, title, time as
// stored and index row.
type workspaceSearchTimeRow struct {
	ID    string `db:"id"`
	Title string `db:"title"`
	At    string `db:"at"`
	Row   int64  `db:"row"`
}

// workspaceSearchTimeHeld is every page a walk of few rows reads, in order,
// read once.
type workspaceSearchTimeHeld struct {
	read bool
	rows []workspaceSearchTimeRow
	// places are the rows' places as the walk orders them (keep).
	places []workspaceSearchCandidate
}

// after is a walk's after (workspaceSearchTimeWalk.after) from the rows it read.
func (held *workspaceSearchTimeHeld) after(walk workspaceSearchTimeWalk, position workspaceSearchCandidate, n int) (
	kept []workspaceSearchCandidate, last workspaceSearchCandidate, more bool, err error,
) {
	if !held.read {
		if held.rows, err = walk.read(workspaceSearchCandidate{}, workspaceSearchTimeWalkFrom+1); err != nil {
			return nil, position, false, err
		}
		held.read = true
		held.places = make([]workspaceSearchCandidate, 0, len(held.rows))
		for _, row := range held.rows {
			held.places = append(held.places, walk.place(row))
		}
	}
	// The rows after a position, as the walk reads them after it: by their
	// times, then their IDs.
	from := 0
	if position.PageID != "" {
		from = sort.Search(len(held.places), func(index int) bool {
			return workspaceSearchBefore(position, held.places[index], false)
		})
	}
	to := min(len(held.rows), from+n)
	kept, last = walk.keep(held.rows[from:to], position)
	return kept, last, to < len(held.rows), nil
}

// place is a row's place in the walk's order: its time, or the time less for
// newest first, then its page.
func (walk workspaceSearchTimeWalk) place(row workspaceSearchTimeRow) workspaceSearchCandidate {
	moment := workspaceSearchPageTime(row.At)
	if walk.newest {
		moment = -moment
	}
	return workspaceSearchCandidate{PageID: row.ID, Score: moment}
}

// keep keeps, of rows read after a position, those listed by them
// (workspaceSearchTimeBeyond.listedAs) that a search keeping to titles keeps,
// each with its tier (workspaceSearchCandidate.Row), and the last read.
func (walk workspaceSearchTimeWalk) keep(rows []workspaceSearchTimeRow, position workspaceSearchCandidate) (
	kept []workspaceSearchCandidate, last workspaceSearchCandidate,
) {
	last = position
	kept = make([]workspaceSearchCandidate, 0, len(rows))
	for _, row := range rows {
		last = walk.place(row)
		tier, found := walk.beyond.listedAs(row.Row, row.ID, row.Title)
		if !found {
			continue
		}
		candidate := last
		candidate.Row = workspaceSearchTitleScore(row.Title, walk.query, walk.keywords, walk.titleOnly)
		if tier >= 0 {
			candidate.Row = tier
		}
		if walk.titleOnly && !workspaceSearchTitleOnlyTier(candidate.Row) {
			continue
		}
		kept = append(kept, candidate)
	}
	return kept, last
}
