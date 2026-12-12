package app

// A page the index finds holding a joined run as words side by side may hold
// them across a line's end (workspace_search_line_phrases.go): its lines are
// read to tell, but only for the pages a window of results reaches — the
// joined body tier's, and the body tier's that are among them — so one search
// reads the text of about as many pages as it shows, whatever number of pages
// hold the run. A page that doesn't hold them in a line stands with the
// others of the body tier, as before.

// joinedHeldRows are those of rows, pages of the joined body tier, that hold
// every joined run: by their title or in a line.
func (tiers workspaceSearchTiers) joinedHeldRows(joined *workspaceSearchJoinedRead, rows []workspaceSearchTierRow) ([]workspaceSearchTierRow, error) {
	pages := make([]string, 0, len(rows))
	for _, row := range rows {
		pages = append(pages, row.PageID)
	}
	if err := tiers.joinedHeld(joined, pages); err != nil {
		return nil, err
	}
	kept := rows[:0:0]
	for _, row := range rows {
		if joined.held[row.PageID] {
			kept = append(kept, row)
		}
	}
	return kept, nil
}

// joinedHeld tells, for those of pages in the joined body tier not told yet,
// whether each holds every joined run (joined.held): by its title, or in a
// line of the rows the index found it holding the run in, each run's lines
// read for all of them at once.
func (tiers workspaceSearchTiers) joinedHeld(joined *workspaceSearchJoinedRead, pages []string) error {
	open := []string{}
	holding := map[string]bool{}
	for _, page := range pages {
		if _, told := joined.held[page]; joined.bodies[page] && !told && !holding[page] {
			open = append(open, page)
			holding[page] = true
		}
	}
	for index := range tiers.match.Joined {
		rows := []workspaceSearchFoundRow{}
		for _, page := range open {
			if holding[page] && !joined.titled[index][page] {
				rows = append(rows, joined.lines[page][index]...)
			}
		}
		if len(rows) == 0 {
			continue
		}
		inLine, err := workspaceSearchRowsHoldInALine(tiers.app, rows, tiers.match.Keywords.joinedLinePhrases(index), true)
		if err != nil {
			return err
		}
		for _, page := range open {
			if holding[page] && !joined.titled[index][page] && !inLine[page] {
				holding[page] = false
			}
		}
	}
	for _, page := range open {
		joined.held[page] = holding[page]
	}
	return nil
}
