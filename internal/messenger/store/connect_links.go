package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// stepShareLinks lets a channel's invitation to other organizations be a
// link anyone may take for a while, as Slack's "share a link": its secret
// kept only as a hash (secret_hash), until when it lets people in
// (expires_at, Unix seconds), and, of an invitation someone took by such a
// link, the link it came by (link).
const stepShareLinks = `
ALTER TABLE connect_invites ADD COLUMN secret_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE connect_invites ADD COLUMN expires_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE connect_invites ADD COLUMN link TEXT NOT NULL DEFAULT '';
CREATE INDEX connect_invites_link ON connect_invites(link) WHERE link != '';
`

// ShareLinkHash is a share link's secret as it is kept: its SHA-256, in hex.
func ShareLinkHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// LinkTaken is the invitation a server's person — by their ID there — took
// by a share link.
func (store *Store) LinkTaken(ctx context.Context, link, server, user string) (ConnectInvite, error) {
	return scanConnectInvite(store.db.QueryRowContext(ctx, `SELECT `+connectInviteColumns+` FROM connect_invites
		WHERE link = ? AND server = ? AND json_extract(accepting, '$.accepting_user.id') = ? ORDER BY created_at DESC LIMIT 1`, link, server, user))
}

// TakeByLink keeps the invitation someone took by a share link, while the
// link still lets people in at a moment and they hold none by it yet: one
// turned off or run out meanwhile, or taken by them twice at once, takes
// nobody (ErrMoved).
func (w *Writer) TakeByLink(one ConnectInvite, at time.Time) error {
	return moved(w.exec(`INSERT INTO connect_invites (id, conversation, server, email, external_team, invited_by, status, created_at, secret, limited, direction, accepting,
		host, requested, note, made_ms, secret_hash, expires_at, link)
		SELECT ?1, ?2, ?3, nullif(?4, ''), nullif(?5, ''), nullif(?6, 0), ?7, ?8, '', ?9, 'outgoing', ?10, '', 0, '', nullif(?11, 0), '', 0, ?12
		WHERE EXISTS (SELECT 1 FROM connect_invites WHERE id = ?12 AND status = 'pending' AND expires_at > ?13)
			AND NOT EXISTS (SELECT 1 FROM connect_invites WHERE link = ?12 AND server = ?3 AND status IN ('accepted', 'approved')
				AND json_extract(accepting, '$.accepting_user.id') = json_extract(?10, '$.accepting_user.id'))`,
		one.ID, one.Conversation, one.Server, one.Email, one.Team, one.InvitedBy, one.Status, one.CreatedAt, one.Limited, one.Accepting, one.MadeMs, one.Link, at.Unix()))
}

// EndLink turns a share link off, and with it the invitations taken by it
// that wait on an administrator's approval: theirs are the IDs it answers.
// One off already stays so (ErrMoved).
func (w *Writer) EndLink(id string, at time.Time) ([]string, error) {
	if err := moved(w.exec(`UPDATE connect_invites SET status = 'revoked', decided_at = ? WHERE id = ? AND status = 'pending' AND expires_at > 0`, at.Unix(), id)); err != nil {
		return nil, err
	}
	rows, err := w.tx.QueryContext(w.ctx, `SELECT id FROM connect_invites WHERE link = ? AND status = 'accepted'`, id)
	if err != nil {
		return nil, err
	}
	waiting := []string{}
	for rows.Next() {
		var one string
		if err := rows.Scan(&one); err != nil {
			_ = rows.Close()
			return nil, err
		}
		waiting = append(waiting, one)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if _, err := w.exec(`UPDATE connect_invites SET status = 'revoked', decided_at = ? WHERE link = ? AND status = 'accepted'`, at.Unix(), id); err != nil {
		return nil, err
	}
	return waiting, nil
}

// Takers are this server's people who took a copy's invitations still
// standing — accepted or approved —, by their users.
func (store *Store) Takers(ctx context.Context, conversation int64) (map[int64]bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT invited_by FROM connect_invites WHERE conversation = ? AND direction = 'incoming'
		AND status IN ('accepted', 'approved') AND invited_by IS NOT NULL`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	takers := map[int64]bool{}
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		takers[user] = true
	}
	return takers, rows.Err()
}
