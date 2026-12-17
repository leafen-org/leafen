package app

import "time"

// A standby that read its pairing still on and, a moment later, named itself
// the replica's owner may do so just after its primary let it go: the
// primary's last read of the owner, as it let go, came before the standby's
// write. Reading the owner every few seconds as it beats, the primary then
// finds it moved, unless it lost the place meanwhile: no standby paired any
// more, it went on taking changes beside the standby that took over, until
// the place came back to it and it stopped, what it had taken lost
// (2026-12-16: both took changes for over a minute). So for a while after it
// lets its standby go, a primary that can't read the owner as its own pauses
// as a paired one does, and one paused as it let go stays so until it reads
// it; once it reads it so that long after, the standby can no longer have
// taken over, and it goes on alone.

// replicaLetGoSettle is how long after letting its standby go a primary still
// reads the owner before it goes on alone: as long as a standby waits for a
// primary's beat to stand still.
const replicaLetGoSettle = replicaTakeOverAfter

// ownerRead notes the replica's owner read as this server's at at, which
// settles a standby let go that long before.
func (lease *primaryLease) ownerRead(at time.Time) {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	lease.ownerReadAt = at
	if at.After(lease.letGoAt) {
		lease.letGoPaused = false
	}
	if !lease.letGoAt.IsZero() && sinceBoth(lease.letGoAt, at) >= replicaLetGoSettle {
		lease.letGoAt = time.Time{}
	}
}

// letGoUnread is whether a primary that let its standby go, not settled yet,
// hasn't read the owner as its own since it was paused as it let go, or for
// as long as a paired one pauses after. The lease's lock is held.
func (lease *primaryLease) letGoUnread(now time.Time) bool {
	if lease.letGoAt.IsZero() {
		return false
	}
	if lease.letGoPaused {
		return true
	}
	last := lease.letGoAt
	if lease.ownerReadAt.After(last) {
		last = lease.ownerReadAt
	}
	return sinceBoth(last, now) >= replicaPauseAfter
}
