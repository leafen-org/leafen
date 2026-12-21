package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepDMInvites keeps invitations to direct messages a person here sends to
// someone of another organization by email (Slack Connect DMs): its
// conversation is made once it is accepted.
const stepDMInvites = `
CREATE TABLE dm_invites (
	id TEXT PRIMARY KEY,
	invited_by INTEGER NOT NULL REFERENCES users(pk),
	org TEXT NOT NULL,
	workspace TEXT NOT NULL,
	email TEXT NOT NULL,
	secret TEXT NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('pending', 'accepted', 'revoked')),
	conversation INTEGER REFERENCES conversations(pk),
	created_at INTEGER NOT NULL,
	decided_at INTEGER
) STRICT;
CREATE INDEX dm_invites_by ON dm_invites(invited_by, status);
`

// DMInvite is an invitation to direct messages sent to another
// organization's person by email.
type DMInvite struct {
	ID                      string
	InvitedBy               int64
	Org, Workspace, Email   string
	Secret                  Secret
	Status                  string
	Conversation, CreatedAt int64
	// MadeMs is when it was made, in Unix milliseconds (stepCutMoments).
	MadeMs int64
}

func (w *Writer) AddDMInvite(one DMInvite) error {
	_, err := w.exec(`INSERT INTO dm_invites (id, invited_by, org, workspace, email, secret, status, created_at, made_ms) VALUES (?, ?, ?, ?, ?, ?, 'pending', ?, nullif(?, 0))`,
		one.ID, one.InvitedBy, one.Org, one.Workspace, one.Email, one.Secret, one.CreatedAt, one.MadeMs)
	return err
}

func (store *Store) DMInviteByID(ctx context.Context, id string) (DMInvite, error) {
	one := DMInvite{}
	var conversation sql.NullInt64
	err := store.db.QueryRowContext(ctx, `SELECT id, invited_by, org, workspace, email, secret, status, conversation, created_at, `+madeMs+` FROM dm_invites WHERE id = ?`, id).
		Scan(&one.ID, &one.InvitedBy, &one.Org, &one.Workspace, &one.Email, &one.Secret, &one.Status, &conversation, &one.CreatedAt, &one.MadeMs)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	one.Conversation = conversation.Int64
	return one, err
}

// TakeDMInvite marks an invitation accepted, with the direct messages made.
func (w *Writer) TakeDMInvite(id string, conversation, at int64) error {
	_, err := w.exec(`UPDATE dm_invites SET status = 'accepted', conversation = ?, decided_at = ? WHERE id = ? AND status = 'pending'`, conversation, at, id)
	return err
}
