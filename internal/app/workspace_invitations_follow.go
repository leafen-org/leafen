package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A workspace's waiting invitations are listed in its People, each saying
// what became of its mail — waiting its turn, failed, or neither. One made or
// cancelled, one an account joins by, and a try or a turn of the mail line
// that changes what its row says, tell the open screens of the workspace as
// a change of its People does: their change sockets say so, and an open
// People list reads itself again within about a second rather than at its
// next opening (2026-12-15: a mail server that took five seconds to fail
// left the row and the line above it saying the mail went).

// noteWorkspaceInvitationsChangedAfterCommit marks, once the change commits
// (at once outside a transaction), the waits of everyone with the workspace
// open on every server watch, as notePeopleChangedAfterCommit does; no
// People row follows, as no invitation is one.
func noteWorkspaceInvitationsChangedAfterCommit(app core.App, workspaceID string) {
	if workspaceID == "" {
		return
	}
	wakeAfterCommit(app, func() {
		workspacePageListWatches.Range(func(_, watch any) bool {
			w := watch.(*workspacePageListWatch)
			w.mu.Lock()
			for waiter := range w.waiters {
				if waiter.workspaceID == workspaceID {
					waiter.people = true
				}
			}
			w.mu.Unlock()
			return true
		})
	})
}
