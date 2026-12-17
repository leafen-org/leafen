package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A page's share window follows a change made to the page's sharing
// elsewhere while it is open — by an agent (its own request or leafen_call),
// another tab or device — within about a second, an invite being typed
// there kept. The change sockets of everyone in the page's workspace say
// {"sharing":true} (workspace_change_socket.go), and an open share window
// reads the page's sharing again (pageShareEvents.ts useShareReadAgain).
// What says so is the one write every change of a page's sharing makes: its
// sharing settings' next revision — people and groups invited, changed or
// removed, the web link and its role, the site published or taken down,
// its teamspace's roles on it, its access unlinked from the pages above or
// linked again, its agents' scope — and a database page's rules, which its
// window counts beside them. A database's own shares say so too
// (database_share_follow.go), and so does what became of an invitation's
// mail when it changes what an address's line says, after the share's
// answer (page_share_invite_emails.go).
// (2026-11-29: a teamspace's role on a page changed through the API left the
// owner's open share window as it was until it was opened again, as did the
// web link turned on: the page list's mark the socket waits on moves for a
// share given to a person or group, and not for these.)

// storePublicMutationState stores a page's sharing settings at their next
// revision, records it for the webhooks that hear of a page's permissions
// (event_webhook_page_permissions.go) and tells the open screens of its
// workspace once that commits.
func storePublicMutationState(app core.App, previousRevision int, state storedPublicMutationState) error {
	if err := storePublicMutationStateRow(app, previousRevision, state); err != nil {
		return err
	}
	recordPagePermissionsWebhookEvent(app, state.PageID, state.UpdatedBy)
	notePageSharingChangedAfterCommit(app, state.WorkspaceID)
	return nil
}

// notePageSharingChangedAfterCommit marks, once the change commits (at once
// outside a transaction), the waits of everyone with the workspace open on
// every server watch: their change sockets say so within about a second.
// It says only that some page's sharing there changed, never which or how.
func notePageSharingChangedAfterCommit(app core.App, workspaceID string) {
	if workspaceID == "" {
		return
	}
	note := func() {
		workspacePageListWatches.Range(func(_, watch any) bool {
			w := watch.(*workspacePageListWatch)
			w.mu.Lock()
			for waiter := range w.waiters {
				if waiter.workspaceID == workspaceID {
					waiter.sharing = true
				}
			}
			w.mu.Unlock()
			return true
		})
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				note()
			}
			return nil
		})
		return
	}
	note()
}
