package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// structuralNewBlocks writes the stored records of the blocks a change makes
// a few hundred a statement: written one at a time, each with the statements
// that clear what a block of its ID may have left behind, the blocks of a
// long text held the one write connection several times as long as the
// records themselves take.
//
// Only blocks with nothing else to write wait here: a database, a button and
// a block that keeps a file are written by themselves as before. What waits
// is written before anything reads the page's stored blocks or writes one of
// them otherwise, and at the change's end.
type structuralNewBlocks struct {
	app                                 core.App
	owner, workspaceID, pageID, actorID string
	waiting                             []structuralNewBlock
	// parents are those of the blocks waiting.
	parents map[string]struct{}
}

type structuralNewBlock struct{ id, parentID, position, blockType, content string }

// structuralNewBlocksTogether is how many blocks' records go together.
const structuralNewBlocksTogether = 500

func newStructuralNewBlocks(app core.App, owner, workspaceID, pageID, actorID string) *structuralNewBlocks {
	return &structuralNewBlocks{
		app: app, owner: owner, workspaceID: workspaceID, pageID: pageID, actorID: actorID,
		parents: map[string]struct{}{},
	}
}

// takes says whether a block new to the page can wait to be written with
// others.
func (blocks *structuralNewBlocks) takes(block *graphBlock) bool {
	return block.Type != graphBlockTypeInlineDatabase && block.Type != graphBlockTypeButton &&
		!graphBlockCarriesManagedFileReference(block) && graphBlockKeptFileID(block) == ""
}

func (blocks *structuralNewBlocks) put(block *graphBlock, parentID, position string) error {
	blocks.waiting = append(blocks.waiting, structuralNewBlock{
		id: block.ID, parentID: parentID, position: position, blockType: block.Type, content: string(block.Content),
	})
	blocks.parents[parentID] = struct{}{}
	if len(blocks.waiting) >= structuralNewBlocksTogether {
		return blocks.settle()
	}
	return nil
}

// settleUnder writes what waits when some of it is a parent's.
func (blocks *structuralNewBlocks) settleUnder(parentID string) error {
	if _, waits := blocks.parents[parentID]; !waits {
		return nil
	}
	return blocks.settle()
}

// settle writes the blocks waiting.
func (blocks *structuralNewBlocks) settle() error {
	if len(blocks.waiting) == 0 {
		return nil
	}
	waiting := blocks.waiting
	blocks.waiting, blocks.parents = nil, map[string]struct{}{}
	ids, records := make([]string, len(waiting)), make([][5]string, len(waiting))
	for index, block := range waiting {
		ids[index] = block.id
		records[index] = [5]string{block.id, block.parentID, block.position, block.blockType, block.content}
	}
	encoded, err := json.Marshal(records)
	if err != nil {
		return err
	}
	if _, err := blocks.app.DB().NewQuery(`
		INSERT INTO {{leafen_blocks}}
			([[id]], [[owner]], [[workspace_id]], [[page_id]], [[parent_id]], [[position]], [[type]], [[content]],
			 [[created_by]], [[last_edited_by]], [[created]], [[updated]])
		SELECT json_extract([[each]].[[value]], '$[0]'), {:owner}, {:workspaceId}, {:pageId},
			json_extract([[each]].[[value]], '$[1]'), json_extract([[each]].[[value]], '$[2]'),
			json_extract([[each]].[[value]], '$[3]'), json_extract([[each]].[[value]], '$[4]'),
			{:actorId}, {:actorId}, {:now}, {:now}
		FROM json_each({:blocks}) AS [[each]] WHERE TRUE
		ON CONFLICT ([[id]]) DO UPDATE SET [[parent_id]] = excluded.[[parent_id]],
			[[type]] = excluded.[[type]], [[content]] = excluded.[[content]],
			[[last_edited_by]] = excluded.[[last_edited_by]], [[updated]] = excluded.[[updated]]
	`).Bind(dbx.Params{
		"owner": blocks.owner, "workspaceId": blocks.workspaceID, "pageId": blocks.pageID,
		"actorId": blocks.actorID, "now": time.Now().UTC().UnixMilli(), "blocks": string(encoded),
	}).Execute(); err != nil {
		return err
	}
	if err := clearDatabaseContainerBlocks(blocks.app, ids); err != nil {
		return err
	}
	return deleteProductFileBlockReferences(blocks.app, blocks.workspaceID, blocks.pageID, ids)
}

// clearDatabaseContainerBlocks takes away what the databases of blocks that
// are none now left, as writing each by itself does
// (projectDatabaseContainerBlockChecked).
func clearDatabaseContainerBlocks(app core.App, blockIDs []string) error {
	encoded, err := json.Marshal(blockIDs)
	if err != nil {
		return err
	}
	left := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[value]] FROM json_each({:ids}) AS [[each]]
		WHERE EXISTS (SELECT 1 FROM {{leafen_database_containers}} WHERE [[id]] = [[each]].[[value]])
			OR EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} WHERE [[container_id]] = [[each]].[[value]])
			OR EXISTS (SELECT 1 FROM {{leafen_database_container_views}} WHERE [[container_id]] = [[each]].[[value]])
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&left); err != nil {
		return err
	}
	for _, blockID := range left {
		if err := deleteDatabaseContainerProjection(app, blockID); err != nil {
			return err
		}
	}
	return nil
}
