package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrExists is a write of something the file already has.
var ErrExists = errors.New("messenger store: already there")

// Pin pins a message to its conversation.
func (w *Writer) Pin(conversation, ts, by int64, at time.Time) error {
	result, err := w.exec(`INSERT INTO pins (conversation, ts, pinned_by, pinned_at) VALUES (?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, conversation, ts, by, seconds(at))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrExists
	}
	_, err = w.exec(`UPDATE messages SET marks = marks | ? WHERE conversation = ? AND ts = ?`, MarkPin, conversation, ts)
	return err
}

// Unpin takes a message's pin away.
func (w *Writer) Unpin(conversation, ts int64) error {
	result, err := w.exec(`DELETE FROM pins WHERE conversation = ? AND ts = ?`, conversation, ts)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	_, err = w.exec(`UPDATE messages SET marks = marks & ~? WHERE conversation = ? AND ts = ?`, MarkPin, conversation, ts)
	return err
}

// Pinned is a pinned message: who pinned it and when.
type Pinned struct {
	Message  Stored
	PinnedBy int64
	PinnedAt int64
}

// Pins are a conversation's pinned messages, the newest pin first.
func (store *Store) Pins(ctx context.Context, conversation int64) ([]Pinned, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+`, ifnull(p.pinned_by, 0), p.pinned_at
		FROM pins AS p JOIN messages AS m ON m.conversation = p.conversation AND m.ts = p.ts
		WHERE p.conversation = ? AND m.deleted_at IS NULL ORDER BY p.pinned_at DESC, p.ts DESC`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pins := []Pinned{}
	for rows.Next() {
		pinned := Pinned{}
		message := &pinned.Message
		var repliers string
		if err := rows.Scan(append(storedFields(message, &repliers), &pinned.PinnedBy, &pinned.PinnedAt)...); err != nil {
			return nil, err
		}
		if err := keepRepliers(message, repliers); err != nil {
			return nil, err
		}
		pins = append(pins, pinned)
	}
	return pins, rows.Err()
}

// PinnedBy is who pinned a message, 0 when it isn't pinned.
func (store *Store) PinnedBy(ctx context.Context, conversation, ts int64) (int64, error) {
	var by sql.NullInt64
	err := store.db.QueryRowContext(ctx, `SELECT pinned_by FROM pins WHERE conversation = ? AND ts = ?`, conversation, ts).Scan(&by)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return by.Int64, err
}

// PinMark is who pinned a message (0 where that isn't known) and when
// (Unix seconds).
type PinMark struct{ By, At int64 }

// PinnersOf are who pinned each of a conversation's messages that stand,
// and when, by the message's time.
func (store *Store) PinnersOf(ctx context.Context, conversation int64) (map[int64]PinMark, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT p.ts, ifnull(p.pinned_by, 0), p.pinned_at
		FROM pins AS p JOIN messages AS m ON m.conversation = p.conversation AND m.ts = p.ts
		WHERE p.conversation = ? AND m.deleted_at IS NULL`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pinners := map[int64]PinMark{}
	for rows.Next() {
		var ts int64
		var mark PinMark
		if err := rows.Scan(&ts, &mark.By, &mark.At); err != nil {
			return nil, err
		}
		pinners[ts] = mark
	}
	return pinners, rows.Err()
}

// Save saves a message for later.
func (w *Writer) Save(user, conversation, ts int64, at time.Time) error {
	result, err := w.exec(`INSERT INTO saved_items (user, conversation, ts, saved_at) VALUES (?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, user, conversation, ts, seconds(at))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrExists
	}
	return nil
}

// Unsave takes a message out of someone's saved items.
func (w *Writer) Unsave(user, conversation, ts int64) error {
	result, err := w.exec(`DELETE FROM saved_items WHERE user = ? AND conversation = ? AND ts = ?`, user, conversation, ts)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SavedIn are the times of the messages of a conversation a person saved.
func (store *Store) SavedIn(ctx context.Context, user, conversation int64) (map[int64]bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT ts FROM saved_items WHERE user = ? AND conversation = ? AND state = 'in_progress'`,
		user, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saved := map[int64]bool{}
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return nil, err
		}
		saved[ts] = true
	}
	return saved, rows.Err()
}

// SavedItem is a message a person saved.
type SavedItem struct {
	Conversation string
	Message      Stored
	SavedAt      int64
}

// Saved are the messages a person saved and hasn't finished, the newest
// saved first.
func (store *Store) Saved(ctx context.Context, user int64) ([]SavedItem, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.id, `+storedColumns+`, s.saved_at
		FROM saved_items AS s JOIN messages AS m ON m.conversation = s.conversation AND m.ts = s.ts
		JOIN conversations AS c ON c.pk = s.conversation
		WHERE s.user = ? AND s.state = 'in_progress' AND m.deleted_at IS NULL ORDER BY s.saved_at DESC, s.id DESC`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SavedItem{}
	for rows.Next() {
		item := SavedItem{}
		message := &item.Message
		var repliers string
		if err := rows.Scan(append(append([]any{&item.Conversation}, storedFields(message, &repliers)...), &item.SavedAt)...); err != nil {
			return nil, err
		}
		if err := keepRepliers(message, repliers); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
