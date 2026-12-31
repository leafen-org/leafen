package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A synced copy whose original is on a page the export doesn't hold is
// written with the original's blocks, as the screen shows it, where whoever
// exports may export that page too: open it, a guest with full access, in a
// teamspace that hasn't export turned off. Else it says in its place what the
// screen does, or that the page isn't to be exported, and nothing of the page.
// They were left out, and the file said nothing (until 2026-12-30).
//
// An original is read as its copy is drawn, once an export, and what its
// blocks add counts as a copy's (synced_copies_written.go). Its pictures and
// files stand beside the page that shows them, as that page's own do: they
// were left as their names. A sub-page and a database in it, which the export
// doesn't hold either, are links to them by their names (linkOutside).

// syncedOutside is what a copy of an original outside the export shows: its
// blocks under the original's ID, or why there are none.
type syncedOutside struct {
	held   workspaceExportHeldBlocks
	pageID string
	why    syncedOutsideWhy
}

type syncedOutsideWhy int

const (
	syncedOutsideShown syncedOutsideWhy = iota
	// syncedOutsideGone is an original deleted, in the trash or in another workspace.
	syncedOutsideGone
	syncedOutsideClosed
	syncedOutsideNotExported
)

// words are the screen's for a copy it can't show (blockItem:synced).
func (why syncedOutsideWhy) words(language string) string {
	korean := language == accountLanguageKo
	switch why {
	case syncedOutsideClosed:
		if korean {
			return "사용 권한 없음: 원본이 있는 페이지를 열 수 있는 사람만 이 내용을 볼 수 있습니다."
		}
		return "No access: only people who can open the original’s page can see what it holds."
	case syncedOutsideNotExported:
		if korean {
			return "원본이 있는 페이지는 내보낼 수 없어 이 내용을 담지 않았습니다."
		}
		return "The page the original is on can’t be exported, so what it holds isn’t here."
	}
	if korean {
		return "원본 블록을 사용할 수 없습니다."
	}
	return "Original block is unavailable."
}

// outside is the original a copy names outside the export; nil where the copy
// names none, or nothing here reads one.
func (document *workspaceExportDocument) outside(originalID string) *syncedOutside {
	app := document.drawn().app
	if originalID == "" || originalID == syncedBlockSourceless || app == nil {
		return nil
	}
	if read, met := document.syncedOutside[originalID]; met {
		return read
	}
	read := document.readOutside(app, originalID)
	if document.syncedOutside == nil {
		document.syncedOutside = map[string]*syncedOutside{}
	}
	document.syncedOutside[originalID] = read
	return read
}

func (document *workspaceExportDocument) readOutside(app core.App, originalID string) *syncedOutside {
	read, owner := &syncedOutside{why: syncedOutsideGone}, ""
	// dropped read: unread, the copy says its original can't be used
	_ = app.DB().NewQuery(`
		SELECT [[block]].[[page_id]], [[block]].[[owner]] FROM {{leafen_blocks}} [[block]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[block]].[[page_id]]
		WHERE [[block]].[[id]] = {:id} AND [[page]].[[workspace]] = {:workspace} AND NOT `+PageInTrashPathSQL("[[page]].[[id]]")).
		Bind(dbx.Params{"id": originalID, "workspace": document.WorkspaceID}).Row(&read.pageID, &owner)
	if read.pageID == "" {
		return read
	}
	if read.why = document.exportsOutside(app, read.pageID); read.why != syncedOutsideShown {
		return read
	}
	blocks, more := notionMarkdownSyncedBlocks(app, originalID, func(string) bool { return true }, notionMarkdownReader{PrincipalID: document.Principal})
	if more {
		document.stopsDrawing(newWorkspaceExportFailure(errorCodeWorkspaceExportDocumentTooLarge))
		return read
	}
	document.holdFilesOf(app, blocks)
	references := document.standingOutside(app, owner, read.pageID, blocks)
	held := make([]*workspaceExportDocBlock, 0, len(blocks))
	for _, one := range blocks {
		if mapString(one.Content, graphBlockSuggestionKey) != "" {
			continue
		}
		if link := document.linkOutside(references, one.ID); link != nil {
			held = append(held, &workspaceExportDocBlock{ID: one.ID, PageID: read.pageID, ParentID: one.ParentID, Position: one.Position, Type: graphBlockTypeLinkToPage, Content: link})
			continue
		}
		graphBlockAsRead(map[string]any{"type": one.Type, "pageId": read.pageID, "content": one.Content}, document.closes)
		if one.Content[publicPageLinkUnavailableKey] == true {
			one.Content["childPageTitle"] = closedMentionLabel(document.Language)
		}
		block := &workspaceExportDocBlock{ID: one.ID, PageID: read.pageID, ParentID: one.ParentID, Position: one.Position, Type: one.Type, Content: one.Content}
		if spans := exportedSpans(one.Spans); len(spans) > 0 {
			// Named to whoever exports: what they can't open says so.
			graphSpansAsRead(spans, document.closes)
			delete(block.Content, "text")
			block.Runs = workspaceExportRunsFromSpans(spans, document.Language, document.exportLocation())
		} else {
			block.Runs = workspaceExportRowBlockRuns(one.Content, document.Language, document.exportLocation())
		}
		held = append(held, block)
	}
	read.held = workspaceExportBlocksHeld(held)
	return read
}

