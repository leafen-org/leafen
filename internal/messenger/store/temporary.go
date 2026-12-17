package store

import (
	"context"
	"time"
)

// stepTemporaryMembers lets a person join a channel for a while, as Slack's
// "참여…" (today only, 48 hours, a week): they leave it when the time comes,
// unless they keep the membership first.
const stepTemporaryMembers = `
ALTER TABLE conversation_members ADD COLUMN leave_at INTEGER;
CREATE INDEX conversation_members_leave_at ON conversation_members(leave_at) WHERE leave_at IS NOT NULL;
`

// SetLeaveAt sets when a member leaves a conversation (unix seconds), or
// keeps them in it for good (0).
func (w *Writer) SetLeaveAt(conversation, user, at int64) error {
	var when any
	if at > 0 {
		when = at
	}
	_, err := w.exec(`UPDATE conversation_members SET leave_at = ? WHERE conversation = ? AND user = ?`, when, conversation, user)
	return err
}

// LeaveIfDue takes a member out of a conversation when their time in it
// has come, saying whether it had.
func (w *Writer) LeaveIfDue(conversation, user int64, now time.Time) (bool, error) {
	result, err := w.exec(`DELETE FROM conversation_members WHERE conversation = ? AND user = ? AND leave_at IS NOT NULL AND leave_at <= ?`,
		conversation, user, seconds(now))
	if err != nil {
		return false, err
	}
	left, err := result.RowsAffected()
	return left > 0, err
}

// Membership is one person's place in one conversation.
type Membership struct {
	Conversation, User int64
	// Account is the person's account, who hears they left.
	Account string
}

// DueLeaves are the memberships whose time has come.
func (store *Store) DueLeaves(ctx context.Context, now time.Time) ([]Membership, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT cm.conversation, cm.user, ifnull(u.account_id, '')
		FROM conversation_members AS cm JOIN users AS u ON u.pk = cm.user
		WHERE cm.leave_at IS NOT NULL AND cm.leave_at <= ?`, seconds(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := []Membership{}
	for rows.Next() {
		var one Membership
		if err := rows.Scan(&one.Conversation, &one.User, &one.Account); err != nil {
			return nil, err
		}
		due = append(due, one)
	}
	return due, rows.Err()
}
