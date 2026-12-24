package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Hold is a legal hold: what some people wrote and what was said where they
// are, or what was said in some conversations, of a span of time, stays as
// it was — changed, deleted or past its time — until it is released.
type Hold struct {
	ID, Org, Name, About string
	// From and Until are its span, 0 for open.
	From, Until   int64
	People        []int64
	Conversations []int64
	CreatedBy     int64
	CreatedAt     int64
	ReleasedAt    int64
}

// heldMessage says whether a hold in force covers a message, m.
const heldMessage = `EXISTS (SELECT 1 FROM legal_holds AS h WHERE h.released_at IS NULL
	AND (h.starts_at IS NULL OR m.ts >= h.starts_at * 1000000) AND (h.ends_at IS NULL OR m.ts < h.ends_at * 1000000)
	AND (EXISTS (SELECT 1 FROM legal_hold_conversations AS k WHERE k.hold = h.id AND k.conversation = m.conversation)
		OR EXISTS (SELECT 1 FROM legal_hold_custodians AS k WHERE k.hold = h.id AND (k.user = m.user
			OR EXISTS (SELECT 1 FROM conversation_members AS cm WHERE cm.conversation = m.conversation AND cm.user = k.user)
			OR EXISTS (SELECT 1 FROM conversation_members_aside AS ca WHERE ca.conversation = m.conversation AND ca.user = k.user)))))`

