package store

import (
	"context"
	"encoding/json"
	"errors"
)

// DiscoveryExport is what administrators asked to be gathered of some people
// and conversations, of every kind, with what was changed and deleted as far
// as it is kept.
type DiscoveryExport struct {
	ID, Org string
	// Query is what it gathers, as JSON (DiscoveryQuery).
	Query     DiscoveryQuery
	By        int64
	CreatedAt int64
}

// DiscoveryQuery is whose conversations, and which others, between two times
// (Unix seconds, 0 for open).
type DiscoveryQuery struct {
	Users    []string `json:"users,omitempty"`
	Channels []string `json:"channels,omitempty"`
	From     int64    `json:"from,omitempty"`
	To       int64    `json:"to,omitempty"`
}

// AddDiscovery notes one asked for.
func (w *Writer) AddDiscovery(one DiscoveryExport) error {
	query, err := json.Marshal(one.Query)
	if err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO ediscovery_exports (id, org, requested_by, query, status, created_at) VALUES (?, ?, ?, ?, 'ready', ?)`, one.ID, one.Org, one.By, string(query), one.CreatedAt)
	return err
}

// Discoveries are those an organization's administrators asked for, the
// latest first; id names one alone.
func (store *Store) Discoveries(ctx context.Context, org, id string) ([]DiscoveryExport, error) {
	return store.DiscoveriesBefore(ctx, org, id, 1<<60, "", 200)
}

// DiscoveriesBefore are an organization's exports made before one (a time
// and an ID), the latest first, or the one id names.
func (store *Store) DiscoveriesBefore(ctx context.Context, org, id string, before int64, after string, limit int) ([]DiscoveryExport, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, org, ifnull(requested_by, 0), query, created_at FROM ediscovery_exports
		WHERE org = ?1 AND (?2 = '' OR id = ?2) AND (created_at < ?3 OR created_at = ?3 AND id > ?4) ORDER BY created_at DESC, id LIMIT ?5`, org, id, before, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []DiscoveryExport{}
	for rows.Next() {
		one, query := DiscoveryExport{}, ""
		if err := errors.Join(rows.Scan(&one.ID, &one.Org, &one.By, &query, &one.CreatedAt), json.Unmarshal([]byte(query), &one.Query)); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// ConversationsOf are the conversations of every kind some people are in or
// wrote in, with those named, deleted ones too.
func (store *Store) ConversationsOf(ctx context.Context, org string, people []int64, named []int64) ([]Channel, error) {
	users, err := json.Marshal(people)
	if err != nil {
		return nil, err
	}
	places, err := json.Marshal(named)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+channelColumns+` FROM conversations AS c LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
		WHERE c.org = ?2 AND (c.pk IN (SELECT value FROM json_each(?4))
			OR EXISTS (SELECT 1 FROM conversation_members WHERE conversation = c.pk AND user IN (SELECT value FROM json_each(?3)))
			OR EXISTS (SELECT 1 FROM conversation_members_aside WHERE conversation = c.pk AND user IN (SELECT value FROM json_each(?3)))
			OR EXISTS (SELECT 1 FROM messages WHERE user IN (SELECT value FROM json_each(?3)) AND conversation = c.pk)) ORDER BY c.pk`, 0, org, string(users), string(places))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Channel{}
	for rows.Next() {
		one, err := scanChannel(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// GivenIn are the canvases and lists of people and conversations of an
// organization that were there between two times (Unix seconds) — theirs,
// given to them or in their messages —, deleted ones a hold or a rule keeps
// among them, by when they were made.
func (store *Store) GivenIn(ctx context.Context, org string, people, conversations []int64, from, to int64) ([]File, error) {
	users, err := json.Marshal(append([]int64{}, people...))
	if err != nil {
		return nil, err
	}
	places, err := json.Marshal(append([]int64{}, conversations...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+fileColumns+` FROM files AS f WHERE f.org = ?1 AND f.filetype IN `+givenKinds+` AND `+hasContent+`
		AND f.created_at < ?5 AND f.updated_at >= ?4 AND (f.user IN (SELECT value FROM json_each(?2)) OR f.home IN (SELECT value FROM json_each(?3))
			OR EXISTS (SELECT 1 FROM file_access WHERE file = f.pk AND conversation IN (SELECT value FROM json_each(?3)))
			OR EXISTS (SELECT 1 FROM file_shares WHERE file = f.pk AND conversation IN (SELECT value FROM json_each(?3)))) ORDER BY f.created_at, f.pk`,
		org, string(users), string(places), from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []File{}
	for rows.Next() {
		file, err := scanFile(rows.Scan)
		if err != nil {
			return nil, err
		}
		found = append(found, file)
	}
	return found, rows.Err()
}

// Written is a page of everything written in a conversation, deleted
// messages too, after a time and before another.
func (store *Store) Written(ctx context.Context, conversation, after, before int64, limit int) ([]Stored, error) {
	return store.pageOf(ctx, conversation, `m.conversation = ? AND m.ts > ? AND m.ts < ? ORDER BY m.ts LIMIT ?`, conversation, after, before, limit)
}
