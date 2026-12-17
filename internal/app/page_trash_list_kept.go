package app

import (
	"container/list"
	"context"
	"strconv"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The trash's lines are read whole for their order (readTrashLines): where a
// line stands depends on when the page it went with went there and how deep
// it sits, so even the first window reads every line. They are kept for the
// windows after it, for the reader, the workspace and its content as it is —
// its revision, which a page, a database's row, a database, a permission,
// the trash's records and the 30 days' holds moving moves
// (workspace_content_revision_trash_schema.go,
// page_deletion_hold_revision_schema.go) — for a minute
// at most, so a change in what the reader may see that moves no revision
// holds no longer than that. Each window read every line again, and the
// time of each grew with the trash (2026-12-14: 143 windows of a trash of
// 14,000 lines, about two seconds each on NAS-class hardware). Whether the
// reader may bring a page line back, and the titles, are still read for the
// window's lines alone, each time (trashLinesWindow, nameTrashPageLines).

const (
	// trashLinesKeptFor is how long a reader's lines are kept.
	trashLinesKeptFor = time.Minute
	// trashLinesKeptBytes is how much the kept lines hold, one reader's a
	// quarter at most.
	trashLinesKeptBytes = 64 << 20
)

type keptTrashLines struct {
	key     string
	entries []trashLineEntry
	kinds   trashLineKinds
	at      time.Time
	bytes   int
}

var trashLinesKept = struct {
	sync.Mutex
	byKey map[string]*list.Element
	order *list.List
	bytes int
}{byKey: map[string]*list.Element{}, order: list.New()}

// readTrashLinesKept is readTrashLines, the lines kept from the reader's
// last read of the same trash when there is one.
func readTrashLinesKept(ctx context.Context, app core.App, principalID, workspaceID string) ([]trashLineEntry, trashLineKinds, error) {
	if _, err := authorizeWorkspaceReader(app, principalID, workspaceID); err != nil {
		return nil, trashLineKinds{}, err
	}
	// Read before the lines: a change while they are read moves it past
	// what they are kept under.
	revision, err := workspaceContentRevision(app, workspaceID)
	if err != nil {
		return nil, trashLineKinds{}, err
	}
	key := principalID + "\x00" + workspaceID + "\x00" + strconv.FormatInt(revision, 10)
	if kept := keptTrashLinesOf(key, time.Now()); kept != nil {
		return kept.entries, kept.kinds, nil
	}
	entries, kinds, err := readTrashLines(ctx, app, principalID, workspaceID)
	if err != nil {
		return nil, kinds, err
	}
	keepTrashLines(&keptTrashLines{key: key, entries: entries, kinds: kinds, at: time.Now()})
	return entries, kinds, nil
}

func keptTrashLinesOf(key string, now time.Time) *keptTrashLines {
	trashLinesKept.Lock()
	defer trashLinesKept.Unlock()
	element, ok := trashLinesKept.byKey[key]
	if !ok {
		return nil
	}
	kept := element.Value.(*keptTrashLines)
	if now.Sub(kept.at) > trashLinesKeptFor {
		forgetTrashLines(element)
		return nil
	}
	return kept
}

func keepTrashLines(kept *keptTrashLines) {
	for _, entry := range kept.entries {
		line := entry.line
		kept.bytes += 96 + len(line.ID) + len(line.Title) + len(line.TrashedAt) + len(line.ParentID) +
			len(line.LastEditedBy) + len(line.TrashedWithPageID) + len(entry.root)
	}
	kept.bytes += 48 * (len(kept.kinds.pages) + len(kept.kinds.databasePages))
	if kept.bytes > trashLinesKeptBytes/4 {
		return
	}
	trashLinesKept.Lock()
	defer trashLinesKept.Unlock()
	if element, ok := trashLinesKept.byKey[kept.key]; ok {
		forgetTrashLines(element)
	}
	trashLinesKept.byKey[kept.key] = trashLinesKept.order.PushFront(kept)
	trashLinesKept.bytes += kept.bytes
	for trashLinesKept.bytes > trashLinesKeptBytes {
		forgetTrashLines(trashLinesKept.order.Back())
	}
}

// forgetTrashLines lets kept lines go; the caller holds the lock.
func forgetTrashLines(element *list.Element) {
	kept := element.Value.(*keptTrashLines)
	trashLinesKept.order.Remove(element)
	delete(trashLinesKept.byKey, kept.key)
	trashLinesKept.bytes -= kept.bytes
}
