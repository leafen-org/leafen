package app

import (
	"maps"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The words a block, or the page's name, held after each change, asked for
// with words=true by a version preview whose entry more than one maker
// changed: the preview writes each added word in the color of who added
// it and strikes each removed one in the color of who took it out, two makers'
// words within one block too (a person's and an integration's words apart
// in one line, and an integration's word struck in the person's color who
// removed it). A range
// of versions by one maker needs none, its marks all that maker's.

// pageHistoryChangeNames reports a change that wrote the page's name: a
// renaming, or the page's making.
func pageHistoryChangeNames(change pageHistoryChangeWire) bool {
	return change.Kind == pageHistoryChangeRenamed || change.Itself == pageHistoryItselfMade
}

// pageHistoryMakerKey is who made a version, as its color goes: an
// integration by its own name, anyone else by their account (an agent's
// changes too), as the history's entries color them.
func pageHistoryMakerKey(actorID, connectionName, connectionID string) string {
	if pageHistoryConnectionKind(connectionID) == "integration" {
		return "integration:" + connectionName
	}
	return actorID
}

// fillPageHistoryChangeWords puts on each listed change of a block's words or
// of the page's name, of the versions from low through through, what they
// read as after it, as their reader reads them, when the whole range asked
// for, from since through newest, has more than one maker.
func fillPageHistoryChangeWords(
	app core.App, readerID, pageID string, start, low, through, since, newest int, changes []pageHistoryChangeWire,
) error {
	versions := []storedPageHistoryVersion{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[version_cursor]],[[actor_id]],[[connection_name]],[[connection_id]]
		FROM {{leafen_page_history_versions}}
		WHERE [[page_id]]={:pageId} AND [[version_cursor]]>={:since} AND [[version_cursor]]<={:newest}
		ORDER BY [[version_cursor]]
	`).Bind(dbx.Params{"pageId": pageID, "since": since, "newest": newest}).All(&versions); err != nil {
		return err
	}
	makers := map[string]bool{}
	cursors := map[string]int{}
	for _, version := range versions {
		makers[pageHistoryMakerKey(version.ActorID, version.ConnectionName, version.ConnectionID)] = true
		if version.VersionCursor <= through {
			cursors[version.ID] = version.VersionCursor
		}
	}
	if len(makers) < 2 {
		return nil
	}
	// The listed changes of words or of the name, by their version.
	wanted := map[int][]int{}
	first := -1
	for index, change := range changes {
		words := pageHistoryChangeNames(change) || (change.BlockID != "" && !change.Deleted && change.Itself == "" &&
			(change.Kind == pageHistoryChangeEdited || change.Kind == pageHistoryChangeTypeChanged))
		cursor, known := cursors[change.VersionID]
		if !words || !known {
			continue
		}
		wanted[cursor] = append(wanted[cursor], index)
		if first < 0 || cursor < first {
			first = cursor
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	from := max(first-1, start)
	state, err := materializePageHistoryParts(app, pageID, from, pageHistoryReplayText)
	if err != nil {
		return err
	}
	events, err := loadPageHistoryEvents(app, pageID, from, through)
	if err != nil {
		return err
	}
	// The words of the blocks, each once as its reader reads it.
	blocks := pageHistorySnapshotResponse{}
	blockAt := []int{}
	apply := func(cursor int) error {
		for _, index := range wanted[cursor] {
			change := changes[index]
			if pageHistoryChangeNames(change) {
				// The name as a version's preview reads it.
				named := pageHistorySnapshotResponse{Title: titleThenAsRead(app, readerCloser(app, readerID), pageID, state.Page.Title, state.Page.TitleSpans), Values: maps.Clone(state.Page.Values)}
				pageHistoryAsRead(app, readerID, &named)
				changes[index].Words = &pageHistoryChangeWordsWire{Content: []byte("{}"), PlainText: named.Title}
				continue
			}
			runs := pageHistoryBlockTextRuns(state.Collaboration, change.BlockID)
			plain := pageHistoryTextRunsText(runs)
			// A block whose words aren't its text (an equation's, a file's
			// name) keeps none here.
			if plain == "" {
				continue
			}
			rich, err := encodePageHistoryTextRuns(runs)
			if err != nil {
				return err
			}
			blocks.Blocks = append(blocks.Blocks, pageHistoryBlockWire{
				ID: change.BlockID, Type: change.BlockType,
				Content: []byte(pageHistoryContentWithRich("{}", rich, plain)), PlainText: plain,
			})
			blockAt = append(blockAt, index)
		}
		return nil
	}
	if from >= first {
		if err := apply(from); err != nil {
			return err
		}
	}
	for _, event := range events {
		switch event.Kind {
		case pageHistoryEventRestore, pageHistoryEventRewrite:
			// These versions keep their whole state; replay starts at them.
			if state, err = materializePageHistoryParts(app, pageID, event.VersionCursor, pageHistoryReplayText); err != nil {
				return err
			}
		case pageHistoryEventGraph:
			// Structure changes no text.
		default:
			if err := applyPageHistoryEvent(&state, event); err != nil {
				return err
			}
		}
		if err := apply(event.VersionCursor); err != nil {
			return err
		}
	}
	pageHistoryAsRead(app, readerID, &blocks)
	for position, index := range blockAt {
		block := blocks.Blocks[position]
		changes[index].Words = &pageHistoryChangeWordsWire{Content: block.Content, PlainText: block.PlainText}
	}
	return nil
}
