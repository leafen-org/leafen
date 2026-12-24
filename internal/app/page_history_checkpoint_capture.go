package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// capturePageHistoryCheckpoint keeps a page as it is now — its state, its
// blocks, its documents and its databases — as its history's checkpoint at
// versionCursor.
func capturePageHistoryCheckpoint(app core.App, pageID string, versionCursor int, documents *pageHistoryDocuments) error {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return err
	}
	return capturePageHistoryCheckpointOf(app, page, versionCursor, documents)
}

// capturePageHistoryCheckpointOf keeps the page its caller read, as it is
// now, as the checkpoint at versionCursor; nothing it does writes the page.
func capturePageHistoryCheckpointOf(app core.App, page *core.Record, versionCursor int, documents *pageHistoryDocuments) error {
	pageID := page.Id
	state, err := pageHistoryPageStateFor(app, page)
	if err != nil {
		return err
	}
	pageJSON, err := json.Marshal(state)
	if err != nil {
		return err
	}
	storedBlocks := []storedPageHistoryBlockState{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[parent_id]],[[position]],[[type]],[[content]],[[created]],[[updated]]
		FROM {{leafen_blocks}} WHERE [[page_id]]={:pageId}
		ORDER BY [[parent_id]],[[position]],[[id]]
	`).Bind(dbx.Params{"pageId": pageID}).All(&storedBlocks); err != nil {
		return err
	}
	blocks := make([]pageHistoryBlockState, len(storedBlocks))
	for index, block := range storedBlocks {
		blocks[index] = pageHistoryBlockState{
			ID: block.ID, ParentID: block.ParentID, Position: block.Position,
			Type: block.Type, Content: json.RawMessage(block.Content),
			CreatedAt: block.CreatedAt, UpdatedAt: block.UpdatedAt,
		}
	}
	// The page's documents as they encode themselves, without what was
	// deleted (encodedYgoState): kept as stored, a checkpoint taken after most
	// of a page was deleted held all it had ever held, which every replay
	// from it read again (2026-11-18).
	collaboration, collaborationState, _, err := documents.read(app, ygoCollaborationStream, pageID)
	if err != nil {
		return err
	}
	collaborationState = encodedYgoState(collaboration, collaborationState)
	for index := range blocks {
		blocks[index].PlainText = collaboration.GetText(ygoBlockTextRootPrefix + blocks[index].ID).ToString()
	}
	blocksJSON, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	structural, structuralState, structuralFound, err := documents.checkedState(app, ygoStructuralStream, pageID)
	if err != nil {
		return err
	}
	if !structuralFound {
		if err := seedStructuralGraphDocument(app, pageID, structural); err != nil {
			return err
		}
	}
	structuralState = encodedYgoState(structural, structuralState)
	databases, err := pageHistoryDatabasesOf(app, page)
	if err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_page_history_checkpoints}}
			([[workspace_id]],[[page_id]],[[version_cursor]],[[page_json]],[[blocks_json]],[[structural_state]],[[collaboration_state]],[[databases_json]],[[created_at]])
		VALUES ({:workspaceId},{:pageId},{:versionCursor},{:pageJSON},{:blocksJSON},{:structuralState},{:collaborationState},{:databases},{:createdAt})
		ON CONFLICT ([[page_id]],[[version_cursor]]) DO NOTHING
	`).Bind(dbx.Params{
		"workspaceId": page.GetString("workspace"), "pageId": pageID, "versionCursor": versionCursor,
		"pageJSON": packPageHistoryText(string(pageJSON)), "blocksJSON": packPageHistoryText(string(blocksJSON)),
		"structuralState":    packPageHistory(structuralState),
		"collaborationState": packPageHistory(collaborationState), "databases": packPageHistoryText(databases),
		"createdAt": time.Now().UTC().UnixMilli(),
	}).Execute()
	if err != nil {
		return err
	}
	if err := holdPageHistoryCheckpointFiles(app, page, pageJSON, []byte(databases), blocks); err != nil {
		return err
	}
	return documents.took(result, err, pageID, versionCursor, string(blocksJSON), collaboration)
}

// pageHistoryRecordReader reads a page's record on first asking and gives
// that again after.
func pageHistoryRecordReader(app core.App, pageID string) func() (*core.Record, error) {
	var page *core.Record
	return func() (*core.Record, error) {
		if page != nil {
			return page, nil
		}
		read, err := app.FindRecordById(pagesCollection, pageID)
		if err == nil {
			page = read
		}
		return read, err
	}
}
