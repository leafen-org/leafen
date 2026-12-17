package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepCopiesComing keeps, for a copy of another server's channel, how far
// its messages of before came: those older than before (0 for none yet) are
// still the host's to send, a page at a time, newest first. A copy with no
// row has them all.
const stepCopiesComing = `
CREATE TABLE copies_coming (
	conversation INTEGER PRIMARY KEY REFERENCES conversations(pk) ON DELETE CASCADE,
	before INTEGER NOT NULL DEFAULT 0
) STRICT;
`

// Fill has a copy's messages of before asked of its host, from the newest.
func (w *Writer) Fill(conversation int64) error {
	_, err := w.exec(`INSERT INTO copies_coming (conversation) VALUES (?) ON CONFLICT DO UPDATE SET before = 0`, conversation)
	return err
}

// Filled says how far a copy's messages came, 0 for all of them.
func (w *Writer) Filled(conversation, before int64) error {
	if before == 0 {
		_, err := w.exec(`DELETE FROM copies_coming WHERE conversation = ?`, conversation)
		return err
	}
	_, err := w.exec(`UPDATE copies_coming SET before = ? WHERE conversation = ?`, before, conversation)
	return err
}

// FilledTo is how far a copy's messages came, false for one with them all.
func (store *Store) FilledTo(ctx context.Context, conversation int64) (int64, bool, error) {
	var before int64
	err := store.db.QueryRowContext(ctx, `SELECT before FROM copies_coming WHERE conversation = ?`, conversation).Scan(&before)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return before, err == nil, err
}

// Filling are the copies whose messages are still coming.
func (store *Store) Filling(ctx context.Context) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation FROM copies_coming`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []int64{}
	for rows.Next() {
		var conversation int64
		if err := rows.Scan(&conversation); err != nil {
			return nil, err
		}
		found = append(found, conversation)
	}
	return found, rows.Err()
}

// Whole is a page of everything said in a conversation before a time (0 for
// the newest) — its threads' replies among its messages —, newest first,
// with the reactions and files of each, the first messages of the threads
// whose replies are in it though they are older than the page, and whether
// more is left.
func (store *Store) Whole(ctx context.Context, conversation, before int64, limit int) (page, parents []Stored, more bool, err error) {
	if before <= 0 {
		before = 1 << 62
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+` FROM messages AS m
		WHERE m.conversation = ? AND m.ts < ? AND (m.deleted_at IS NULL OR m.reply_count > 0) ORDER BY m.ts DESC LIMIT ?`, conversation, before, limit+1)
	if err != nil {
		return nil, nil, false, err
	}
	if page, err = collect(rows); err != nil {
		return nil, nil, false, err
	}
	if more = len(page) > limit; more {
		page = page[:limit]
	}
	if err := store.gather(ctx, conversation, page); err != nil {
		return nil, nil, false, err
	}
	here := map[int64]bool{}
	for _, message := range page {
		here[message.TS] = true
	}
	for _, message := range page {
		if message.ThreadTS == 0 || here[message.ThreadTS] {
			continue
		}
		here[message.ThreadTS] = true
		parent, err := store.Message(ctx, conversation, message.ThreadTS)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, nil, false, err
		}
		parents = append(parents, parent)
	}
	return page, parents, more, nil
}

// CopyOf is the copy here of a channel another server keeps, by its ID
// there; ErrNotFound when there is none.
func (store *Store) CopyOf(ctx context.Context, server, channel string) (int64, error) {
	var pk int64
	err := store.db.QueryRowContext(ctx, `SELECT pk FROM conversations WHERE id = ? AND host_server = ?`, channel, server).Scan(&pk)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return pk, err
}

// Limited says whether a server's people only post in a conversation, never
// bringing others of theirs in: every invitation it took is so limited.
func (store *Store) Limited(ctx context.Context, conversation int64, server string) (bool, error) {
	var limited bool
	err := store.db.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM connect_invites WHERE conversation = ? AND server = ? AND status = 'approved'
		AND direction = 'outgoing' AND limited = 0)`, conversation, server).Scan(&limited)
	return limited, err
}
