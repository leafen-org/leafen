package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// manualAway is the user_prefs key of a person set away by their own word;
// it is not one of their preferences (Prefs leaves it out).
const manualAway = "_away"

// ManualAway says whether an account's person set themselves away.
func (store *Store) ManualAway(ctx context.Context, accountID string) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT 1 FROM user_prefs AS p JOIN users AS u ON u.pk = p.user
		WHERE u.account_id = ? AND p.key = ?`, accountID, manualAway).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// SetManualAway keeps that a person set themselves away, or lets it go.
func (w *Writer) SetManualAway(user int64, away bool) error {
	if !away {
		_, err := w.exec(`DELETE FROM user_prefs WHERE user = ? AND key = ?`, user, manualAway)
		return err
	}
	_, err := w.exec(`INSERT INTO user_prefs (user, key, value) VALUES (?, ?, '1') ON CONFLICT (user, key) DO NOTHING`, user, manualAway)
	return err
}

// Colleagues are those of the named people who share a workspace with an
// account's person, themselves included.
func (store *Store) Colleagues(ctx context.Context, accountID string, users []string) ([]string, error) {
	named, err := json.Marshal(users)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT u.id FROM users AS u
		JOIN workspace_members AS theirs ON theirs.user = u.pk AND theirs.left_at IS NULL
		JOIN workspace_members AS mine ON mine.workspace = theirs.workspace AND mine.left_at IS NULL
		JOIN users AS me ON me.pk = mine.user
		WHERE me.account_id = ? AND u.id IN (SELECT value FROM json_each(?))
			AND (mine.role NOT IN `+guestRoles+` OR `+sees("me.pk", "u.pk")+`)`, accountID, string(named))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var seen []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		seen = append(seen, id)
	}
	return seen, rows.Err()
}
