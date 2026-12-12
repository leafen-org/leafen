package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// "page.permissions_updated" is a page's sharing or access settings
// changing: the page whose settings changed — never the
// pages under it that only inherit them — with its parent and who changed it,
// and nothing of what changed, which a receiver reads from the page. Changes
// close together arrive as one. A new subscription leaves it unchosen, so
// only one that names it hears it.
//
// Every change of a page's sharing settings records it at the one write each
// makes (storePublicMutationState), a database item's own shares at theirs
// (databaseRowPagePermissionChange), and an owner taking over a page left
// behind at that change.

const eventWebhookPagePermissionsUpdated = "page.permissions_updated"

// recordPagePermissionsWebhookEvent records that actorID changed who a page is
// shared with, or how, in the change's own transaction.
func recordPagePermissionsWebhookEvent(app core.App, pageID, actorID string) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		app.Logger().Warn("leafen webhook event not recorded", "type", eventWebhookPagePermissionsUpdated, "error", err)
		return
	}
	// A full-page database is a database to the API, not a page.
	if isFullPageDatabase(page) {
		return
	}
	recordPageWebhookEvent(app, eventWebhookPagePermissionsUpdated, page, actorID)
}
