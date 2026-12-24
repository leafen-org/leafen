package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A page's search entry is made in a window of its own
// (runner_item_window_marks.go), its size that of what its making reads: its
// text and structural documents and the words of the documents its file
// blocks hold, as many as its entry reads (searchFileWordsMostBytes). A page
// held for ending the server again and again is made without reading any of
// them: found by its title alone, marked partial.

// searchPageWindow begins the window of a page's search entry; held says the
// page is made without its words.
func searchPageWindow(app core.App, dirty storedSearchDirty) (ended func(), held bool, err error) {
	var weight int64
	err = app.DB().NewQuery(`
		SELECT COALESCE((SELECT LENGTH([[stored]].[[state]]) + [[head]].[[pending_bytes]]
			FROM {{` + ygoCollaborationStream.head + `}} [[head]] JOIN {{` + ygoCollaborationStream.states + `}} [[stored]] USING ([[room]])
			WHERE [[head]].[[room]] = {:pageId}), 0)
		+ COALESCE((SELECT LENGTH([[stored]].[[state]]) + [[head]].[[pending_bytes]]
			FROM {{` + ygoStructuralStream.head + `}} [[head]] JOIN {{` + ygoStructuralStream.states + `}} [[stored]] USING ([[room]])
			WHERE [[head]].[[room]] = {:pageId}), 0)
		+ MIN(COALESCE((SELECT SUM(octet_length([[text]].[[text]])) FROM {{leafen_blocks}} [[block]]
			JOIN {{leafen_file_text_extracts}} [[text]] ON [[text]].[[file_id]] = json_extract([[block]].[[content]], '$.fileId')
			WHERE [[block]].[[page_id]] = {:pageId} AND [[block]].[[type]] IN ` + workspaceDocumentHoldersSQL + `), 0), {:wordsMost})
	`).Bind(dbx.Params{"pageId": dirty.PageID, "wordsMost": searchFileWordsMostBytes}).Row(&weight)
	if err != nil {
		return func() {}, false, err
	}
	ended, err = beginRunnerItem(app, runnerItemSearch, dirty.PageID, weight)
	if itemHeld(err) {
		return ended, true, nil
	}
	return ended, false, err
}

// searchDocumentSetAside says whether a page's text document isn't read for
// its entry: it is larger than the server reads on its own, or the page is
// held.
func searchDocumentSetAside(app core.App, dirty storedSearchDirty) (bool, error) {
	if dirty.held {
		return true, nil
	}
	return ygoDocumentBeyondReach(app, ygoCollaborationStream, dirty.PageID)
}

// searchPageFileTexts are a page's file blocks' names and words for its
// entry (searchFileTexts), none for a page held.
func searchPageFileTexts(app core.App, dirty storedSearchDirty) (map[string]searchFileText, error) {
	if dirty.held {
		return map[string]searchFileText{}, nil
	}
	return searchFileTexts(app, dirty.PageID)
}

// searchStructuralDocument borrows a page's structural document for its
// entry (borrowYgoStreamDocument), none for a page held: its sub-pages'
// titles are read from it, and it may be what ended the server.
func searchStructuralDocument(app core.App, dirty storedSearchDirty) (*crdt.Doc, bool, func(), error) {
	if dirty.held {
		return nil, false, func() {}, nil
	}
	return borrowYgoStreamDocument(app, ygoStructuralStream, dirty.PageID)
}