// KeepHold makes a hold or changes one.
func (w *Writer) KeepHold(one Hold) error {
	if _, err := w.exec(`INSERT INTO legal_holds (id, org, name, description, starts_at, ends_at, created_by, created_at) VALUES (?, ?, ?, ?, nullif(?, 0), nullif(?, 0), ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, description = excluded.description, starts_at = excluded.starts_at, ends_at = excluded.ends_at`,
		one.ID, one.Org, one.Name, one.About, one.From, one.Until, one.CreatedBy, one.CreatedAt); err != nil {
		return err
	}
	for _, kept := range []struct {
		table, column string
		list          []int64
	}{{"legal_hold_custodians", "user", one.People}, {"legal_hold_conversations", "conversation", one.Conversations}} {
		if _, err := w.exec(`DELETE FROM `+kept.table+` WHERE hold = ?`, one.ID); err != nil {
			return err
		}
		for _, id := range kept.list {
			if _, err := w.exec(`INSERT INTO `+kept.table+` (hold, `+kept.column+`) VALUES (?, ?) ON CONFLICT DO NOTHING`, one.ID, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// ReleaseHold ends one: what no other hold covers goes as it would have.
func (w *Writer) ReleaseHold(org, id string, by int64, at time.Time) (name string, err error) {
	err = w.row(`UPDATE legal_holds SET released_by = ?, released_at = ? WHERE org = ? AND id = ? AND released_at IS NULL RETURNING name`, by, at.Unix(), org, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return name, err
}

// LegalHolds are an organization's, those in force first, the latest first.
func (store *Store) LegalHolds(ctx context.Context, org string) ([]Hold, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, org, name, description, ifnull(starts_at, 0), ifnull(ends_at, 0), ifnull(created_by, 0), created_at, ifnull(released_at, 0)
		FROM legal_holds WHERE org = ? ORDER BY released_at IS NOT NULL, created_at DESC, id`, org)
	if err != nil {
		return nil, err
	}
	holds := []Hold{}
	for rows.Next() {
		one := Hold{}
		if err := rows.Scan(&one.ID, &one.Org, &one.Name, &one.About, &one.From, &one.Until, &one.CreatedBy, &one.CreatedAt, &one.ReleasedAt); err != nil {
			rows.Close()
			return nil, err
		}
		holds = append(holds, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for at := range holds {
		if holds[at].People, err = store.numbers(ctx, `SELECT user FROM legal_hold_custodians WHERE hold = ?`, holds[at].ID); err != nil {
			return nil, err
		}
		if holds[at].Conversations, err = store.numbers(ctx, `SELECT conversation FROM legal_hold_conversations WHERE hold = ?`, holds[at].ID); err != nil {
			return nil, err
		}
	}
	return holds, nil
}

// keepOrDrop is what becomes of a message's words as it is deleted: under a
// hold its last ones are kept beside those before its changes; else those
// go with it.
func (w *Writer) keepOrDrop(conversation, ts int64, at time.Time) error {
	var held bool
	err := w.row(`SELECT `+keptMessage+` FROM messages AS m WHERE m.conversation = ? AND m.ts = ?`, conversation, ts).Scan(&held)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if !held {
		_, err := w.exec(`DELETE FROM message_edits WHERE conversation = ? AND ts = ?`, conversation, ts)
		return err
	}
	_, err = w.exec(`INSERT INTO message_edits (conversation, ts, text, blocks, edited_ts) SELECT conversation, ts, text, blocks, ? FROM messages
		WHERE conversation = ? AND ts = ? AND deleted_at IS NULL`, at.UnixMicro(), conversation, ts)
	return err
}

// DropReleased lets go of what was kept of deleted messages by holds that
// are no longer, some at once, and says how much went.
func (w *Writer) DropReleased(limit int) (int64, error) {
	result, err := w.exec(`DELETE FROM message_edits WHERE id IN (SELECT e.id FROM message_edits AS e JOIN messages AS m ON m.conversation = e.conversation AND m.ts = e.ts
		WHERE m.deleted_at IS NOT NULL AND NOT `+keptMessage+` LIMIT ?)`, limit)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Edition is what a message said until a time: before it was changed, or
// before it was deleted.
type Edition struct {
	TS, Until, By int64
	Text, Blocks  string
}

// Editions are what a conversation's messages between two times said before
// they were changed or deleted, as far as is kept.
func (store *Store) Editions(ctx context.Context, conversation, after, before int64) (map[int64][]Edition, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT ts, edited_ts, ifnull(edited_by, 0), text, ifnull(blocks, '')
		FROM message_edits WHERE conversation = ? AND ts > ? AND ts < ? ORDER BY id`, conversation, after, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64][]Edition{}
	for rows.Next() {
		one := Edition{}
		if err := rows.Scan(&one.TS, &one.Until, &one.By, &one.Text, &one.Blocks); err != nil {
			return nil, err
		}
		found[one.TS] = append(found[one.TS], one)
	}
	return found, rows.Err()
}

// SetRetention has a conversation keep its messages for some days, 0 for
// good; nil goes by its workspace's rule.
func (w *Writer) SetRetention(conversation int64, days *int) error {
	_, err := w.exec(`UPDATE conversations SET retention_messages_days = ? WHERE pk = ?`, days, conversation)
	return err
}

// Retention is for how many days a conversation keeps its messages by a rule
// of its own, and whether it has one.
func (store *Store) Retention(ctx context.Context, conversation int64) (days int, own bool, err error) {
	var kept sql.NullInt64
	err = store.db.QueryRowContext(ctx, `SELECT retention_messages_days FROM conversations WHERE pk = ?`, conversation).Scan(&kept)
	return int(kept.Int64), kept.Valid, err
}

// stepChannelRules marks channels deleted whole, which nobody reads any
// more and whose messages go as no hold keeps them.
const stepChannelRules = `
ALTER TABLE conversations ADD COLUMN erased_at INTEGER;
`

// Erase deletes a channel: nobody is in it or finds it, its name is free,
// and its messages go with the next clean-up.
func (w *Writer) Erase(conversation int64, at time.Time) error {
	for _, change := range []string{
		`UPDATE conversations SET erased_at = ?2, archived_at = ifnull(archived_at, ?2), kind = 'private', name = 'deleted-' || lower(id), topic = '', purpose = '' WHERE pk = ?1 AND ?2 = ?2`,
		`DELETE FROM conversation_workspaces WHERE conversation = ?1 AND ?2 = ?2`,
		`DELETE FROM conversation_members WHERE conversation = ?1 AND ?2 = ?2`,
		`DELETE FROM conversation_members_aside WHERE conversation = ?1 AND ?2 = ?2`,
	} {
		if _, err := w.exec(change, conversation, at.Unix()); err != nil {
			return err
		}
	}
	return nil
}
