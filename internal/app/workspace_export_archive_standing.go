package app

import (
	"maps"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A Leafen archive a person exports holds what stands, whoever exports it: it
// is a file to hand on, and what was deleted from a page is read by its page
// history alone, by whom that opens to. So a page's documents go without the
// words, mentions and blocks deleted from them, and the undo history of
// deleted blocks stays out (2026-12-30: a person who may only view a page,
// refused its history, read in its archive the words as they were before each
// edit and the paragraphs since deleted).
//
// What the trash holds goes on coming with it — pages, databases, templates
// and deleted properties: they come back as they were. A database an agent, a
// program or its data source's menu put there is kept as a deleted block, and
// so is one that went inside such a block, and each goes as that block alone,
// without the words around it. The values of a deleted property, which no one
// reads before it is brought back, go to whoever may bring it back.
//
// It is taken out as the export reads its items, at the one moment they are of
// (workspace_export_moment.go): what stands then may be gone as the file is
// written. A move to another server carries all of it (whole), as a backup does.

// whole is whether the export holds what was deleted too: a move's, and one
// of another format, which writes what stands.
func (payload workspaceExportJobPayload) whole() bool {
	return payload.moves() || payload.Format != workspaceExportFormatNativeArchive && payload.Format != workspaceExportFormatPageNativeArchive
}

// standingWorkspaceExportItems are the items a person's archive holds: each
// without what was deleted from it.
func standingWorkspaceExportItems(app core.App, principal string, items []workspaceExportInventoryItem) ([]workspaceExportInventoryItem, error) {
	standing, deleted := make([]workspaceExportInventoryItem, 0, len(items)), map[string][]string{}
	for _, item := range items {
		switch item.Kind {
		case workspaceExportItemBlockTrash, workspaceExportItemRowBlockTrash:
			databases, err := trashedDatabasesAlone(app, item)
			if err != nil {
				return nil, err
			}
			standing = append(standing, databases...)
			continue
		case workspaceExportItemDatabaseContainer:
			// Where the database is, said as its block or trashedDatabasesAlone does.
			pageID := mapString(item.Value, "pageId")
			if stands, err := blockStands(app, pageID, mapString(item.Value, "blockId")); err != nil {
				return nil, err
			} else if !stands && mapString(item.Value, "kind") != databaseContainerKindSource {
				continue
			}
			if stands, err := blockStands(app, pageID, mapString(item.Value, "parentBlockId")); err != nil {
				return nil, err
			} else if !stands {
				item.Value["parentBlockId"] = nil
			}
		case workspaceExportItemRow, workspaceExportItemTemplate:
			source := mapString(item.Value, "dataSourceId")
			if _, known := deleted[source]; !known {
				closed, err := deletedPropertiesClosedTo(app, principal, source)
				if err != nil {
					return nil, err
				}
				deleted[source] = closed
			}
			for _, field := range []string{"values", "properties", "propertySpans"} {
				values, _ := item.Value[field].(map[string]any)
				for _, propertyID := range deleted[source] {
					delete(values, propertyID)
				}
			}
		}
		standing = append(standing, item)
	}
	return standing, nil
}

// standingYgoStates are the states of a page's text and structure documents as
// they stand: what was deleted keeps its place and length and nothing of what
// it said. A part still waiting for one it follows is in no one's page yet, and
// stays out; so do words of a block that isn't among the page's own, which a
// screen that hadn't heard typed into one deleted since.
func standingYgoStates(app core.App, pageID string) (map[string][]byte, error) {
	structure, structured, err := loadYgoStructuralDoc(app, pageID)
	if err != nil {
		return nil, err
	}
	document, written, err := loadYgoDoc(app, pageID)
	if err != nil {
		return nil, err
	}
	states := map[string][]byte{}
	if written {
		if structured {
			withoutWordsOfNoBlock(document, structure.GetMap(ygoBlockMetadataRoot))
		}
		document.SetParkedOutOfState(true)
		states["stateHex"] = crdt.EncodeStateAsUpdateV1(document, nil)
	}
	if structured {
		structure.SetParkedOutOfState(true)
		states["structuralStateHex"] = crdt.EncodeStateAsUpdateV1(structure, nil)
	}
	return states, nil
}

// withoutWordsOfNoBlock deletes from a page's text what is of no block of it.
func withoutWordsOfNoBlock(document *crdt.Doc, blocks *crdt.YMap) {
	gone := []string{}
	for root, kind := range document.RootKinds() {
		if blockID, words := strings.CutPrefix(root, ygoBlockTextRootPrefix); words && kind == crdt.RootText && !blocks.Has(blockID) {
			gone = append(gone, root)
		}
	}
	if len(gone) == 0 {
		return
	}
	document.Transact(func(transaction *crdt.Transaction) {
		for _, root := range gone {
			text := transaction.GetText(root)
			text.Delete(transaction, 0, text.Len())
		}
	})
}

// trashedDatabasesAlone are the databases a deleted block held, each as if it
// had been deleted by itself, and where it was as long as that stands on its
// page: an archive names no block it doesn't hold. One without a place comes
// back at its page's end. A linked database shows another's pages, and the
// trash lists none: it goes with the words.
func trashedDatabasesAlone(app core.App, item workspaceExportInventoryItem) ([]workspaceExportInventoryItem, error) {
	snapshot, alone := recoverableBlockTrashSnapshot{}, []workspaceExportInventoryItem{}
	if err := workspaceExportAsJSON(item.Value["snapshot"], &snapshot); err != nil {
		return nil, err
	}
	for _, block := range snapshot.Blocks {
		if _, kind, database := recoverableDatabaseContainer(block); !database || kind != databaseContainerKindSource {
			continue
		}
		value := maps.Clone(item.Value)
		for _, key := range []string{"parentId", "predecessorId", "successorId"} {
			stands := false
			if block.ID == snapshot.RootID {
				var err error
				if stands, err = blockStands(app, firstNonempty(mapString(value, "rowId"), mapString(value, "pageId")), mapString(value, key)); err != nil {
					return nil, err
				}
			}
			if !stands {
				value[key] = ""
			}
		}
		block.ParentID, block.AfterID, block.Text = mapString(value, "parentId"), "", nil
		kept := recoverableBlockTrashSnapshot{Format: snapshot.Format, RootID: block.ID, Blocks: []recoverableBlockTrashBlock{block}}
		for _, view := range snapshot.Views {
			if view.ContainerID == block.ID {
				kept.Views = append(kept.Views, view)
			}
		}
		written := map[string]any{}
		if err := workspaceExportAsJSON(kept, &written); err != nil {
			return nil, err
		}
		value["rootBlockId"], value["snapshot"], value["blockCount"] = block.ID, written, float64(1)
		alone = append(alone, workspaceExportInventoryItem{Kind: item.Kind, Value: value})
	}
	return alone, nil
}

// blockStands is whether a block, if one is named, is on the page.
func blockStands(app core.App, pageID, blockID string) (bool, error) {
	if blockID == "" {
		return true, nil
	}
	stands := false
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[id]] = {:id} AND [[page_id]] = {:page})`).
		Bind(dbx.Params{"id": blockID, "page": pageID}).Row(&stands)
	return stands, err
}

// deletedPropertiesClosedTo are the data source's deleted properties the
// person may not bring back, none for whoever edits the database.
func deletedPropertiesClosedTo(app core.App, personID, dataSourceID string) ([]string, error) {
	deleted := []string{}
	if err := queryColumn(app.DB().NewQuery(`
		SELECT [[trash]].[[property_id]] FROM {{leafen_database_property_trash}} AS [[trash]]
		JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[id]] = [[trash]].[[property_id]]
		WHERE [[property]].[[data_source_id]] = {:source}
	`).Bind(dbx.Params{"source": dataSourceID}), &deleted); err != nil || len(deleted) == 0 {
		return nil, err
	}
	role, err := databaseSourceRoleOf(app, personID, dataSourceID)
	if err != nil || role.Role >= pageAccessRoleEdit && !role.ContentOnly {
		return nil, err
	}
	return deleted, nil
}
