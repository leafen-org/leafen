package store

import (
	"context"
	"database/sql"
	"errors"
)

// bigPublicChannel is how many members a public channel has past which a
// join line is left out while a workspace keeps them to the small ones
// (the lines turned off for the big ones: more than 20).
const bigPublicChannel = 20

// JoinLineSaid says whether a line of someone joining (or leaving) goes into
// a conversation: always while its workspace shows them (shown); without,
// still on joining a private channel or a public one of 20 people or fewer,
// the joiner counted, and on leaving a private channel.
func (w *Writer) JoinLineSaid(conversation int64, joining, shown bool) (bool, error) {
	if shown {
		return true, nil
	}
	var kind string
	var members int
	err := w.row(`SELECT c.kind, (SELECT count(*) FROM conversation_members AS m WHERE m.conversation = c.pk)
		FROM conversations AS c WHERE c.pk = ?`, conversation).Scan(&kind, &members)
	if err != nil {
		return false, err
	}
	if kind != "public" {
		return true, nil
	}
	return joining && members <= bigPublicChannel, nil
}

// SetDefaultChannels makes channels those a workspace's new members come
// into beside its general channel, and no others.
func (w *Writer) SetDefaultChannels(workspace string, channels []int64) error {
	if _, err := w.exec(`UPDATE conversations SET prefs = json_remove(prefs, '$.default_for_new')
		WHERE pk IN (SELECT conversation FROM conversation_workspaces WHERE workspace = ?)
			AND json_extract(prefs, '$.default_for_new') IS NOT NULL`, workspace); err != nil {
		return err
	}
	return w.AddDefaultChannels(workspace, channels)
}

// AddDefaultChannels makes channels of a workspace ones its new members come
// into too, those there were staying so.
func (w *Writer) AddDefaultChannels(_ string, channels []int64) error {
	for _, channel := range channels {
		if err := w.MakeDefault(channel); err != nil {
			return err
		}
	}
	return nil
}

// DefaultChannels are the IDs of the channels a workspace's new members come
// into beside its general channel.
func (store *Store) DefaultChannels(ctx context.Context, workspace string) ([]string, error) {
	return store.channelIDs(ctx, `SELECT c.id FROM conversations AS c
		JOIN conversation_workspaces AS cw ON cw.conversation = c.pk
		WHERE cw.workspace = ? AND c.archived_at IS NULL AND c.is_general = 0 AND json_extract(c.prefs, '$.default_for_new') = 1
		ORDER BY c.name`, workspace)
}

// NewcomerChannels are the IDs of the channels every new member of a
// workspace comes into: its general channel and its default ones.
func (store *Store) NewcomerChannels(ctx context.Context, workspace string) ([]string, error) {
	return store.channelIDs(ctx, `SELECT c.id FROM conversations AS c
		JOIN conversation_workspaces AS cw ON cw.conversation = c.pk
		WHERE cw.workspace = ? AND c.archived_at IS NULL AND (c.is_general = 1 OR json_extract(c.prefs, '$.default_for_new') = 1)
		ORDER BY c.name`, workspace)
}

func (store *Store) channelIDs(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// formerDomain is the setting a workspace keeps for a domain it had: its
// old address still leads to it while no other workspace takes the name.
const formerDomain = "former_domain:"

// SetWorkspaceDomain gives a workspace a new domain, keeping its old one as a
// former.
func (w *Writer) SetWorkspaceDomain(workspace, old, domain string) error {
	if _, err := w.exec(`UPDATE workspaces SET domain = ? WHERE id = ?`, domain, workspace); err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM workspace_settings WHERE key = ?`, formerDomain+domain); err != nil {
		return err
	}
	return w.SetWorkspaceSetting(workspace, formerDomain+old, "1")
}

// WorkspaceAtDomain is the workspace a domain names: the one that has it now,
// else the last one that had it; "" for none.
func (store *Store) WorkspaceAtDomain(ctx context.Context, domain string) (string, error) {
	var id string
	err := store.db.QueryRowContext(ctx, `SELECT id FROM workspaces WHERE domain = ?
		UNION ALL SELECT workspace FROM workspace_settings WHERE key = ? LIMIT 1`, domain, formerDomain+domain).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// workspaceDnd are the do-not-disturb prefs a person who set none of their
// own takes from the workspace they first joined (its settings' default
// do-not-disturb hours).
var workspaceDnd = []string{"dnd_enabled", "dnd_start_hour", "dnd_end_hour"}

// fillWorkspaceDnd puts a workspace's default do-not-disturb hours in a
// person's prefs where they set none.
func (store *Store) fillWorkspaceDnd(ctx context.Context, user int64, prefs map[string]string) error {
	if prefs["dnd_enabled"] != "" && prefs["dnd_start_hour"] != "" && prefs["dnd_end_hour"] != "" {
		return nil
	}
	var on sql.NullInt64
	var start, end sql.NullString
	err := store.db.QueryRowContext(ctx, `SELECT json_extract(value, '$.dnd_enabled'), json_extract(value, '$.dnd_start_hour'), json_extract(value, '$.dnd_end_hour')
		FROM workspace_settings WHERE key = 'settings' AND workspace = (
			SELECT workspace FROM workspace_members WHERE user = ? AND left_at IS NULL ORDER BY joined_at LIMIT 1)`, user).Scan(&on, &start, &end)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	given := map[string]sql.NullString{"dnd_start_hour": start, "dnd_end_hour": end}
	if on.Valid {
		given["dnd_enabled"] = sql.NullString{String: map[bool]string{true: "true", false: "false"}[on.Int64 == 1], Valid: true}
	}
	for _, key := range workspaceDnd {
		if value := given[key]; prefs[key] == "" && value.Valid && value.String != "" {
			prefs[key] = value.String
		}
	}
	return nil
}
