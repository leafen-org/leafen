package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// ensureCreatedPageHistoryBaseline is a new page's first version, which
// names the connection that made the page, if one did.
func ensureCreatedPageHistoryBaseline(app core.App, pageID string) error {
	connection := pageHistoryConnectionOf(app)
	if err := ensurePageHistoryBaselineAs(app, pageID, connection); err != nil {
		return err
	}
	// A full-page database is told of as a database, once its block is made
	// (event_webhook_database_events.go).
	if page, err := app.FindRecordById(pagesCollection, pageID); storageFailure(err) {
		return err
	} else if err == nil && !isFullPageDatabase(page) {
		tellPageCreatedToApps(app, page, connection)
	}
	return nil
}

// tellPageCreatedToApps tells the workspace's webhooks and apps of a page
// just made.
func tellPageCreatedToApps(app core.App, page *core.Record, connection pageHistoryConnection) {
	recordEventWebhookEvent(app, eventWebhookEventInput{
		WorkspaceID: page.GetString("workspace"), Type: eventWebhookPageCreated, EntityID: page.Id,
		EntityType: "page", PageID: page.Id, ActorID: page.GetString("created_by"), Connection: connection,
		Data: map[string]any{"parent": eventWebhookParent(page)},
	})
}
