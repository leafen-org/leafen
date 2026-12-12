package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// An MCP connection's settings follow a change made elsewhere into its
// person's open screens — its agent turning "모두 맡기기(묻지 않음)" on or off
// in their conversation, or the person in another tab or on another device
// changing it, the tools or the pages it reaches: the person's change
// sockets say {"connections":true} (workspace_change_socket.go), and an open
// token page reads its settings again (DeveloperMcpTokenPage.tsx), so the
// switch shows what holds (2026-12-09: an agent turned "묻지 않음" on with its
// person's yes, and the open page still showed it off until reloaded — a
// press there would have saved the opposite of what the person saw).

// noteMCPConnectionsChanged marks, once the change commits (at once outside
// a transaction), the waits of the person's change sockets on every server
// watch: they say so within about a second.
func noteMCPConnectionsChanged(app core.App, userID string) {
	if app == nil || userID == "" {
		return
	}
	note := func() {
		workspacePageListWatches.Range(func(_, watch any) bool {
			w := watch.(*workspacePageListWatch)
			w.mu.Lock()
			for waiter := range w.waiters {
				if waiter.userID == userID {
					waiter.connections = true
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
