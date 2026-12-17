package app

// Everyone's open screens follow whether the server takes changes as it
// moves: a paired primary pausing, cut off from its backup place where its
// standby may take over, going on once it reaches it again, or finding its
// data moved to the server that took it over. Each change socket says
// {"standing":true} (workspace_change_socket.go) and the band over the
// screens reads it again at once; it read it every 15 seconds, so a pause
// showed 5 to 15 seconds after it began, while what people typed meanwhile
// waited without a word (2026-12-16).

// serverStandingChanged tells every open change socket.
func serverStandingChanged() {
	workspacePageListWatches.Range(func(_, watch any) bool {
		w := watch.(*workspacePageListWatch)
		w.mu.Lock()
		for waiter := range w.waiters {
			waiter.standing = true
		}
		w.mu.Unlock()
		return true
	})
}

// notePaused keeps whether this server takes no changes for its pause, and
// tells the open screens when that moves.
func (runner *replicationRunner) notePaused(paused bool) {
	if runner.paused.Swap(paused) != paused {
		serverStandingChanged()
	}
	runner.notePausedRemoteAccess(paused)
}
