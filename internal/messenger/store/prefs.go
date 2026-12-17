package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepWelcomeAnswersGone takes away what new workspaces' makers answered
// Slack's two welcome questions — how well they knew the messenger and what
// they meant to use it for —, which the messenger once asked and kept but
// never read, and no longer asks: no other preference is touched.
const stepWelcomeAnswersGone = `
DELETE FROM user_prefs WHERE key IN ('welcome_experience', 'welcome_uses');
`

// Pref is one of a person's preferences, "" for one unset.
func (w *Writer) Pref(user int64, key string) (string, error) {
	var value string
	err := w.row(`SELECT value FROM user_prefs WHERE user = ? AND key = ?`, user, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// SetPref keeps one of a person's preferences (user_prefs), "" taking it away.
func (w *Writer) SetPref(user int64, key, value string) error {
	var err error
	if value == "" {
		_, err = w.exec(`DELETE FROM user_prefs WHERE user = ? AND key = ?`, user, key)
	} else {
		_, err = w.exec(`INSERT INTO user_prefs (user, key, value) VALUES (?, ?, ?) ON CONFLICT (user, key) DO UPDATE SET value = excluded.value`, user, key, value)
	}
	if err != nil || len(key) > 0 && key[0] == '_' {
		return err
	}
	// Their hours may have changed: one who asked for the off-hours status
	// is looked at again now, one who no longer asks not at all.
	if _, err := w.exec(`INSERT INTO off_hours_due (user, at) SELECT ?1, 0 WHERE EXISTS
		(SELECT 1 FROM user_prefs WHERE user = ?1 AND key = '`+OffHoursPref+`' AND value = 'true')
		ON CONFLICT (user) DO UPDATE SET at = 0`, user); err != nil {
		return err
	}
	_, err = w.exec(`DELETE FROM off_hours_due WHERE user = ?1 AND NOT EXISTS
		(SELECT 1 FROM user_prefs WHERE user = ?1 AND key = '`+OffHoursPref+`' AND value = 'true')`, user)
	return err
}

// OffHoursPref is the preference of one who asks for a status of its own
// outside their working hours.
const OffHoursPref = "auto_status_off_hours"

// stepOffHoursDue keeps when each who asked for it is next looked at.
const stepOffHoursDue = `
CREATE TABLE off_hours_due (
	user INTEGER PRIMARY KEY REFERENCES users(pk),
	at INTEGER NOT NULL
) STRICT;
CREATE INDEX off_hours_due_at ON off_hours_due(at);
INSERT INTO off_hours_due (user, at) SELECT user, 0 FROM user_prefs WHERE key = '` + OffHoursPref + `' AND value = 'true';
`

// OffHoursDue are those who asked for the off-hours status whose time to be
// looked at came, in each organization they are in, at most most of them.
func (store *Store) OffHoursDue(ctx context.Context, now int64, most int) ([]StatusHolder, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT d.user, m.org FROM off_hours_due AS d
		JOIN org_members AS m ON m.user = d.user AND m.deactivated_at IS NULL WHERE d.at <= ? ORDER BY d.at LIMIT ?`, now, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var people []StatusHolder
	for rows.Next() {
		one := StatusHolder{}
		if err := rows.Scan(&one.User, &one.Org); err != nil {
			return nil, err
		}
		people = append(people, one)
	}
	return people, rows.Err()
}

// OffHoursNext is when one who asked for the off-hours status is looked at
// next.
func (w *Writer) OffHoursNext(user, at int64) error {
	_, err := w.exec(`UPDATE off_hours_due SET at = ? WHERE user = ?`, at, user)
	return err
}

// Prefs are a person's preferences kept so far, without what the messenger
// keeps beside them for itself (keys that start with "_").
func (store *Store) Prefs(ctx context.Context, user int64) (map[string]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT key, value FROM user_prefs WHERE user = ? AND substr(key, 1, 1) != '_'`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	prefs := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		prefs[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return prefs, store.fillWorkspaceDnd(ctx, user, prefs)
}

// WorkspaceSetting is one of a workspace's settings, "" when it was never
// set.
func (store *Store) WorkspaceSetting(ctx context.Context, workspace, key string) (string, error) {
	var value string
	err := store.db.QueryRowContext(ctx, `SELECT value FROM workspace_settings WHERE workspace = ? AND key = ?`, workspace, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// WithPref are the people in each organization whose preference holds a
// value.
func (store *Store) WithPref(ctx context.Context, key, value string) ([]StatusHolder, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT p.user, m.org FROM user_prefs AS p
		JOIN org_members AS m ON m.user = p.user AND m.deactivated_at IS NULL WHERE p.key = ? AND p.value = ?`, key, value)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var people []StatusHolder
	for rows.Next() {
		one := StatusHolder{}
		if err := rows.Scan(&one.User, &one.Org); err != nil {
			return nil, err
		}
		people = append(people, one)
	}
	return people, rows.Err()
}
