package app

// What an agent reads of a sharing change's answer: the change is made when
// it answers, its "pending" only the notifications and records that settle
// after, by themselves; the workspace's share stands apart from people's;
// and the full-access holder's privatePage says where their access comes
// from, not that the page reaches no one else (2026-12-02: an agent that
// shared a private page with its workspace read "pending", "permissions: []"
// and "privatePage: true" as not shared, though it was).

func init() {
	nativeOperationNotes[nativeOperationShape("POST /pages/{pageId}/public-mutations")] = "It answers with the page's sharing as the " +
		"change left it: the change is made. A share with the whole workspace shows in workspacePermission, people's and groups' in " +
		"permissions. operation.status \"pending\" (HTTP 202) is only its notifications and records, which settle by themselves " +
		"(GET /pages/{pageId}/public-mutations/{operationId} follows them). accessOwner is who holds the page's full access; its " +
		"privatePage says that access comes from the page being in their private pages, not that only they reach it, and with no one " +
		"named, that the page's own person holds it no more: they left the workspace or have no access. Sharing a page " +
		"takes full access to it. A share with the email of someone who has no account yet has its invitationUrl in permissions: the " +
		"link to hand them when no mail goes. alreadyHas is there when the one shared with has that much, or " +
		"more, another way — source and label say where from, role how much: their access is that still, and the share neither " +
		"gave nor lowered it. One a page above gives as much is listed under inheritedGroups, not permissions; less on this page " +
		"alone is their role set with POST /pages/{pageId}/share-inheritance, after which this page no longer follows the pages " +
		"above. set_web_sharing sets the web link's end each time: expiresAt is a time still to come, and left out the link has none."
}