// holdFilesOf adds the files these blocks name to those the export can hold;
// a block names no file that is gone, as in the export's own pages.
func (document *workspaceExportDocument) holdFilesOf(app core.App, blocks []workspaceExportMarkdownBlock) {
	items := make([]workspaceExportInventoryItem, 0, len(blocks))
	for _, one := range blocks {
		items = append(items, workspaceExportInventoryItem{Kind: workspaceExportItemBlock, Value: map[string]any{
			"id": one.ID, "type": one.Type, "content": one.Content,
		}})
	}
	files, _, _, err := snapshotWorkspaceExportFiles(app, document.WorkspaceID, items)
	if err != nil {
		document.stopsDrawing(err)
		return
	}
	for _, file := range files {
		if _, held := document.Files[file.RecordID]; !held {
			document.Files[file.RecordID] = file
		}
	}
}

// standingOutside are the sub-pages and databases among an original's blocks
// that whoever exports may open, as they read them.
func (document *workspaceExportDocument) standingOutside(
	app core.App, owner, pageID string, blocks []workspaceExportMarkdownBlock,
) map[string]notionMarkdownReference {
	if !slices.ContainsFunc(blocks, func(one workspaceExportMarkdownBlock) bool { return standsForItsOwn(one.Type) }) {
		return nil
	}
	references, err := loadNotionMarkdownReferences(app, owner, document.WorkspaceID, pageID, blocks, notionMarkdownReader{
		PrincipalID: document.Principal, InternalIDs: true, Origin: document.Origin,
		Readable: func(app core.App, pageID string) (bool, error) {
			_, err := pageAccessToRead(authorizePageAccessRole(app, document.Principal, pageID, pageAccessRoleView))
			if isPermissionDenied(err) {
				return false, nil
			}
			return err == nil, err
		},
	})
	if err != nil {
		document.stopsDrawing(err)
	}
	return references
}

// standsForItsOwn says whether a block of the type stands for a page or a
// database its page holds.
func standsForItsOwn(blockType string) bool {
	return blockType == graphBlockTypeChildPage || blockType == graphBlockTypeChildDatabase || blockType == graphBlockTypeInlineDatabase
}

// linkOutside is the page link a sub-page's or a database's block of an
// original outside the export is written as; nil for one closed to whoever
// exports or gone, written as it is in the export's own pages, and for any
// other block.
func (document *workspaceExportDocument) linkOutside(references map[string]notionMarkdownReference, blockID string) map[string]any {
	reference, read := references[blockID]
	if !read || reference.Deleted || document.names == nil {
		return nil
	}
	target := reference.pageID()
	if reference.Tag == "database" {
		target = reference.ID
	}
	document.names.titles[target] = closedMentionsInTitle(cmp.Or(reference.OwnTitle, reference.Title), document.Language)
	return map[string]any{"childPageId": target}
}

// stopsDrawing ends the export with why it can't be drawn whole.
func (document *workspaceExportDocument) stopsDrawing(err error) {
	if drawing := document.drawn(); drawing.err == nil {
		drawing.err = err
	}
}

// exportedSpans are spans as JSON reads them, as a page's own text comes to an
// export.
func exportedSpans(spans []graphTextSpan) []any {
	read := []any{}
	if encoded, err := json.Marshal(spans); err == nil {
		_ = json.Unmarshal(encoded, &read) // dropped error: what was just written reads
	}
	return read
}

// exportsOutside says whether whoever exports may export a page the export
// doesn't hold, by the checks its own export would meet.
func (document *workspaceExportDocument) exportsOutside(app core.App, pageID string) syncedOutsideWhy {
	page, err := pageAccessToRead(authorizePageAccessRole(app, document.Principal, pageID, pageAccessRoleView))
	if err != nil || page.Workspace.WorkspaceID != document.WorkspaceID {
		return syncedOutsideClosed
	}
	err = errors.Join(refuseGuestPageExport(app, document.Principal, document.WorkspaceID, page.Page), enforceTeamspaceExport(app, pageID))
	if err != nil {
		return syncedOutsideNotExported
	}
	return syncedOutsideShown
}

// drawOutside writes a copy's original from outside the export: its blocks,
// or by says the words that stand for them.
func (renderer *workspaceExportRenderer) drawOutside(read *syncedOutside, originalID string,
	blocks func([]*workspaceExportDocBlock) string, says func(words string) string,
) string {
	if read.why != syncedOutsideShown {
		return says(read.why.words(renderer.document.Language))
	}
	written := ""
	renderer.document.drawn().copies.copy(originalID, func() {
		saved, savedBlocks := renderer.children, renderer.blocks
		renderer.children, renderer.blocks = read.held.children, read.held.blocks
		written = blocks(read.held.children[originalID])
		renderer.children, renderer.blocks = saved, savedBlocks
	})
	return written
}
