package app

import (
	"bytes"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Bringing back a page's version changes the blocks the page holds now
// only as far as the version differs: a block the version holds as
// it stands keeps its ID, when and by whom it was made and last changed; one
// whose words it changes keeps its ID and its making, and takes the restore
// as its last change, by the person restoring; one the page added since
// goes; one deleted since comes back as a changed one
// (page_history_restore_returning_blocks.go). Writing every block anew
// made each one, unchanged ones too, made and last changed by the person
// bringing the version back at that moment, in its menu and the Notion-compatible
// API (2026-12-02). A block that stands now — under the same parent, of the
// same kind, with the same content and text as the version has it — keeps its
// record, and who a move kept by name beside it; one the version changes
// keeps when and by whom it was made. Every block takes its place among its
// siblings from the version.

// pageHistoryUnchangedBlocks are the IDs of the version's blocks the page
// holds now as the version has them, its texts read from current, the page's
// text document before the restore (nil for none, all texts empty).
func pageHistoryUnchangedBlocks(
	app core.App, pageID string, current *crdt.Doc, target pageHistoryMaterializedState, blocks []pageHistoryBlockWire,
) (map[string]bool, error) {
	rows := []struct {
		ID       string `db:"id"`
		ParentID string `db:"parent_id"`
		Type     string `db:"type"`
		Content  string `db:"content"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[parent_id]], [[type]], [[content]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"pageId": pageID}).All(&rows); err != nil {
		return nil, err
	}
	stands := make(map[string]int, len(rows))
	for index, row := range rows {
		stands[row.ID] = index
	}
	unchanged := map[string]bool{}
	for _, block := range blocks {
		index, found := stands[block.ID]
		if !found {
			continue
		}
		row := rows[index]
		if row.ParentID != block.ParentID || row.Type != block.Type || !sameBlockContent(row.Content, block.Content) {
			continue
		}
		same, err := samePageHistoryBlockText(current, target.Collaboration, block.ID)
		if err != nil {
			return nil, err
		}
		if same {
			unchanged[block.ID] = true
		}
	}
	return unchanged, nil
}

// sameBlockContent says whether two block contents hold the same JSON, keys
// in any order.
func sameBlockContent(stored string, version json.RawMessage) bool {
	var left, right any
	if json.Unmarshal([]byte(stored), &left) != nil || json.Unmarshal(version, &right) != nil {
		return false
	}
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

// samePageHistoryBlockText says whether a block's text, with its formatting,
// mentions and equations, reads the same in both documents.
func samePageHistoryBlockText(current, version *crdt.Doc, blockID string) (bool, error) {
	text := func(doc *crdt.Doc) (string, error) {
		if doc == nil {
			return encodePageHistoryTextRuns([]pageHistoryTextRun{})
		}
		return encodePageHistoryTextRuns(pageHistoryBlockTextRuns(doc, blockID))
	}
	now, err := text(current)
	if err != nil {
		return false, err
	}
	then, err := text(version)
	return err == nil && now == then, err
}

// pageHistoryBlocksGone are the page's blocks the version doesn't hold.
func pageHistoryBlocksGone(currentIDs []string, blocks []pageHistoryBlockWire) []string {
	held := make(map[string]bool, len(blocks))
	for _, block := range blocks {
		held[block.ID] = true
	}
	gone := make([]string, 0, len(currentIDs))
	for _, id := range currentIDs {
		if !held[id] {
			gone = append(gone, id)
		}
	}
	return gone
}

// placePageHistoryBlock puts a block where the version has it among its
// siblings.
func placePageHistoryBlock(app core.App, pageID string, block pageHistoryBlockWire) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_blocks}} SET [[position]] = {:position} WHERE [[id]] = {:id} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"position": block.Position, "id": block.ID, "pageId": pageID}).Execute()
	return err
}
