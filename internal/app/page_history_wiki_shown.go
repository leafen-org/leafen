package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's turn into a wiki, or back, changes how its body holds its
// sub-pages — by their own blocks, or by the wiki's links to them — and not
// that it holds them. Its history shows a version's sub-pages the same way on
// either side of the turn, by the page: the preview of the version that made
// it a wiki read as all of them deleted, in red, over the same pages added
// (2026-12-23). The wiki's database is the wiki, which its page's body never
// shows, so a version on the other side of the turn from the page is drawn
// without it.

// subPageOfBlock is the sub-page a block holds, "" for one that holds none.
func subPageOfBlock(id, blockType string, content json.RawMessage) string {
	fields := struct {
		PageID string `json:"childPageId"`
		Marked bool   `json:"wikiPage"`
	}{}
	if blockType != graphBlockTypeChildPage && blockType != graphBlockTypeLinkToPage || json.Unmarshal(content, &fields) != nil {
		return ""
	}
	if blockType == graphBlockTypeChildPage && fields.PageID == id || blockType == graphBlockTypeLinkToPage && fields.Marked {
		return fields.PageID
	}
	return ""
}

// pageHistoryShownBlocks are a preview's blocks as it draws them: a wiki's
// links to its pages as those pages' blocks, and without the database of a
// wiki on the other side of the page's turn.
func pageHistoryShownBlocks(
	app core.App, pageID string, version storedPageHistoryVersion, held *pageHistoryVersionHeld, blocks []pageHistoryBlockWire,
) ([]pageHistoryBlockWire, error) {
	shown := make([]pageHistoryBlockWire, 0, len(blocks))
	for _, block := range blocks {
		if block.Type == graphBlockTypeInlineDatabase && block.ParentID == "" {
			// Read for a window past the first only where a database stands in it.
			if held == nil {
				read, err := readPageHistoryVersionHeld(app, pageID, version.VersionCursor, version.CreatedAt)
				if err != nil {
					return nil, err
				}
				held = &read
			}
			if held.turnedWikiDatabase(block.ID) {
				continue
			}
		}
		if childID := subPageOfBlock(block.ID, block.Type, block.Content); childID != "" && childID != block.ID {
			block.ID, block.Type, block.Content = childID, graphBlockTypeChildPage, childPageBlockContent(childID)
		}
		shown = append(shown, block)
	}
	return shown, nil
}

// withoutWikiLinkSwaps leaves out of a version's block changes those that only
// swapped a sub-page's block for the wiki's link to it, or back.
func (reader pageHistoryChangeReader) withoutWikiLinkSwaps(deltas []pageHistoryGraphDelta, version int) ([]pageHistoryGraphDelta, error) {
	made, gone := map[string]string{}, map[string]string{}
	for _, delta := range deltas {
		if !delta.Deleted {
			if pageID := subPageOfBlock(delta.BlockID, delta.Type, delta.Content); pageID != "" {
				made[pageID] = delta.BlockID
			}
			continue
		}
		before, existed, err := reader.spanAt(delta.BlockID, version-1)
		if err != nil {
			return nil, err
		}
		if existed {
			if pageID := subPageOfBlock(delta.BlockID, before.Type, json.RawMessage(before.Content)); pageID != "" {
				gone[pageID] = delta.BlockID
			}
		}
	}
	swapped := map[string]bool{}
	for pageID, blockID := range made {
		if was, found := gone[pageID]; found && was != blockID {
			swapped[blockID], swapped[was] = true, true
		}
	}
	if len(swapped) == 0 {
		return deltas, nil
	}
	kept := make([]pageHistoryGraphDelta, 0, len(deltas))
	for _, delta := range deltas {
		if !swapped[delta.BlockID] {
			kept = append(kept, delta)
		}
	}
	return kept, nil
}
