package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepChannelReminders keeps the reminders set for a whole conversation
// ("/remind #channel …"): who set them, what they say and when they come; one
// that comes once is let go once it has come.
const stepChannelReminders = `
CREATE TABLE channel_reminders (
	id TEXT PRIMARY KEY,
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	text TEXT NOT NULL,
	due_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX channel_reminders_due ON channel_reminders(due_at);
CREATE INDEX channel_reminders_in ON channel_reminders(conversation, due_at);
`

// stepChannelRemindersRepeat keeps how a conversation's reminder comes again
// and again; "" for one that comes once.
const stepChannelRemindersRepeat = `ALTER TABLE channel_reminders ADD COLUMN recurrence TEXT NOT NULL DEFAULT '';`

// ChannelReminder is a reminder set for a whole conversation.
type ChannelReminder struct {
	ID           string
	Conversation int64
	User         int64
	Text         string
	DueAt        int64
	CreatedAt    int64
	Repeat       string
}

// AddChannelReminder keeps a reminder for a conversation.
func (w *Writer) AddChannelReminder(one ChannelReminder) error {
	_, err := w.exec(`INSERT INTO channel_reminders (id, conversation, user, text, due_at, created_at, recurrence) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		one.ID, one.Conversation, one.User, one.Text, one.DueAt, one.CreatedAt, one.Repeat)
	return err
}

// PutOffChannelReminder has a conversation's reminder that comes again and
// again come next at a later time.
func (w *Writer) PutOffChannelReminder(id string, next int64) error {
	_, err := w.exec(`UPDATE channel_reminders SET due_at = ? WHERE id = ?`, next, id)
	return err
}

// DropChannelReminder lets a conversation's reminder go; ErrNotFound when
// it has none by that ID.
func (w *Writer) DropChannelReminder(id string, conversation int64) error {
	result, err := w.exec(`DELETE FROM channel_reminders WHERE id = ? AND conversation = ?`, id, conversation)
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

// ChannelReminderByID is a reminder set for a conversation, by its ID.
func (store *Store) ChannelReminderByID(ctx context.Context, id string) (ChannelReminder, error) {
	one := ChannelReminder{}
	err := store.db.QueryRowContext(ctx, `SELECT id, conversation, user, text, due_at, created_at, recurrence FROM channel_reminders WHERE id = ?`, id).
		Scan(&one.ID, &one.Conversation, &one.User, &one.Text, &one.DueAt, &one.CreatedAt, &one.Repeat)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// ChannelReminders are the reminders still to come in a conversation (in
// all of them, for 0), soonest first; by, when not 0, only those one set.
func (store *Store) ChannelReminders(ctx context.Context, conversation, by int64) ([]ChannelReminder, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, conversation, user, text, due_at, created_at, recurrence FROM channel_reminders
		WHERE (?1 = 0 OR conversation = ?1) AND (?2 = 0 OR user = ?2) ORDER BY due_at, id`, conversation, by)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ChannelReminder{}
	for rows.Next() {
		one := ChannelReminder{}
		if err := rows.Scan(&one.ID, &one.Conversation, &one.User, &one.Text, &one.DueAt, &one.CreatedAt, &one.Repeat); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// DueChannelReminders are the conversations' reminders whose time came.
func (store *Store) DueChannelReminders(ctx context.Context, now time.Time) ([]ChannelReminder, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, conversation, user, text, due_at, created_at, recurrence FROM channel_reminders WHERE due_at <= ? ORDER BY due_at, id LIMIT 200`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ChannelReminder{}
	for rows.Next() {
		one := ChannelReminder{}
		if err := rows.Scan(&one.ID, &one.Conversation, &one.User, &one.Text, &one.DueAt, &one.CreatedAt, &one.Repeat); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}
