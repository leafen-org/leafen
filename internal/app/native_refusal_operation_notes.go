package app

// What the operations list says of what some operations take that their
// fields' types alone don't tell (2026-12-09: an agent told a page takes all
// four notification levels, a search's q unsaid, a ?workspaceId list nowhere
// named, and an Admin API token's ["*"] unsaid, called again and again to
// find them).

func init() {
	for shape, note := range map[string]string{
		"PUT /pages/{id}/notification-preference": "level is all_comments or replies_and_mentions for a page that is no database's item; " +
			"a database's page takes all_updates and important_updates too (GET answers its levels).",
		"GET /account/workspace-unread": "Name the workspaces with ?workspaceId, once for each, one to 64 of them.",
		"GET /workspaces/{workspaceId}/search": "It needs q, the words to look for, or else a filter or sort to browse by; " +
			"everywhere=true is the person's search window's, over every workspace they reach.",
		"POST /organizations/{organizationId}/notion-admin-tokens": `workspaceIds and legalHoldIds take IDs, or ["*"] alone for all of them; ` +
			`a token that creates legal holds needs ["*"] in both.`,
		"POST /pages/{pageId}/databases/{dataSourceId}/toolbar-config/mutations": "A template with its values and its body in one call, the body in Markdown: " +
			"notion-create-pages with as_template, the database as its parent.",
		"GET /cover-images/unsplash": "Off where the server has no Unsplash access key (the runtime config's unsplashCoverEnabled is false): " +
			"there give the page a cover by an image's own address (notion-update-page's cover) instead.",
	} {
		shape = nativeOperationShape(shape)
		if held := nativeOperationNotes[shape]; held != "" {
			note = held + " " + note
		}
		nativeOperationNotes[shape] = note
	}
}
