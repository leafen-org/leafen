package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A new synced copy shows an original of its own page's workspace only: no
// menu offers a synced block of what was pasted from another workspace's
// page, blocks or a link to a block, and the API refuses a synced_from
// naming a block of another workspace (notionUnreachableBlockTarget).
// The two workspaces' people and access differ, and one block would be
// changed from both. The app's menus offer none (pastedSyncedCopy.ts
// syncsHere); every content change that writes a copy — the app's editor,
// the API, an agent's MCP call, the public API's blocks and Markdown — is
// held to the same here, the writer told what to do instead.
//
// A copy its page already shows such an original through is kept, as is one
// a page carries into another workspace
// (page_workspace_move_synced_copies.go): a page copied, restored or moved
// there, or written before this was refused. Its page may write it again,
// duplicate it beside it, or bring it back once deleted — an undo, a version
// restored — the page's history naming the block with that original.

// refuseSyncedCopiesAcrossWorkspaces refuses the synced copies a change
// writes naming an original — a synced block, or a page whose body a copy
// shows — of another workspace than the page's.
func refuseSyncedCopiesAcrossWorkspaces(app core.App, pageID string, operations []graphOperation) error {
	here := ""
	for index, operation := range operations {
		block := operation.Block
		if operation.Kind != graphOperationKindUpsertBlock || block == nil || block.Type != graphBlockTypeSyncedBlock {
			continue
		}
		content := struct {
			Original string `json:"syncedBlockId"`
		}{}
		if json.Unmarshal(block.Content, &content) != nil {
			continue
		}
		original := strings.TrimSpace(content.Original)
		if original == "" || original == syncedBlockSourceless {
			continue
		}
		if here == "" {
			if _, err := queryRow(app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": pageID}), &here); err != nil || here == "" {
				return err
			}
		}
		origin := struct {
			Workspace string `db:"workspace"`
			Kind      string `db:"kind"`
		}{}
		found, err := queryOne(app.DB().NewQuery(`
			SELECT [[workspace_id]] AS [[workspace]], 'block' AS [[kind]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}
			UNION ALL
			SELECT [[workspace]], 'page' AS [[kind]] FROM {{leafen_pages}} WHERE [[id]] = {:id}
			LIMIT 1
		`).Bind(dbx.Params{"id": original}), &origin)
		if err != nil {
			return err
		}
		if !found || origin.Workspace == here {
			continue
		}
		kept, err := syncedOriginalKeptOnPage(app, pageID, block.ID, original)
		if err != nil {
			return err
		}
		if kept {
			continue
		}
		return graphRefused(errorCodeGraphReferenceInvalid, notionUnreachableBlockTarget,
			"operations[%d].block.content.syncedBlockId %q is a %s of another workspace, and a synced copy shows only "+
				"an original of its own page's workspace: make the copy on a page of that workspace, or write "+
				"the blocks here as blocks of their own, not synced", index, original, origin.Kind)
	}
	return nil
}

// syncedOriginalKeptOnPage reports whether the page already shows an
// original through a synced copy: one on it now, or this block, which named
// it on the page before and comes back.
func syncedOriginalKeptOnPage(app core.App, pageID, blockID, original string) (bool, error) {
	var kept int
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_blocks}}
			WHERE [[page_id]] = {:page} AND [[type]] = 'synced_block' AND ` + syncedBlockOriginalSQL + ` = {:original})
		OR EXISTS (SELECT 1 FROM {{leafen_page_history_block_spans}}
			WHERE [[page_id]] = {:page} AND [[block_id]] = {:block} AND [[type]] = 'synced_block'
				AND json_valid([[content]]) AND json_extract([[content]], '$.syncedBlockId') = {:original})
	`).Bind(dbx.Params{"page": pageID, "block": blockID, "original": original}).Row(&kept)
	return kept == 1, err
}
