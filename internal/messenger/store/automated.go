package store

// A workspace's automated messages and channel prefixes, as Slack's
// customize pages keep them: words people say and the answers the workspace
// gives in its own name; the standard beginnings its channels' names take.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// stepAutomated keeps both.
const stepAutomated = `
CREATE TABLE auto_replies (
	id TEXT PRIMARY KEY,
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	keywords TEXT NOT NULL,
	replies TEXT NOT NULL,
	edited_by INTEGER REFERENCES users(pk),
	edited_at INTEGER NOT NULL
) STRICT;
CREATE INDEX auto_replies_workspace ON auto_replies(workspace, edited_at);
CREATE TABLE channel_prefixes (
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	prefix TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	added_by INTEGER REFERENCES users(pk),
	added_at INTEGER NOT NULL,
	PRIMARY KEY (workspace, prefix)
) STRICT, WITHOUT ROWID;
`

// AutoReply is an automated message: what someone says that it answers,
// and the answers, one picked each time.
type AutoReply struct {
	ID, Workspace     string
	Keywords, Replies []string
	EditedBy          int64
	EditedAt          int64
}

// AutoReplies are a workspace's automated messages, the oldest first.
func (store *Store) AutoReplies(ctx context.Context, workspace string) ([]AutoReply, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, workspace, keywords, replies, ifnull(edited_by, 0), edited_at FROM auto_replies
		WHERE workspace = ? ORDER BY edited_at, id`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []AutoReply{}
	for rows.Next() {
		one := AutoReply{}
		var keywords, replies string
		if err := rows.Scan(&one.ID, &one.Workspace, &keywords, &replies, &one.EditedBy, &one.EditedAt); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(keywords), &one.Keywords), json.Unmarshal([]byte(replies), &one.Replies)); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// SaveAutoReply adds an automated message or changes one.
func (w *Writer) SaveAutoReply(one AutoReply) error {
	keywords, err := json.Marshal(one.Keywords)
	if err != nil {
		return err
	}
	replies, err := json.Marshal(one.Replies)
	if err != nil {
		return err
	}
	var editor any
	if one.EditedBy != 0 {
		editor = one.EditedBy
	}
	_, err = w.exec(`INSERT INTO auto_replies (id, workspace, keywords, replies, edited_by, edited_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET keywords = excluded.keywords, replies = excluded.replies, edited_by = excluded.edited_by, edited_at = excluded.edited_at`,
		one.ID, one.Workspace, string(keywords), string(replies), editor, one.EditedAt)
	return err
}

// DeleteAutoReply takes a workspace's automated message away.
func (w *Writer) DeleteAutoReply(workspace, id string) error {
	result, err := w.exec(`DELETE FROM auto_replies WHERE workspace = ? AND id = ?`, workspace, id)
	if err != nil {
		return err
	}
	if gone, _ := result.RowsAffected(); gone == 0 {
		return ErrNotFound
	}
	return nil
}

// ChannelPrefix is a standard beginning of a workspace's channel names; one
// nobody added (AddedBy 0) is the messenger's own.
type ChannelPrefix struct {
	Prefix, Description string
	AddedBy, AddedAt    int64
}

// ChannelPrefixes are a workspace's channel prefixes, the oldest first.
func (store *Store) ChannelPrefixes(ctx context.Context, workspace string) ([]ChannelPrefix, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT prefix, description, ifnull(added_by, 0), added_at FROM channel_prefixes
		WHERE workspace = ? ORDER BY added_at, prefix`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ChannelPrefix{}
	for rows.Next() {
		one := ChannelPrefix{}
		if err := rows.Scan(&one.Prefix, &one.Description, &one.AddedBy, &one.AddedAt); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// AddChannelPrefix adds a channel prefix to a workspace; ErrTaken if it
// has it already.
func (w *Writer) AddChannelPrefix(workspace string, one ChannelPrefix) error {
	var adder any
	if one.AddedBy != 0 {
		adder = one.AddedBy
	}
	result, err := w.exec(`INSERT INTO channel_prefixes (workspace, prefix, description, added_by, added_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, workspace, one.Prefix, one.Description, adder, one.AddedAt)
	if err != nil {
		return err
	}
	if added, _ := result.RowsAffected(); added == 0 {
		return ErrTaken
	}
	return nil
}

// RemoveChannelPrefix takes a workspace's channel prefix away.
func (w *Writer) RemoveChannelPrefix(workspace, prefix string) error {
	result, err := w.exec(`DELETE FROM channel_prefixes WHERE workspace = ? AND prefix = ?`, workspace, prefix)
	if err != nil {
		return err
	}
	if gone, _ := result.RowsAffected(); gone == 0 {
		return ErrNotFound
	}
	return nil
}

// SeedOnce runs seed the first time a workspace asks under a name, as a
// workspace's first prefixes are put in once; whether it ran.
func (w *Writer) SeedOnce(workspace, name string, seed func() error) (bool, error) {
	var had string
	err := w.row(`SELECT value FROM workspace_settings WHERE workspace = ? AND key = ?`, workspace, name).Scan(&had)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if err := seed(); err != nil {
		return false, err
	}
	return true, w.SetWorkspaceSetting(workspace, name, "1")
}
