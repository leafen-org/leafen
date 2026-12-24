package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// followGoneBlocks gives each block that came after one the change moved or
// deleted the block it follows now. The history keeps the page's order as each
// block's predecessor, and a version's snapshot follows those links from the
// first block: a block left naming one that went elsewhere cut the snapshot
// off there, so moving a block to its parent's end hid the rest of the page
// from the version's preview. Blocks whose places finish doesn't read are
// found by the links themselves.
func (capture *pageHistoryGraphCapture) followGoneBlocks(
	app core.App, pageID string,
	current map[string]pageHistoryProjectionBlock, desiredAfter map[string]string,
) error {
	gone := make([]string, 0, len(capture.changedIDs)+len(capture.deletedIDs))
	for id := range capture.changedIDs {
		gone = append(gone, id)
	}
	if capture.placed != nil {
		gone = append(gone, capture.placed.ids...)
	}
	for id := range capture.deletedIDs {
		gone = append(gone, id)
	}
	if len(gone) == 0 {
		return nil
	}
	encoded, err := json.Marshal(gone)
	if err != nil {
		return err
	}
	followers := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[block_id]] FROM {{leafen_page_history_block_spans}}
		INDEXED BY [[idx_leafen_page_history_block_spans_successor]]
		WHERE [[page_id]]={:pageId} AND [[after_id]] IN (SELECT [[value]] FROM json_each({:gone}))
			AND [[valid_through]] IS NULL
	`).Bind(dbx.Params{"pageId": pageID, "gone": string(encoded)}).Column(&followers); err != nil {
		return err
	}
	placed := make([]string, 0, len(followers))
	for _, id := range followers {
		if _, known := desiredAfter[id]; known {
			continue
		}
		if _, deleted := capture.deletedIDs[id]; deleted {
			if _, recreated := current[id]; !recreated {
				continue
			}
		}
		placed = append(placed, id)
	}
	blocks, err := pageHistoryBlocksInPlace(app, pageID, placed)
	if err != nil {
		return err
	}
	for _, block := range blocks {
		current[block.ID], desiredAfter[block.ID] = block.pageHistoryProjectionBlock, block.BeforeID
	}
	return nil
}

// placeWritten gives each block the change wrote, and each its write placed
// again, the block before it, and the blocks beside those theirs. With the
// ones that came after a block now elsewhere (followGoneBlocks) these are the
// only links of the page's order a change alters: every other block keeps its
// stored place, and so the block before it. Read with all of its parent's
// blocks and their open spans, a change of 50 lines anywhere but at the end of
// a page of 10,000 read them all, as each turn of a workspace moving in does
// (2026-12-21: 5.7 GB in 200 turns, a third of what the server took in; read
// around the change, 0.09 GB, the history the same version for version).
func (capture *pageHistoryGraphCapture) placeWritten(
	app core.App, pageID string,
	current map[string]pageHistoryProjectionBlock, desiredAfter map[string]string,
) error {
	named := map[string]struct{}{}
	reading := make([]string, 0, len(capture.changedIDs)+len(capture.placed.ids))
	read := func(id string) {
		if _, known := named[id]; !known && id != "" {
			named[id] = struct{}{}
			reading = append(reading, id)
		}
	}
	for id := range capture.changedIDs {
		read(id)
	}
	for _, id := range capture.placed.ids {
		read(id)
	}
	for range 2 {
		blocks, err := pageHistoryBlocksInPlace(app, pageID, reading)
		if err != nil {
			return err
		}
		reading = reading[:0]
		for _, block := range blocks {
			current[block.ID], desiredAfter[block.ID] = block.pageHistoryProjectionBlock, block.BeforeID
			read(block.BeforeID)
			read(block.NextID)
		}
	}
	return nil
}

// pageHistoryPlacedBlock is a block with the blocks before and after it in
// the page's order, "" for none.
type pageHistoryPlacedBlock struct {
	pageHistoryProjectionBlock
	BeforeID string `db:"before_id"`
	NextID   string `db:"next_id"`
}

// pageHistoryBlocksInPlace reads the named blocks the page holds, each
// between its neighbors: those beside it under its parent, else the last
// block before its parent's and the first after them.
func pageHistoryBlocksInPlace(app core.App, pageID string, ids []string) ([]pageHistoryPlacedBlock, error) {
	blocks := []pageHistoryPlacedBlock{}
	if len(ids) == 0 {
		return blocks, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	beside := `(SELECT [[id]] FROM {{leafen_blocks}} WHERE ` + pageHistoryBlockOwnerSQL + ` AND [[page_id]]={:pageId} AND `
	err = app.DB().NewQuery(`
		SELECT [[block]].[[id]],[[block]].[[parent_id]],[[block]].[[position]],[[block]].[[type]],[[block]].[[content]],
			[[block]].[[created]],[[block]].[[updated]],
			COALESCE(` + beside + `[[parent_id]]=[[block]].[[parent_id]]
					AND ([[position]],[[id]])<([[block]].[[position]],[[block]].[[id]])
				ORDER BY [[position]] DESC,[[id]] DESC LIMIT 1),
				` + beside + `[[parent_id]]<[[block]].[[parent_id]]
				ORDER BY [[parent_id]] DESC,[[position]] DESC,[[id]] DESC LIMIT 1), '') AS [[before_id]],
			COALESCE(` + beside + `[[parent_id]]=[[block]].[[parent_id]]
					AND ([[position]],[[id]])>([[block]].[[position]],[[block]].[[id]])
				ORDER BY [[position]],[[id]] LIMIT 1),
				` + beside + `[[parent_id]]>[[block]].[[parent_id]]
				ORDER BY [[parent_id]],[[position]],[[id]] LIMIT 1), '') AS [[next_id]]
		FROM (SELECT DISTINCT [[value]] FROM json_each({:ids})) AS [[named]]
		CROSS JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]]=[[named]].[[value]]
		WHERE +[[block]].[[page_id]]={:pageId}
	`).Bind(dbx.Params{"pageId": pageID, "ids": string(encoded)}).All(&blocks)
	return blocks, err
}

// changedSuffix reads a parent's blocks the change touched when they are its
// last ones — blocks added at its end, as each turn of a long import adds
// them — with the block before them, so the blocks before those, whose places
// stay, aren't read again (2026-10-15: every block of the parent read on each
// turn, at 15,000 blocks a tenth of the import's time); suffix false
// otherwise, and when none of them is there.
func (capture *pageHistoryGraphCapture) changedSuffix(
	app core.App, pageID, parentID string,
) ([]pageHistoryProjectionBlock, string, bool, error) {
	ids := make([]string, 0, len(capture.changedIDs))
	for id := range capture.changedIDs {
		ids = append(ids, id)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, "", false, err
	}
	params := dbx.Params{"pageId": pageID, "parentId": parentID, "ids": string(encoded)}
	blocks := []pageHistoryProjectionBlock{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[parent_id]],[[position]],[[type]],[[content]],[[created]],[[updated]]
		FROM {{leafen_blocks}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND +[[page_id]]={:pageId} AND +[[parent_id]]={:parentId}
		ORDER BY [[position]],[[id]]
	`).Bind(params).All(&blocks); err != nil || len(blocks) == 0 {
		return nil, "", false, err
	}
	params["position"], params["id"] = blocks[0].Position, blocks[0].ID
	var later int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_blocks}} WHERE ` + pageHistoryBlockOwnerSQL + ` AND [[page_id]]={:pageId}
			AND [[parent_id]]={:parentId} AND ([[position]],[[id]])>({:position},{:id})
			AND [[id]] NOT IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(params).Row(&later); err != nil || later != 0 {
		return nil, "", false, err
	}
	before := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_blocks}} WHERE ` + pageHistoryBlockOwnerSQL + ` AND [[page_id]]={:pageId}
			AND [[parent_id]]={:parentId} AND [[id]] NOT IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[position]] DESC,[[id]] DESC LIMIT 1
	`).Bind(params).Column(&before); err != nil {
		return nil, "", false, err
	}
	if len(before) == 1 {
		return blocks, before[0], true, nil
	}
	predecessor, err := pageHistoryPredecessorBeforeParent(app, pageID, parentID)
	return blocks, predecessor, err == nil, err
}
