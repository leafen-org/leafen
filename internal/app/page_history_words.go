package app

import (
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The words and name a page held at each minute of its history that changed
// them, oldest first: an organization's content search (eDiscovery) hands
// them over beside the page as it stands now, so words written over — while
// a legal hold kept the page, too — are in its file with when and by whom.
// A minute, as the page's version history lists its entries by default,
// gives typing one entry a minute, not one for every few letters.

// PageWordsVersion is a page as one minute of its history left it: its name
// and its blocks' words in their order, one block a line.
type PageWordsVersion struct {
	VersionID     string
	VersionCursor int
	CreatedAt     int64
	ActorIDs      []string
	Connections   []string
	Title         string
	Text          string
	// Links are where its words linked to.
	Links []EvidenceLink
	// Current is the minute whose words the page holds now: the history's
	// last, read to its end.
	Current bool
}

// PageWordsVersions reads at most limit versions of a page's history after
// the version after (-1 from its start) — no more than one replay applies
// (pageHistoryMaxReplayEvents) — and gives each minute of them whose words
// or name differ from the minute before. next is the last version read,
// done once none is left. A read ends on a minute's last version, so a
// minute is split between two reads only when it alone is longer than one.
func PageWordsVersions(app core.App, pageID string, after, limit int) ([]PageWordsVersion, int, bool, error) {
	limit = min(max(limit, 1), pageHistoryMaxReplayEvents)
	start, err := pageHistoryStartCursor(app, pageID)
	if err != nil {
		return nil, after, false, err
	}
	rows := []storedPageHistoryVersion{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[version_cursor]],[[actor_id]],[[created_at]],[[connection_name]],[[connection_id]]
		FROM {{leafen_page_history_versions}}
		WHERE [[page_id]]={:pageId} AND [[version_cursor]]>{:after} AND [[version_cursor]]>={:start}
		ORDER BY [[version_cursor]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"pageId": pageID, "after": after, "start": start, "limit": limit,
	}).All(&rows); err != nil {
		return nil, after, false, err
	}
	if len(rows) == 0 {
		return nil, after, true, nil
	}
	done := len(rows) < limit
	if !done {
		// The last minute read may go on past the read: it waits for the next.
		last := pageWordsMinute(rows[len(rows)-1].CreatedAt)
		cut := len(rows)
		for cut > 0 && pageWordsMinute(rows[cut-1].CreatedAt) == last {
			cut--
		}
		if cut > 0 {
			rows = rows[:cut]
		}
	}
	base := after
	if after < start {
		base = rows[0].VersionCursor
	}
	state, err := materializePageHistoryParts(app, pageID, base, pageHistoryReplayText)
	if err != nil {
		return nil, after, false, err
	}
	previous := PageWordsVersion{}
	if after >= start {
		if err = previous.readAt(app, pageID, base, &state); err != nil {
			return nil, after, false, err
		}
	}
	events, err := loadPageHistoryEvents(app, pageID, base, rows[len(rows)-1].VersionCursor)
	if err != nil {
		return nil, after, false, err
	}
	found := []PageWordsVersion{}
	minute, latest := PageWordsVersion{}, PageWordsVersion{}
	for index, row := range rows {
		for len(events) > 0 && events[0].VersionCursor <= row.VersionCursor {
			event := events[0]
			events = events[1:]
			switch event.Kind {
			case pageHistoryEventRestore, pageHistoryEventRewrite:
				// These versions keep their whole state; the replay starts again at them.
				if state, err = materializePageHistoryParts(app, pageID, event.VersionCursor, pageHistoryReplayText); err != nil {
					return nil, after, false, err
				}
			case pageHistoryEventGraph:
				// Structure changes no words; the blocks' order is read at the minute's end.
			default:
				if err := applyPageHistoryEvent(&state, event); err != nil {
					return nil, after, false, err
				}
			}
		}
		if !slices.Contains(minute.ActorIDs, row.ActorID) && row.ActorID != "" {
			minute.ActorIDs = append(minute.ActorIDs, row.ActorID)
		}
		if row.ConnectionName != "" && !slices.Contains(minute.Connections, row.ConnectionName) {
			minute.Connections = append(minute.Connections, row.ConnectionName)
		}
		if index+1 < len(rows) && pageWordsMinute(rows[index+1].CreatedAt) == pageWordsMinute(row.CreatedAt) {
			continue
		}
		minute.VersionID, minute.VersionCursor, minute.CreatedAt = row.ID, row.VersionCursor, row.CreatedAt
		if err = minute.readAt(app, pageID, row.VersionCursor, &state); err != nil {
			return nil, after, false, err
		}
		changed := !minute.saysAs(previous)
		latest = minute
		if changed {
			found = append(found, minute)
		}
		previous = minute
		minute = PageWordsVersion{}
	}
	// Read to the history's end, the minute found last holds the words the
	// page holds now: the last minute's.
	if last := len(found) - 1; done && last >= 0 && found[last].saysAs(latest) {
		found[last].Current = true
	}
	return found, rows[len(rows)-1].VersionCursor, done, nil
}

func pageWordsMinute(at int64) int64 { return at / 60_000 }

// saysAs says whether two versions have the page's name, words and links the
// same: an address changed under the same words is a change of what it said.
func (words PageWordsVersion) saysAs(other PageWordsVersion) bool {
	return words.Title == other.Title && words.Text == other.Text && slices.Equal(words.Links, other.Links)
}

// readAt reads the page's name and its blocks' words and links at a version:
// the blocks standing then, in their order, each block's words a line.
func (words *PageWordsVersion) readAt(app core.App, pageID string, version int, state *pageHistoryMaterializedState) error {
	blocks := []struct {
		ID     string `db:"block_id"`
		Parent string `db:"parent_id"`
		After  string `db:"after_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[span]].[[block_id]],[[span]].[[parent_id]],[[span]].[[after_id]]
		FROM {{leafen_page_history_block_spans}} [[span]]
		WHERE [[span]].[[page_id]]={:pageId} AND ` + pageHistorySpanStands("[[span]]") + `
	`).Bind(dbx.Params{"pageId": pageID, "versionCursor": version}).All(&blocks); err != nil {
		return err
	}
	// Each parent's blocks along their links: the one after none first.
	next := map[string]map[string]string{}
	all := map[string]bool{}
	for _, block := range blocks {
		if next[block.Parent] == nil {
			next[block.Parent] = map[string]string{}
		}
		next[block.Parent][block.After] = block.ID
		all[block.ID] = true
	}
	lines, links, line := []string{}, []EvidenceLink{}, 0
	say := func(id string) {
		runs := pageHistoryBlockTextRuns(state.Collaboration, id)
		if text := pageHistoryTextRunsText(runs); text != "" {
			lines = append(lines, text)
			links = append(links, evidenceRunLinks(runs, line)...)
			line += strings.Count(text, "\n") + 1
		}
	}
	seen := map[string]bool{}
	var walk func(parent string)
	walk = func(parent string) {
		for id, ok := next[parent][""]; ok && !seen[id]; id, ok = next[parent][id] {
			seen[id] = true
			say(id)
			walk(id)
		}
	}
	walk("")
	// A block its links don't reach still has its words said, after the rest.
	left := []string{}
	for id := range all {
		if !seen[id] {
			left = append(left, id)
		}
	}
	slices.Sort(left)
	for _, id := range left {
		say(id)
	}
	words.Title, words.Text, words.Links = state.Page.Title, strings.Join(lines, "\n"), links
	return nil
}
