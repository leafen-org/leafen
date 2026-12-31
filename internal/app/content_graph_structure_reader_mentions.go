package app

import (
	"bytes"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A page's structure document keeps each block's own content — a caption, a
// table's cells, a page link's title, a database's name — as its graph does,
// and a change of it carries that content whole. So what goes out of it to
// someone reading the page — its changes, for a copy catching up, and an
// archive's structure — goes as they read the page's graph
// (graphBlockAsRead): a page or database mention they can't open in marks, a
// page link closed to them without its title and icon. The structs keep
// their places and lengths, so a copy that takes the changes stands where
// the page's structure does, and a block of it written back takes its titles
// again, as one read from the graph does (restoreGraphWriteAsStored).

// structurePageNames are the keys of a block's content that names a page or
// a database: a mention's, a page link's, and the name a linked database's
// page was made with.
var structurePageNames = [][]byte{[]byte("mention"), []byte("childPageId"), []byte("pageId"), []byte("generatedPageTitle")}

// structureNamesPages reports whether an update of a page's structure may
// name a page or a database, read from its bytes without decoding it: most
// changes name none, and go as they are.
func structureNamesPages(update []byte) bool {
	for _, name := range structurePageNames {
		if bytes.Contains(update, name) {
			return true
		}
	}
	return false
}

// structureBlocksAsRead passes each block's content an update of a page's
// structure carries through read, as a block of the page's graph. The update
// itself comes back when read changed none.
func structureBlocksAsRead(update []byte, pageID string, read func(block map[string]any) bool) ([]byte, error) {
	return crdt.RewriteValuesV1(update, func(value any) (any, bool) {
		metadata, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}
		content, ok := metadata["content"].(map[string]any)
		if !ok {
			return nil, false
		}
		return value, read(map[string]any{"type": metadata["type"], "pageId": pageID, "content": content})
	})
}

// structureStepsRead passes each button an update of a page's structure
// carries through read — as its reader reads its steps (settingsSight.block),
// or an archive keeps them —, which says whether it changed any.
func structureStepsRead(update []byte, pageID string, read func(block map[string]any) (bool, error)) ([]byte, error) {
	if !bytes.Contains(update, []byte(buttonBlockStepsKey)) {
		return update, nil
	}
	var failed error
	shown, err := structureBlocksAsRead(update, pageID, func(block map[string]any) bool {
		changed, err := read(block)
		if err != nil && failed == nil {
			failed = err
		}
		return changed
	})
	if failed != nil {
		return nil, failed
	}
	return shown, err
}

// structureChangesAsRead puts the updates of a page's structure that go out
// to readerID as they read the page. The pages they name are worked out
// together first (mention_closer_learning.go), and an update is written
// again only when it names one closed to them.
func structureChangesAsRead(app core.App, readerID, pageID string, updates [][]byte) error {
	sight := newSettingsSight(app, readerID)
	for index, update := range updates {
		shown, err := structureStepsRead(update, pageID, func(block map[string]any) (bool, error) { return sight.block(pageID, block) })
		if err != nil {
			return err
		}
		updates[index] = shown
	}
	named := make([][]mentionTarget, len(updates))
	var failed error
	for index, update := range updates {
		if !structureNamesPages(update) {
			continue
		}
		named[index] = mentionTargetsAsked(func(closer func() searchMentionCloser) {
			if _, err := structureBlocksAsRead(update, pageID, func(block map[string]any) bool {
				graphBlockAsReadWithName(app)(block, closer)
				return false
			}); err != nil {
				failed = err
			}
		})
		if failed != nil {
			return failed
		}
	}
	targets := slices.Concat(named...)
	if len(targets) == 0 {
		return nil
	}
	closes := pageReader(readerID).closesKnowing(app, targets)
	for index, update := range updates {
		if !slices.ContainsFunc(named[index], func(target mentionTarget) bool {
			return closes(target.mention, target.id) != mentionOpens
		}) {
			continue
		}
		read, err := structureAsRead(update, pageID, closes, graphBlockAsReadWithName(app))
		if err != nil {
			return err
		}
		updates[index] = read
	}
	return nil
}

// structureAsRead is an update of a page's structure with what its reader
// can't open marked by mark — graphBlockAsRead, or archiveBlockAsRead for an
// archive — in each block that names it. One that names nothing closed goes
// as it is.
func structureAsRead(
	update []byte, pageID string, closes searchMentionCloser, mark func(map[string]any, func() searchMentionCloser),
) ([]byte, error) {
	if !structureNamesPages(update) {
		return update, nil
	}
	return structureBlocksAsRead(update, pageID, func(block map[string]any) bool {
		closed := false
		mark(block, notingClosed(func() searchMentionCloser { return closes }, &closed))
		return closed
	})
}

// notingClosed is a reader's closer that notes in closed whether it was
// asked of anything the reader can't open.
func notingClosed(closer func() searchMentionCloser, closed *bool) func() searchMentionCloser {
	return func() searchMentionCloser {
		closes := closer()
		return func(mention, targetID string) mentionReach {
			reach := closes(mention, targetID)
			*closed = *closed || reach != mentionOpens
			return reach
		}
	}
}
