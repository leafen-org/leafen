package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change of a page or a block itself, not of words in it, listed beside the
// words' changes: a page's
// making is "1개의 페이지 블록" — a person's empty page and an
// integration's with its title and lines alike — and a block added under, or
// deleted from, the page or a block lists that page or block too (the page
// "1개의 페이지 블록", a toggle "토글 목록 블록"). A block moved lists
// itself alone, and a page renamed by one maker lists the renaming for their
// adds and deletions in that entry too.

const (
	// pageHistoryItselfMade is the page's making.
	pageHistoryItselfMade = "made"
	// pageHistoryItselfList is a change of the blocks a page or a block holds.
	pageHistoryItselfList = "list"
	// pageHistoryPageBlockType is the page itself as a change's block.
	pageHistoryPageBlockType = "page"
)

// pageHistoryMadeWithin is how long after a page was made its history's
// first version still is its making: a history begun later, for a page made
// before it kept one, made nothing.
const pageHistoryMadeWithin = time.Minute

// pageHistoryItselfMerged is a merged change's Itself: words changed in either
// read as the words', and a making stays the making.
func pageHistoryItselfMerged(kept, merged string) string {
	switch {
	case kept == "" || merged == "":
		return ""
	case kept == pageHistoryItselfMade || merged == pageHistoryItselfMade:
		return pageHistoryItselfMade
	}
	return kept
}

// listChanges are the page and blocks whose list of blocks a version's
// structure deltas changed by adding blocks under them (added) or deleting
// blocks from them (deleted); a block made or deleted by the version itself
// is listed by its own change. The version's changes take added before its
// blocks' own and deleted after them, so newest first a person's deletion
// lists the page above the block deleted; an integration's lists the block
// above the page, and a person's the other way, so its deleted go with
// added.
func (reader pageHistoryChangeReader) listChanges(
	deltas []pageHistoryGraphDelta, version int, connectionKind string,
) (added, deleted []pageHistoryChangeWire, err error) {
	addedTo, deletedFrom := map[string]bool{}, map[string]bool{}
	own := map[string]bool{}
	for _, delta := range deltas {
		before, existed, err := reader.spanAt(delta.BlockID, version-1)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case delta.Deleted:
			own[delta.BlockID] = true
			if !existed {
				continue
			}
			// A database taken off the page lists the page already
			// (blockChanges).
			content := map[string]any{}
			_ = json.Unmarshal([]byte(before.Content), &content)
			_, database, err := pageHistoryDatabaseOf(reader.app, delta.BlockID, structuralBlockMetadata{Type: before.Type, Content: content})
			if err != nil {
				return nil, nil, err
			}
			if !database {
				deletedFrom[before.ParentID] = true
			}
		case !existed:
			own[delta.BlockID] = true
			addedTo[delta.ParentID] = true
		}
	}
	cards := func(parents map[string]bool) ([]pageHistoryChangeWire, error) {
		ids := make([]string, 0, len(parents))
		for id := range parents {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		changes := []pageHistoryChangeWire{}
		for _, id := range ids {
			if id == "" {
				changes = append(changes, pageHistoryChangeWire{
					Kind: pageHistoryChangePageEdited, BlockID: reader.pageID, BlockType: pageHistoryPageBlockType, Itself: pageHistoryItselfList,
				})
				continue
			}
			if own[id] {
				continue
			}
			span, found, err := reader.spanAt(id, version)
			if err != nil {
				return nil, err
			}
			if found {
				changes = append(changes, pageHistoryChangeWire{
					Kind: pageHistoryChangeEdited, BlockID: id, BlockType: span.Type, Itself: pageHistoryItselfList,
				})
			}
		}
		return changes, nil
	}
	if added, err = cards(addedTo); err != nil {
		return nil, nil, err
	}
	deleted, err = cards(deletedFrom)
	if connectionKind == "integration" {
		added, deleted = append(added, deleted...), nil
	}
	return added, deleted, err
}

// withPageHistoryMaking adds a page's making to changes listed newest first
// that reach its history's first version, above the changes the call that
// made it wrote with it — an integration's page made with its title and
// lines.
func withPageHistoryMaking(
	app core.App, pageID string, first storedPageHistoryVersion, changes []pageHistoryChangeWire,
) ([]pageHistoryChangeWire, error) {
	if first.VersionCursor != 0 || first.Source != pageHistoryVersionBaseline || first.ActorID == "" {
		return changes, nil
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return changes, nil
	}
	if err != nil {
		return nil, err
	}
	if time.UnixMilli(first.CreatedAt).Sub(page.GetDateTime("created").Time()) > pageHistoryMadeWithin {
		return changes, nil
	}
	// Its maker as the history names them (page_history_kept_actors.go).
	named := []storedPageHistoryVersion{first}
	if err := namePageHistoryKeptActors(app, pageID, named); err != nil {
		return nil, err
	}
	first = named[0]
	made := pageHistoryChangeWire{
		VersionID: first.ID, ActorID: first.ActorID, CreatedAt: first.CreatedAt,
		ConnectionName: first.ConnectionName, ConnectionKind: pageHistoryConnectionKind(first.ConnectionID),
		Kind: pageHistoryChangePageEdited, BlockID: pageID, BlockType: pageHistoryPageBlockType, Itself: pageHistoryItselfMade,
	}
	at := sort.Search(len(changes), func(index int) bool { return changes[index].CreatedAt <= made.CreatedAt })
	return append(changes[:at:at], append([]pageHistoryChangeWire{made}, changes[at:]...)...), nil
}
