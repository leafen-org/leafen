package app

// What the operations list says beside a page's lock and a database row's
// page's changes by its page's id (page_row_paths.go): locking any page, a
// row's too, is GET /pages/{id}/lock and one PATCH /pages/{id}/metadata,
// unlocking it for oneself PUT /pages/{id}/lock/me, renaming it, copying it,
// deleting it for good and moving it into another database its page's paths
// too, and the row's own routes name the same by the page's id.

func init() {
	const byPageID = "The same by the page's id: PATCH /pages/{id}/metadata with expectedAuthorityRevision, " +
		"which GET /pages/{id} or GET /pages/{id}/lock reads (authorityRevision), without the row's whole snapshot."
	for id, note := range map[string]string{
		"GET /pages/{id}/lock": "With the lock it reads what changing it sends: cursor and, for a database row's page, authorityRevision. " +
			"Lock or unlock any page, a database row's too, with PATCH /pages/{id}/metadata " +
			`{"isLocked": true or false, "mutationId": a new ID, "baseCursor": cursor, "expectedAuthorityRevision": authorityRevision for a row's page}.`,
		"PATCH /pages/{id}/metadata": "A database row's page changes here too, one change at a time: its title, lock, archive, trash, " +
			`restore and move (parentId: a database, or a page or "" for the top with leaveDatabase true, which takes it out of its database), with expectedAuthorityRevision ` +
			"as GET /pages/{id} or GET /pages/{id}/lock reads it (authorityRevision), and its icon, cover and style.",
		"PUT /pages/{id}/lock/me": "Any page, a database row's too, by its page's id: " +
			`{"unlocked": true} unlocks a locked page for you alone, {"unlocked": false} locks it for you again; it answers {locked, unlockedForMe}.`,
		"PUT /database-rows/{rowId}/page/lock/me":    "The same by the page's id: PUT /pages/{id}/lock/me.",
		"POST /database-rows/{rowId}/page/duplicate": "The same by the page's id: POST /pages/{pageId}/duplicate with requestId alone.",
		"POST /database-rows/{rowId}/page/delete-permanently": "The same by the page's id: POST /pages/{pageId}/permanent-delete " +
			"with requestId alone.",
		"POST /pages/{pageId}/permanent-delete": "A database row's page in the Trash, a template's too, goes for good as its row's own " +
			"route deletes it, with the row's revision as it stands (or expectedAuthorityRevision sent); rowId names it. " +
			"Any other page's deletion checks no revision and refuses expectedAuthorityRevision.",
		"POST /pages/{pageId}/database-row": "A database row's page moves into the database named, as POST /database-rows/{rowId}/page/move " +
			"moves it, at its end (preview and acceptDroppedPropertyIds as the move takes them); named its own, it stays as it is.",
		"PATCH /pages/{id}": "Not for a database row's page, whose body changes with POST /pages/{id}/content-graph/mutations, " +
			"its title with PATCH /pages/{id}/metadata and its other values with POST /database-rows/{rowId}/page/values.",
		"PUT /database-rows/{rowId}/page/lock":     byPageID,
		"PUT /database-rows/{rowId}/page/archive":  byPageID,
		"POST /database-rows/{rowId}/page/trash":   byPageID,
		"POST /database-rows/{rowId}/page/restore": byPageID,
		"POST /database-rows/{rowId}/page/move":    byPageID,
	} {
		nativeOperationNotes[nativeOperationShape(id)] = note
	}
}
