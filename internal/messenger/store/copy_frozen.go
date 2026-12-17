package store

import "time"

// A copy of another server's channel stays shared while the invitation it
// was taken by stands — accepted, or approved. Its sharing ends as that is
// revoked: its host took this server off it, or one of the two
// organizations disconnected the other. Archived then, it is frozen, as
// Slack's ("archived and frozen when an organization is disconnected"):
// never brought back here. One archived here while it is still shared is
// only archived, and may be brought back.

// copyFrozen is whether a conversation (c) is such a frozen copy.
const copyFrozen = `c.host_server IS NOT NULL AND c.archived_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM connect_invites
		WHERE conversation = c.pk AND direction = 'incoming' AND status IN ('accepted', 'approved'))`

// stepFrozenCopies keeps every copy archived before as it was taken then:
// frozen, its sharing ended.
const stepFrozenCopies = `
UPDATE connect_invites SET status = 'revoked' WHERE direction = 'incoming' AND status IN ('accepted', 'approved')
	AND conversation IN (SELECT pk FROM conversations WHERE host_server IS NOT NULL AND archived_at IS NOT NULL);
`

// EndCopy ends a copy's sharing here: the invitation it was taken by is
// revoked.
func (w *Writer) EndCopy(conversation int64, at time.Time) error {
	_, err := w.exec(`UPDATE connect_invites SET status = 'revoked', decided_at = ? WHERE conversation = ? AND direction = 'incoming'
		AND status IN ('accepted', 'approved')`, at.Unix(), conversation)
	return err
}
