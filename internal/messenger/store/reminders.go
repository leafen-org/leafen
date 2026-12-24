package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Reminder is one a person set for themselves that comes again and again:
// one that comes once is a to-do of theirs with a due time.
type Reminder struct {
	ID     string
	User   int64
	Text   string
	DueAt  int64
	Repeat string
}

const reminderFields = `SELECT id, user, text, time_at, recurrence FROM reminders WHERE recurrence IS NOT NULL AND deleted_at IS NULL AND completed_at IS NULL`

// AddReminder keeps a person's reminder that comes again and again.
func (w *Writer) AddReminder(one Reminder, at time.Time) error {
	_, err := w.exec(`INSERT INTO reminders (id, creator, user, text, time_at, recurrence, created_at) VALUES (?1, ?2, ?2, ?3, ?4, ?5, ?6)`,
		one.ID, one.User, one.Text, one.DueAt, one.Repeat, at.Unix())
	return err
}

// DropReminder lets a person's reminder go; ErrNotFound when it isn't theirs.
func (w *Writer) DropReminder(id string, user int64) error {
	result, err := w.exec(`DELETE FROM reminders WHERE id = ? AND user = ? AND recurrence IS NOT NULL`, id, user)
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

// ReminderComes brings a person's reminder now, and next at a later time:
// their to-do of it, todo, is due as the reminder said, open again where they
// finished it the last time — one to-do however often it comes, so those left
// undone never pile up —, and on their activity.
func (w *Writer) ReminderComes(one Reminder, todo string, next int64, at time.Time) error {
	if _, err := w.exec(`UPDATE reminders SET time_at = ? WHERE id = ?`, next, one.ID); err != nil {
		return err
	}
	if _, err := w.exec(`INSERT INTO todos (id, user, title, due_at, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?5)
		ON CONFLICT (id) DO UPDATE SET due_at = ?4, status = 'open', completed_at = NULL, snoozed_until = NULL, updated_at = ?5`,
		todo, one.User, one.Text, one.DueAt, at.Unix()); err != nil {
		return err
	}
	return w.Remind(DueReminder{Todo: todo, User: one.User, DueAt: one.DueAt})
}

// ReminderOf is a person's reminder that comes again and again, by its ID.
func (store *Store) ReminderOf(ctx context.Context, user int64, id string) (Reminder, error) {
	one := Reminder{}
	err := store.db.QueryRowContext(ctx, reminderFields+` AND user = ? AND id = ?`, user, id).Scan(&one.ID, &one.User, &one.Text, &one.DueAt, &one.Repeat)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// Reminders are a person's reminders that come again and again, the soonest first.
func (store *Store) Reminders(ctx context.Context, user int64) ([]Reminder, error) {
	return store.reminders(ctx, reminderFields+` AND user = ? ORDER BY time_at, id`, user)
}

// DueRepeating are everyone's reminders that come again and again whose time came.
func (store *Store) DueRepeating(ctx context.Context, now time.Time) ([]Reminder, error) {
	return store.reminders(ctx, reminderFields+` AND time_at <= ? ORDER BY time_at, id LIMIT 200`, now.Unix())
}

func (store *Store) reminders(ctx context.Context, query string, args ...any) ([]Reminder, error) {
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Reminder{}
	for rows.Next() {
		one := Reminder{}
		if err := rows.Scan(&one.ID, &one.User, &one.Text, &one.DueAt, &one.Repeat); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}
