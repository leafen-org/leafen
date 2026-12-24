package app

// Where a page made without a place lands, said to an agent with the operation:
// at the top of its person's private pages, which no one else sees until it is
// shared or put under a shared page or in a teamspace (five people's agents
// made pages for a team over the API, which the team then couldn't see). The
// same is said in the line a group or a search lists these operations with
// (native_operation_groups.json), which an agent picking one from a list reads
// rather than this note (2026-12-02: an agent made pages for everyone with POST
// /pages found in a list, whose line said "in a workspace", and they landed
// private). A file imported without a place and a published page duplicated
// land there too. A new workspace's welcome page is shared with everyone in it,
// who can edit it — save the first run's own workspace's
// (shareWelcomePageWithWorkspace).

func init() {
	nativeOperationNotes[nativeOperationShape("POST /pages")] = "Without parentId or teamspaceId the page goes to the top of your " +
		"private pages, which no one else sees: to share it, give parentId a page the people reach or teamspaceId their teamspace, " +
		"or share it after (POST /pages/{pageId}/public-mutations, a workspace's grant for everyone in it)."
	addPrivatePlaceNote("POST /workspaces/{workspaceId}/imports", "Without parentPageId, teamspaceId or dataSourceId the "+
		"import goes to the top of your private pages, which no one else sees: to share it, give parentPageId a page the people "+
		"reach or teamspaceId their teamspace, or share it after (POST /pages/{pageId}/public-mutations).")
	addPrivatePlaceNote("POST /public/sites/{slug}/duplicate", "The copy goes to the top of your private pages in the workspace, "+
		"which no one else sees until you share it (POST /pages/{pageId}/public-mutations) or move it under a shared page or "+
		"into a teamspace.")
	nativeOperationNotes[nativeOperationShape("POST /workspaces")] = "The welcome page it makes (page in the answer) is shared " +
		"with everyone in the workspace, who can edit it, people added later too: they open it by its address or find it by " +
		"search. As any page shared with the whole workspace, it stays among its maker's private pages in the sidebar and isn't " +
		"listed in the others' shared pages; to have it in their sidebar, move it into a teamspace of theirs. " +
		"With ensureInitialWorkspace (the first run's own workspace) it is its maker's private page instead."
}

// addPrivatePlaceNote puts where an operation's pages land after any note
// it already has.
func addPrivatePlaceNote(id, note string) {
	shape := nativeOperationShape(id)
	if held := nativeOperationNotes[shape]; held != "" {
		note = held + " " + note
	}
	nativeOperationNotes[shape] = note
}
