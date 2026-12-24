package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A copy's documents grow as its blocks are copied: each window adds what it
// copied to them, the blocks and their text, and the page's last window the
// order the blocks stand in, read from the copy's own blocks. Kept whole
// again at every window, checked, and each block placed among the siblings
// copied before it, a page's copy took the square of its length (2026-12-23:
// 10,000 lines took 94 s, thirteen times what 2,000 took).

// copyPageDuplicationDocumentsWindow adds a window's blocks, and at the
// page's last window their order, to the copy's documents.
func copyPageDuplicationDocumentsWindow(
	app core.App,
	job storedPageDuplicationJob,
	item storedPageDuplicationItem,
	blocks []pageDuplicationSourceBlock,
	last bool,
) error {
	documents, err := takePageDuplicationDocuments(app, job.ID, item)
	if err != nil {
		return err
	}
	contents := make([]map[string]any, len(blocks))
	for index, block := range blocks {
		contents[index] = map[string]any{}
		if err := json.Unmarshal([]byte(block.Content), &contents[index]); err != nil {
			return err
		}
	}
	documents.structure.doc.Transact(func(transaction *crdt.Transaction) {
		metadata := transaction.GetMap(ygoBlockMetadataRoot)
		for index, block := range blocks {
			metadata.Set(transaction, block.TargetID, map[string]any{
				"parentId": block.TargetParentID, "type": block.Type, "content": contents[index],
			})
		}
	})
	if documents.source != nil {
		deltas := make([][]crdt.Delta, len(blocks))
		for index, block := range blocks {
			deltas[index] = documents.source.GetText(ygoBlockTextRootPrefix + block.ID).ToDelta()
			// A visitor's copy takes its text as it stands (page_duplication_site_reader.go).
			if !pageDuplicationReadsAsActor(job) {
				deltas[index] = textDeltaAsItStands(deltas[index], false)
			}
		}
		if deltas, err = remapPageDuplicationTextDeltas(app, job.ID, deltas); err != nil {
			return err
		}
		documents.text.doc.Transact(func(transaction *crdt.Transaction) {
			for index, block := range blocks {
				transaction.GetText(ygoBlockTextRootPrefix+block.TargetID).ApplyDelta(transaction, deltas[index])
			}
		})
		if err := documents.text.store(app, ygoCollaborationStream, item.TargetPageID); err != nil {
			return err
		}
	}
	_, placed := pageDuplicationBlockCursor(item)
	if last && placed {
		if err := placePageDuplicationBlocks(app, job, item, documents.structure.doc); err != nil {
			return err
		}
	}
	if err := documents.structure.store(app, ygoStructuralStream, item.TargetPageID); err != nil {
		return err
	}
	if !last {
		keepPageDuplicationDocuments(job.ID, item, documents)
		return nil
	}
	if placed {
		return nil
	}
	// The blocks an earlier version copied are placed already, each as it was
	// copied: all are placed again with the rest.
	document, _, err := loadYgoStructuralDoc(app, item.TargetPageID)
	if err != nil {
		return err
	}
	structure := newPageDuplicationDocument(document)
	if err := placePageDuplicationBlocks(app, job, item, document); err != nil {
		return err
	}
	return structure.store(app, ygoStructuralStream, item.TargetPageID)
}

// placePageDuplicationBlocks gives a copy's structure the order its blocks,
// all copied, stand in under each parent.
func placePageDuplicationBlocks(
	app core.App,
	job storedPageDuplicationJob,
	item storedPageDuplicationItem,
	structure *crdt.Doc,
) error {
	blocks := []struct {
		ID       string `db:"id"`
		ParentID string `db:"parent_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[parent_id]] FROM {{leafen_blocks}} INDEXED BY [[idx_leafen_blocks_page_order]]
		WHERE [[owner]]={:ownerId} AND [[page_id]]={:pageId}
		ORDER BY [[parent_id]],[[position]],[[id]]
	`).Bind(dbx.Params{"ownerId": job.OwnerID, "pageId": item.TargetPageID}).All(&blocks); err != nil {
		return err
	}
	for start := 0; start < len(blocks); {
		parentID, order := blocks[start].ParentID, []any{}
		for ; start < len(blocks) && blocks[start].ParentID == parentID; start++ {
			order = append(order, blocks[start].ID)
		}
		root := blockOrderRoot(parentID)
		placed := structure.GetArray(root).Len()
		structure.Transact(func(transaction *crdt.Transaction) {
			siblings := transaction.GetArray(root)
			if placed > 0 {
				siblings.Delete(transaction, 0, placed)
			}
			siblings.Insert(transaction, 0, order)
		})
	}
	return nil
}

func loadPageDuplicationStructuralDocument(app core.App, pageID string) (*crdt.Doc, error) {
	document, _, err := loadYgoStructuralDoc(app, pageID)
	return document, err
}
