package app

// What the operations list says beside a page's two ways into another
// workspace on this server, each pointing to the other, so an agent chooses
// as the screen's card lets a person (useMoveToWorkspace.ts): a move keeps
// the page's IDs and leaves nothing behind (page_workspace_move.go); a
// duplicate leaves the page where it is and makes a copy there. Both say
// what becomes of a linked view of a
// database on the other side: it stays and waits for its source
// (page_duplication_unlinked_views.go); and of a synced copy whose original
// is on the other side: it keeps showing it
// (page_workspace_move_synced_copies.go).

func init() {
	for id, note := range map[string]string{
		"POST /pages/{pageId}/workspace-move": "Moves the page, the pages under it and their databases to another workspace on this server: " +
			"their IDs, addresses, comments, history and favorites stay, and nothing stays behind. Relations to databases left behind, " +
			"the old workspace's shares and links, and others' favorites there are cut. Ask with dryRun: true first for the plan " +
			"(what moves and what will be cut) and show it to the person; peopleLosingAccessAtLeast true means at least that many lose access, " +
			"the count having stopped at the people it asks about. With pages under it closed to you (closedPages), the move is refused: " +
			"duplicate it instead, which takes only the pages you can open. A linked view whose database ends up in the other workspace — on the moved " +
			"pages (across.linkedViewsOut) or left behind showing a moved database (across.linkedViewsIn) — stays, its views kept, and waits " +
			"for a data source there, showing that database again once both are in one workspace. A synced copy whose original ends up in " +
			"the other workspace — on the moved pages (across.syncedCopiesOut) or left behind (across.syncedCopiesIn) — keeps showing it, " +
			"to people who can open both workspaces, as a mention across does. To leave the page where " +
			"it is and make a copy in the other workspace instead, use POST /pages/{pageId}/duplicate with destinationWorkspaceId.",
		"POST /pages/{pageId}/duplicate": "With destinationWorkspaceId, a copy at new addresses in that workspace; the page stays where it is. " +
			"To move the page itself there on this server instead, keeping its IDs and " +
			"addresses, use POST /pages/{pageId}/workspace-move. The copy takes the databases on the pages it copies; a linked view of a " +
			"database it doesn't take stays on the copy, its views kept, and waits there for a data source; " +
			"a synced copy of an original it doesn't take keeps showing that original. " +
			"A guest's copy stays in the workspace that shares the page: destinationWorkspaceId is refused them. " +
			"A database row's page copied beside it (no destination, or its own database named) is its database's copy of the row, " +
			"done at once as POST /database-rows/{rowId}/page/duplicate makes it, with the row's revision as it stands or expectedAuthorityRevision sent: " +
			"targetRootPageId and rowId name the copy. Any other copy checks no revision and refuses expectedAuthorityRevision.",
	} {
		nativeOperationNotes[nativeOperationShape(id)] = note
	}
}
