package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// Leafen's own upkeep of a page's fields — the full-page database the
// trash's retention puts in the trash with its last source once that
// source's 30 days are over (database_source_trash_in_place_retention.go) —
// goes through the page metadata transaction as the system marked as such
// (leafenUpkeepSubject), and is no one's edit there, as the content graph's
// own upkeep isn't (contentGraphMutationHooks.LeafenOwn): it leaves who
// edited the page last and when as they were; it makes no line in the
// workspace's updates or its audit, no page interaction of the workspace's
// owner — a profile's activity and a legal hold's history read none — and no
// event for a webhook or an app; a sub-page's block it takes out of the page
// holding it is Leafen's version there, with no line either; and it keeps no
// person's rules of where a page may go (pageMetadataPlaceRefusal). Before,
// the workspace's owner, who had done nothing there, showed as the page's
// last editor and, in the updates and the audit, as having deleted it, and a
// member's database under a page of their own never went, the page above it
// being closed to the owner (2026-12-05). A legal hold keeps the page as it
// keeps any other, and the page's hold for deletion is recorded as the
// trash's own (pageTrashRetentionRequestPrefix).

// leafenUpkeepSubject is the system at work in a workspace as Leafen's own
// upkeep.
type leafenUpkeepSubject struct{ systemJobSubject }

// pageMetadataUpkeep is whether a metadata change is Leafen's own upkeep.
func pageMetadataUpkeep(subject pageAccessSubject) bool {
	_, upkeep := subject.(leafenUpkeepSubject)
	return upkeep
}

// beginPageMetadataUpkeep keeps Leafen's own change's transaction from its
// workspace's webhooks and apps from its first step on, as the content
// graph's own upkeep does (beginLeafenOwnChange).
func beginPageMetadataUpkeep(app core.App, subject pageAccessSubject) {
	if pageMetadataUpkeep(subject) {
		keepTransactionFromApps(app)
	}
}

// pageMetadataKeepFor is what a metadata change keeps of the page as it was.
func pageMetadataKeepFor(subject pageAccessSubject, page *core.Record, input pageMetadataInput) pageMetadataKeep {
	switch {
	case pageMetadataUpkeep(subject):
		return pageMetadataLeafenUpkeep
	case pageMetadataKeepsLastEdit(page, input):
		return pageMetadataKeepLastEdit
	}
	return pageMetadataKeepNothing
}

// pageMetadataChildBlockAuthor is whose version a sub-page's block the change
// moves is in the page holding it, and how the workspace's updates read it.
func pageMetadataChildBlockAuthor(subject pageAccessSubject) (string, []workspaceActivityGraphContext) {
	if pageMetadataUpkeep(subject) {
		return leafenSystemAuthorID, []workspaceActivityGraphContext{{Maintenance: true}}
	}
	return subject.actorID(), nil
}

// recordPageMetadataInteraction keeps a metadata change as its writer's
// interaction with the page, which a legal hold's history and a profile's
// activity read; Leafen's own upkeep keeps none.
func recordPageMetadataInteraction(
	app core.App, subject pageAccessSubject, authorization pageAuthorization, pageID, mutationID string, editedAt int64,
) error {
	if pageMetadataUpkeep(subject) {
		return nil
	}
	actorID := subject.actorID()
	interaction := pageEditedInteraction(
		"page-metadata", pageID+"\x00"+actorID+"\x00"+mutationID,
		authorization.Workspace.Organization.OrganizationID,
		authorization.Workspace.WorkspaceID, pageID, actorID, editedAt,
	)
	if recordMovedPageInteraction(app, interaction) {
		return nil
	}
	return recordNotionAdminLegalHoldPageInteraction(app, interaction)
}
