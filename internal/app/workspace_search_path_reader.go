package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The paths a search finds pages by (workspace_search_path.go), as its reader
// reads them. A title above a page finds it for those the title opens to
// alone, and a page holds its own words less those its reader can't read on
// it: a page shared from under a closed one was found by the closed one's
// title, and told its reader what that title said (2026-12-28).

// opensAbove is, of places standing above others, those whose titles the
// reader reads there: a person a page they may open from a link, one search
// keeps out of its results too, as the path over a page names it; an agent
// one its token reaches besides.
func (reader wordsReader) opensAbove(app core.App, placeIDs []string) (map[string]bool, error) {
	open, err := openablePageIDs(app, reader.principalID, placeIDs)
	if err != nil || reader.token == nil {
		return open, err
	}
	return mcpAuthorityKeepReached(app, *reader.token, open)
}

// pathStandings is how pages listed by their paths stand as the search's
// reader reads them: the tier each is found in by its path, that of the pages
// holding some keywords by their own words when its path gives it none they
// lack, or 0, found by nothing the reader reads. The titles above them are
// judged as they are asked, each once: where two thousand pages with others
// under them were titled with a word, judging each for twenty results took a
// search of it twice as long.
func (tiers workspaceSearchTiers) pathStandings(pageIDs []string) (map[string]int64, error) {
	path, err := tiers.pathMatches()
	if err != nil {
		return nil, err
	}
	over := make(map[string][]string, len(pageIDs))
	asked := []string{}
	for _, id := range pageIDs {
		if !path.listed[id] {
			continue
		}
		over[id] = path.titledOver(id)
		for _, titled := range over[id] {
			if !path.judged[titled] {
				path.judged[titled] = true
				asked = append(asked, titled)
			}
		}
	}
	if len(asked) > 0 {
		open, err := tiers.reading.reader.opensAbove(tiers.app, asked)
		if err != nil {
			return nil, err
		}
		for _, id := range asked {
			if open[id] {
				path.opened[id] = path.titled[id]
			}
		}
	}
	standings := make(map[string]int64, len(over))
	for id, titles := range over {
		above, own, units := uint64(0), path.own[id], path.units
		for _, titled := range titles {
			above |= path.opened[titled]
		}
		switch {
		case (above|own)&units.every == units.every:
			standings[id] = workspaceSearchTierPath
		case tiers.bySomePath(above, own):
			standings[id] = workspaceSearchTierSomePath
		// A title holds the last number typed as the start of a word too.
		case tiers.match.Some != "" && units.some(own|path.titled[id]) != 0 && (own|path.titled[id])&units.phrases == units.phrases:
			standings[id] = workspaceSearchTierSome
			if units.some(path.titled[id]) != 0 {
				standings[id] = workspaceSearchTierSomeTitle
			}
		}
	}
	return standings, nil
}

// titlesHidden tells, of places holding others, the titled ones certainly
// closed to the search's reader, all at once (workspace_search_hidden.go), as
// others' private pages mostly are: nothing is listed for a title of theirs.
// The rest are judged as pages under them are listed (pathStandings). hidden
// holds each place told once, false for one that may be open.
func (tiers workspaceSearchTiers) titlesHidden(titled map[string]uint64, placeIDs []string, hidden map[string]bool) error {
	asked := []string{}
	for _, id := range placeIDs {
		if _, told := hidden[id]; !told && titled[id] != 0 {
			hidden[id] = false
			asked = append(asked, id)
		}
	}
	if len(asked) == 0 {
		return nil
	}
	closed, err := tiers.reading.closed.hidden(tiers.app, asked)
	for id := range closed {
		hidden[id] = true
	}
	return err
}

// titledOver is the titled places above a place, by every way it is reached.
func (path *workspaceSearchPathRead) titledOver(placeID string) []string {
	titled, seen, climb := []string{}, map[string]bool{placeID: true}, []string{placeID}
	for len(climb) > 0 {
		place := climb[len(climb)-1]
		climb = climb[:len(climb)-1]
		for _, above := range path.from[place] {
			if seen[above] {
				continue
			}
			seen[above] = true
			if path.titled[above] != 0 {
				titled = append(titled, above)
			}
			climb = append(climb, above)
		}
	}
	return titled
}

// bySomePath is whether a page whose path holds the keywords of above and
// whose own words those of own is found by its path holding some of them: its
// own words hold none.
func (tiers workspaceSearchTiers) bySomePath(above, own uint64) bool {
	units := tiers.path.units
	some := units.some(above)
	return tiers.match.Some != "" && units.some(own) == 0 && some != 0 && some&units.phrases == units.phrases
}

// ownAsRead leaves, of the keywords the index says the pages found under
// others hold themselves, those their reader reads on them: not one only the
// line of a sub-page closed to them holds (workspaceSearchClosedLines), nor
// one of a name they read the page without (namesRead).
func (tiers workspaceSearchTiers) ownAsRead(path *workspaceSearchPathRead) error {
	ids := make([]string, 0, len(path.own))
	for id, held := range path.own {
		if held != 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	reading, keywords := tiers.reading, tiers.match.Keywords
	names := reading.namesRead(tiers.app, ids)
	closed, err := workspaceSearchClosedLines(tiers.app, reading.reader, tiers.workspaceID, ids)
	if err != nil {
		return err
	}
	for id := range names {
		if closed[id] == nil {
			closed[id] = map[string]bool{}
		}
	}
	for id, lines := range closed {
		read, err := workspaceSearchReadAs(tiers.app, tiers.workspaceID, id, lines)
		if err != nil {
			return err
		}
		title := read.Title
		if name, otherwise := names[id]; otherwise {
			title = name
		}
		path.titled[id] &= keywords.unitsHeld(title, "", path.units.whole)
		held := path.units.some(path.own[id])
		path.own[id] &= keywords.unitsHeld(title, read.Body, path.units.whole)
		if held != 0 && path.units.some(path.own[id]) == 0 {
			path.unread[id] = true
		}
	}
	return nil
}

// unitsHeld is the keywords a page's title and body hold, a bit each, the
// phrases first and then the words, as the index holds them a unit each
// (workspaceSearchMatch.LooseTerms), and past them the words held whole, each
// at the unit whole names.
func (keywords workspaceSearchKeywords) unitsHeld(title, body string, whole map[int]int) uint64 {
	texts := []workspaceSearchText{readWorkspaceSearchText(title, true)}
	if body != "" {
		for line := range strings.SplitSeq(body, "\n") {
			texts = append(texts, readWorkspaceSearchText(line, false))
		}
	}
	held := uint64(0)
	for _, text := range texts {
		for unit, phrase := range keywords.Phrases {
			if text.holdsPhrase(phrase) {
				held |= 1 << unit
			}
		}
		for index, word := range keywords.Words {
			unit := len(keywords.Phrases) + index
			if keywords.heldIn(text, index) {
				held |= 1 << unit
			}
			if at, wholly := whole[unit]; wholly && (text.holdsWordWhole(word) || text.holdsSomeMorpheme(keywords.morphemesOf(index))) {
				held |= 1 << at
			}
		}
	}
	return held
}
