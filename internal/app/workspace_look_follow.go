package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// noteWorkspaceLookChangedAfterCommit marks, once the change commits (at
// once outside a transaction), the waits of every open screen on every
// server watch as a workspace's name, icon, domain or landing page changed,
// or it stopped being an app's (its data kept as an ordinary workspace):
// their change sockets say so (workspace_change_socket.go), and their sidebar
// heads and workspace menus read the workspaces again within about a second,
// without a reload, so another member's open screen takes a new name. Its
// owner, its members and its guests have it in their lists wherever their
// screens are open; the word says neither which workspace nor how.
func noteWorkspaceLookChangedAfterCommit(app core.App) {
	wakeAfterCommit(app, func() {
		markWaiters(func(waiter *workspacePageListWaiter) { waiter.workspaces = true })
	})
}
