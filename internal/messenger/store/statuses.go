package store

import (
	"context"
	"database/sql"
	"strconv"
	"time"
)

// stepStatuses keeps the statuses people set to begin later, and the
// suggestion a status was taken from.
const stepStatuses = `
ALTER TABLE profiles ADD COLUMN status_canonical TEXT NOT NULL DEFAULT '';
CREATE INDEX profiles_status_expires ON profiles(status_expires_at) WHERE status_expires_at IS NOT NULL;

CREATE TABLE scheduled_statuses (
	id TEXT PRIMARY KEY,
	user INTEGER NOT NULL REFERENCES users(pk),
	org TEXT NOT NULL REFERENCES organizations(id),
	text TEXT NOT NULL,
	canonical TEXT NOT NULL DEFAULT '',
	emoji TEXT NOT NULL,
	starts_at INTEGER NOT NULL,
	ends_at INTEGER NOT NULL,
	pause INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	CHECK (ends_at > starts_at)
) STRICT;
CREATE INDEX scheduled_statuses_user ON scheduled_statuses(user, starts_at);
CREATE INDEX scheduled_statuses_starts ON scheduled_statuses(starts_at);
`

// pausedByStatus is the user_prefs key of a snooze that lasts as long as
// the person's status does.
const pausedByStatus = "_snoozed_by_status"

// ScheduledStatus is a status that begins later: from Start to End (unix
// seconds), pausing notifications with it when Pause.
type ScheduledStatus struct {
	ID, Org                string
	User                   int64
	Text, Canonical, Emoji string
	Start, End             int64
	Pause                  bool
}

// KeepScheduledStatus keeps a status that begins later, or changes one of
// the person's kept ones by its ID.
func (w *Writer) KeepScheduledStatus(status ScheduledStatus, at time.Time) error {
	result, err := w.exec(`INSERT INTO scheduled_statuses (id, user, org, text, canonical, emoji, starts_at, ends_at, pause, created_at)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10)
		ON CONFLICT (id) DO UPDATE SET text = excluded.text, canonical = excluded.canonical, emoji = excluded.emoji,
			starts_at = excluded.starts_at, ends_at = excluded.ends_at, pause = excluded.pause
		WHERE scheduled_statuses.user = excluded.user`, status.ID, status.User, status.Org, status.Text, status.Canonical, status.Emoji,
		status.Start, status.End, status.Pause, seconds(at))
	return oneChanged(result, err)
}

// DropScheduledStatus takes one of a person's scheduled statuses away.
func (w *Writer) DropScheduledStatus(user int64, id string) error {
	return oneChanged(w.exec(`DELETE FROM scheduled_statuses WHERE user = ? AND id = ?`, user, id))
}

// oneChanged is ErrNotFound when a write changed nothing.
func oneChanged(result sql.Result, err error) error {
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

const statusColumns = `SELECT id, org, user, text, canonical, emoji, starts_at, ends_at, pause FROM scheduled_statuses `

func (store *Store) statuses(ctx context.Context, query string, args ...any) ([]ScheduledStatus, error) {
	rows, err := store.db.QueryContext(ctx, statusColumns+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ScheduledStatus{}
	for rows.Next() {
		one := ScheduledStatus{}
		if err := rows.Scan(&one.ID, &one.Org, &one.User, &one.Text, &one.Canonical, &one.Emoji, &one.Start, &one.End, &one.Pause); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// ScheduledStatuses are a person's statuses yet to begin in an
// organization, the soonest first.
func (store *Store) ScheduledStatuses(ctx context.Context, user int64, org string) ([]ScheduledStatus, error) {
	return store.statuses(ctx, `WHERE user = ? AND org = ? ORDER BY starts_at, id`, user, org)
}

// StatusesToBegin are the scheduled statuses whose time has come, the
// earliest first.
func (store *Store) StatusesToBegin(ctx context.Context, now time.Time) ([]ScheduledStatus, error) {
	return store.statuses(ctx, `WHERE starts_at <= ? ORDER BY starts_at, id`, seconds(now))
}

// StatusHolder is a person in an organization whose status ran out.
type StatusHolder struct {
	User int64
	Org  string
}

// StatusesOver are the people whose status ran out.
func (store *Store) StatusesOver(ctx context.Context, now time.Time) ([]StatusHolder, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT user, org FROM profiles WHERE status_expires_at IS NOT NULL AND status_expires_at <= ?`, seconds(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var over []StatusHolder
	for rows.Next() {
		one := StatusHolder{}
		if err := rows.Scan(&one.User, &one.Org); err != nil {
			return nil, err
		}
		over = append(over, one)
	}
	return over, rows.Err()
}

// SnoozeWithStatus pauses a person's notifications until a time (unix
// seconds) as long as their status lasts; until 0 ends a pause that came
// with a status, leaving one they chose on its own. It says whether it
// changed anything.
func (w *Writer) SnoozeWithStatus(user int64, until int64) (bool, error) {
	var had int
	if err := w.row(`SELECT COUNT(*) FROM user_prefs WHERE user = ? AND key = ?`, user, pausedByStatus).Scan(&had); err != nil {
		return false, err
	}
	if until == 0 {
		if had == 0 {
			return false, nil
		}
		if err := w.SetPref(user, "snooze_endtime", ""); err != nil {
			return false, err
		}
		return true, w.SetPref(user, pausedByStatus, "")
	}
	if err := w.SetPref(user, "snooze_endtime", strconv.FormatInt(until, 10)); err != nil {
		return false, err
	}
	return true, w.SetPref(user, pausedByStatus, "1")
}

// SnoozeOnItsOwn makes a pause one the person chose, no longer tied to
// their status.
func (w *Writer) SnoozeOnItsOwn(user int64) error {
	return w.SetPref(user, pausedByStatus, "")
}
