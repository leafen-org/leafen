package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepAgentViews keeps a code channel's tabs its agents set
// (agents.conversations.setView): a page of HTML, a diff (the channel's Code
// tab is one with no key), blocks, a canvas, a list or a pull request; each its
// owner's to change, but the Code tab anyone's.
const stepAgentViews = `
CREATE TABLE agent_views (
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	id TEXT NOT NULL,
	view_key TEXT NOT NULL DEFAULT '',
	type TEXT NOT NULL,
	name TEXT NOT NULL DEFAULT '',
	owner TEXT NOT NULL DEFAULT '',
	owner_bot INTEGER NOT NULL DEFAULT 0,
	body TEXT NOT NULL DEFAULT '{}',
	version INTEGER NOT NULL DEFAULT 1,
	added_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, id)
) STRICT, WITHOUT ROWID;
CREATE INDEX agent_views_key ON agent_views(conversation, view_key);
`

// AgentView is one of a code channel's tabs; Body holds what it shows.
type AgentView struct {
	Conversation int64
	ID, Key      string
	Type, Name   string
	Owner        string
	OwnerBot     int64
	Body         string
	Version      int64
	AddedAt      int64
}

func (store *Store) AgentViews(ctx context.Context, conversation int64) ([]AgentView, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, id, view_key, type, name, owner, owner_bot, body, version, added_at FROM agent_views
		WHERE conversation = ? ORDER BY id != 'code', added_at, id`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []AgentView{}
	for rows.Next() {
		one := AgentView{}
		if err := rows.Scan(&one.Conversation, &one.ID, &one.Key, &one.Type, &one.Name, &one.Owner, &one.OwnerBot, &one.Body, &one.Version, &one.AddedAt); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// PutAgentView keeps a tab, a new one or another version of one.
func (w *Writer) PutAgentView(one AgentView) error {
	_, err := w.exec(`INSERT INTO agent_views (conversation, id, view_key, type, name, owner, owner_bot, body, version, added_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (conversation, id) DO UPDATE SET type = excluded.type, name = excluded.name, body = excluded.body, version = excluded.version`,
		one.Conversation, one.ID, one.Key, one.Type, one.Name, one.Owner, one.OwnerBot, one.Body, one.Version, one.AddedAt)
	return err
}

// LastSaid is a conversation's newest message (not a reply) — whose, its kind
// and its metadata —, none where nothing was said.
func (w *Writer) LastSaid(conversation int64) (Stored, error) {
	last := Stored{}
	err := w.row(`SELECT ts, coalesce(user, 0), coalesce(subtype, ''), coalesce(metadata, '') FROM messages
		WHERE conversation = ? AND lane = 0 AND deleted_at IS NULL ORDER BY ts DESC LIMIT 1`, conversation).Scan(&last.TS, &last.User, &last.Subtype, &last.Metadata)
	if errors.Is(err, sql.ErrNoRows) {
		return Stored{}, nil
	}
	return last, err
}

func (w *Writer) DropAgentView(conversation int64, id string) error {
	_, err := w.exec(`DELETE FROM agent_views WHERE conversation = ? AND id = ?`, conversation, id)
	return err
}
