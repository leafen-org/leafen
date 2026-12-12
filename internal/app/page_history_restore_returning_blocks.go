package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A block a page's version holds that was deleted since comes back with its
// making: a line deleted after the version comes back made when and by whom
// it first was, last changed at the restore by the person restoring, as a
// block whose words the version changes. Its record went with it, so it came back made then by the
// person restoring. Who made it and when are read from the trash entry it
// went to through Leafen's Notion API, which kept them from its record
// (recordRecoverableBlockTrashMakers), or else from the page's history: when,
// as its first span kept its record's time, and who, as that span's version
// names them when it is its maker's own edit (pageBlockFirstMade's rule). A
// block made before a history begun anew and deleted in the editor has no
// maker on record and names the person restoring, made when its first span
// says.

// pageHistoryReturningMakers are who made, and when, each of the version's
// blocks the page doesn't hold now; standing are the IDs it holds.
func pageHistoryReturningMakers(
	app core.App, workspaceID, pageID string, standing []string, blocks []pageHistoryBlockWire,
) (map[string]pageBlockMaker, error) {
	held := make(map[string]bool, len(standing))
	for _, id := range standing {
		held[id] = true
	}
	returning := map[string]pageBlockMaker{}
	ids := []string{}
	for _, block := range blocks {
		if !held[block.ID] {
			returning[block.ID] = pageBlockMaker{}
			ids = append(ids, block.ID)
		}
	}
	if len(ids) == 0 {
		return returning, nil
	}
	if err := pageHistoryReturningTrashMakers(app, workspaceID, pageID, ids, returning); err != nil {
		return nil, err
	}
	return returning, pageHistoryFirstMakers(app, pageID, ids, returning)
}

// pageHistoryFirstMakers fills in, for the returning blocks whose maker or
// time no trash entry kept, those the page's history first has: when, as
// their first span kept their record's time, and who, as that span's version
// names them when it is its maker's own edit.
func pageHistoryFirstMakers(app core.App, pageID string, ids []string, returning map[string]pageBlockMaker) error {
	for _, id := range ids {
		made := returning[id]
		if made.ActorID != "" && made.At != 0 {
			continue
		}
		first := struct {
			ActorID string `db:"actor_id"`
			Made    int64  `db:"made"`
			Source  string `db:"source"`
			Cursor  int    `db:"version_cursor"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[version]].[[actor_id]], [[span]].[[created_at]] AS [[made]], [[version]].[[source]], [[version]].[[version_cursor]]
			FROM {{leafen_page_history_block_spans}} [[span]]
			JOIN {{leafen_page_history_versions}} [[version]]
				ON [[version]].[[page_id]] = [[span]].[[page_id]] AND [[version]].[[version_cursor]] = [[span]].[[valid_from]]
			WHERE [[span]].[[page_id]] = {:pageId} AND [[span]].[[block_id]] = {:blockId}
			ORDER BY [[span]].[[valid_from]] ASC LIMIT 1
		`).Bind(dbx.Params{"pageId": pageID, "blockId": id}).One(&first); errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return err
		}
		if made.At == 0 {
			made.At = first.Made
		}
		if made.ActorID == "" && first.ActorID != "" && (first.Source != pageHistoryVersionBaseline || first.Cursor == 0) &&
			first.Source != pageHistoryVersionCommentMarks {
			made.ActorID = first.ActorID
		}
		returning[id] = made
	}
	return nil
}

// pageHistoryReturningTrashMakers fills in, from the page's trash entries
// holding them, who made the returning blocks and when.
func pageHistoryReturningTrashMakers(
	app core.App, workspaceID, pageID string, ids []string, returning map[string]pageBlockMaker,
) error {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows := []storedRecoverableBlockTrash{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[tombstone]].[[root_block_id]],[[tombstone]].[[owner_id]],[[tombstone]].[[workspace_id]],
			[[tombstone]].[[page_id]],[[tombstone]].[[parent_id]],[[tombstone]].[[predecessor_id]],
			[[tombstone]].[[successor_id]],[[tombstone]].[[snapshot_json]],[[tombstone]].[[block_count]],
			[[tombstone]].[[byte_size]],[[tombstone]].[[deleted_by]],[[tombstone]].[[deleted_at]],
			[[tombstone]].[[expires_at]]
		FROM {{leafen_block_trash_tombstone_blocks}} AS [[held]]
		CROSS JOIN {{leafen_block_trash_tombstones}} AS [[tombstone]]
			ON [[tombstone]].[[root_block_id]] = [[held]].[[root_block_id]]
		WHERE [[held]].[[block_id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND [[tombstone]].[[workspace_id]] = {:workspaceId} AND [[tombstone]].[[page_id]] = {:pageId}
		ORDER BY [[tombstone]].[[deleted_at]], [[tombstone]].[[root_block_id]]
	`).Bind(dbx.Params{"ids": string(encoded), "workspaceId": workspaceID, "pageId": pageID}).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		// An entry that can't be read tells nothing, as its restore would refuse it.
		snapshot, err := parseRecoverableBlockTrashSnapshot(row)
		if err != nil {
			continue
		}
		for _, block := range snapshot.Blocks {
			made, back := returning[block.ID]
			if !back || block.CreatedBy == "" {
				continue
			}
			made.ActorID = block.CreatedBy
			if made.At == 0 {
				made.At = block.Created
			}
			returning[block.ID] = made
		}
	}
	return nil
}

// keepPageHistoryReturningMaker gives a block brought back who made it and
// when, where they are known; its last change stays the restore's.
func keepPageHistoryReturningMaker(app core.App, pageID, blockID string, made pageBlockMaker) error {
	if made.ActorID == "" && made.At == 0 {
		return nil
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_blocks}} SET
			[[created_by]] = CASE WHEN {:by} != '' THEN {:by} ELSE [[created_by]] END,
			[[created]] = CASE WHEN {:at} > 0 THEN {:at} ELSE [[created]] END
		WHERE [[id]] = {:id} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"by": made.ActorID, "at": made.At, "id": blockID, "pageId": pageID}).Execute()
	return err
}

// A version's changes reverted (/history/{v}/revert) bring a block they
// deleted back the same way: the change writes it as a new block, which named
// the person reverting as its maker, then.

// pageHistoryRevertReturningMakers are who made, and when, the blocks a
// revert's operations write that the page doesn't hold now, read before the
// change takes them out of the trash.
func pageHistoryRevertReturningMakers(
	app core.App, workspaceID, pageID string, operations []graphOperation,
) (map[string]pageBlockMaker, error) {
	standing := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId}`).
		Bind(dbx.Params{"pageId": pageID}).Column(&standing); err != nil {
		return nil, err
	}
	written := []pageHistoryBlockWire{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil {
			written = append(written, pageHistoryBlockWire{ID: operation.Block.ID})
		}
	}
	return pageHistoryReturningMakers(app, workspaceID, pageID, standing, written)
}

// keepingPageHistoryReturningMakers runs a revert's last step after giving
// the blocks it brought back their making (*returning, read as it planned).
func keepingPageHistoryReturningMakers(
	pageID string, returning *map[string]pageBlockMaker, next func(core.App, pageAuthorization, *crdt.Doc) error,
) func(core.App, pageAuthorization, *crdt.Doc) error {
	return func(app core.App, authorization pageAuthorization, structural *crdt.Doc) error {
		for id, made := range *returning {
			if err := keepPageHistoryReturningMaker(app, pageID, id, made); err != nil {
				return err
			}
		}
		return next(app, authorization, structural)
	}
}
