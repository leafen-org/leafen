package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// An exported page's link to another page of the export stands as a page
// link block (leafen-page-link, workspace_import_markdown_page_lines.go).
// One to a file of the batch that didn't come in would show a page that
// can't be found: as the batch ends it becomes a line of that page's name,
// as a link to a page an import didn't bring stays its name, and the same
// files chosen again make it the page link again (Place "pagelink" of
// workspaceImportUnlinkedMention).

// unlinkWorkspaceImportPageLinks turns a page's links to the pages titles
// names into lines of their names, and says where each stands.
func unlinkWorkspaceImportPageLinks(
	app core.App, pageID string, titles map[string]string,
) ([]workspaceImportUnlinkedMention, error) {
	kept := []workspaceImportUnlinkedMention{}
	err := changeWorkspaceImportPageLinks(app, pageID, graphBlockTypeLinkToPage,
		func(block storedNotionBlock, _ string) (graphBlock, string, bool) {
			content := struct {
				ChildPageID string `json:"childPageId"`
			}{}
			if json.Unmarshal([]byte(block.Content), &content) != nil {
				return graphBlock{}, "", false
			}
			title, missing := titles[content.ChildPageID]
			if !missing || title == "" {
				return graphBlock{}, "", false
			}
			kept = append(kept, workspaceImportUnlinkedMention{
				PageID: pageID, BlockID: block.ID, Target: content.ChildPageID, Words: title, Place: "pagelink",
			})
			return graphBlock{Type: graphBlockTypeParagraph, Content: json.RawMessage(`{}`)}, title, true
		})
	return kept, err
}

// relinkWorkspaceImportPageLinks makes the lines a batch that ended left of
// its page links the page links again, where they still hold the name alone.
func relinkWorkspaceImportPageLinks(app core.App, pageID string, links []workspaceImportUnlinkedMention) error {
	if len(links) == 0 {
		return nil
	}
	return changeWorkspaceImportPageLinks(app, pageID, graphBlockTypeParagraph,
		func(block storedNotionBlock, words string) (graphBlock, string, bool) {
			for _, link := range links {
				if link.BlockID == block.ID && link.Words == words {
					return graphBlock{Type: graphBlockTypeLinkToPage, Content: childPageBlockContent(link.Target)}, "", true
				}
			}
			return graphBlock{}, "", false
		})
}

// changeWorkspaceImportPageLinks writes again, as Leafen's own change, the
// page's blocks of a type that change turns into another block, its words
// the text it gives (none for a page link).
func changeWorkspaceImportPageLinks(
	app core.App, pageID, blockType string, change func(block storedNotionBlock, words string) (graphBlock, string, bool),
) error {
	owner, workspaceID, found, err := loadWorkspaceImportPagePlace(app, pageID)
	if err != nil || !found {
		return err
	}
	blocks := []storedNotionBlock{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[page_id]], [[parent_id]], [[position]], [[type]], [[content]]
		FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId} AND [[type]] = {:type} ORDER BY [[id]]`).
		Bind(dbx.Params{"pageId": pageID, "type": blockType}).All(&blocks); err != nil || len(blocks) == 0 {
		return err
	}
	documents := map[string]*notionYgoDocument{}
	document, err := loadNotionYgoDocument(app, pageID, documents)
	if err != nil {
		return err
	}
	operations, words := []graphOperation{}, map[string]string{}
	for _, block := range blocks {
		current := ""
		if document.found {
			current = document.doc.GetText(ygoBlockTextRootPrefix + block.ID).ToString()
		}
		next, text, changed := change(block, current)
		if !changed {
			continue
		}
		var parentID *string
		if block.ParentID != "" {
			parent := block.ParentID
			parentID = &parent
		}
		next.ID, next.ParentID, next.Position = block.ID, parentID, block.Position
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &next})
		words[block.ID] = text
	}
	if len(operations) == 0 {
		return nil
	}
	batch, err := loadStructuralMutationBatch(app, pageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	if _, err := applyStructuralGraphMutation(
		app, batch.doc, owner, workspaceID, pageID, leafenSystemAuthorID, operations, false, nil,
	); err != nil {
		return err
	}
	if err := saveServerStructuralBatch(app, owner, pageID, leafenSystemAuthorID, "workspace-import-page-links", batch, nil); err != nil {
		return err
	}
	// A line takes its name as its words; a page link holds none.
	document.doc.Transact(func(transaction *crdt.Transaction) {
		for blockID, text := range words {
			line := transaction.GetText(ygoBlockTextRootPrefix + blockID)
			if line.Len() > 0 {
				line.Delete(transaction, 0, line.Len())
			}
			if text != "" {
				line.Insert(transaction, 0, text, nil)
			}
		}
	})
	if err := saveNotionYgoDocuments(app, leafenSystemAuthorID, documents); err != nil {
		return err
	}
	if err := markSearchDirtyByPageID(app, pageID); err != nil {
		return err
	}
	return recordPageHistoryRewrite(app, pageID, leafenSystemAuthorID, true)
}
