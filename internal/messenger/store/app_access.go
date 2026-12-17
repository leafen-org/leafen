package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// stepAppAccess keeps who may use an app its manager set it for (Slack's
// apps.managed.permissions.set): everyone, its owners, or the people and
// user groups named; set once, before it is used.
const stepAppAccess = `
CREATE TABLE app_access (
	app TEXT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK (kind IN ('everyone', 'app_owner', 'specific_users')),
	users TEXT NOT NULL DEFAULT '[]',
	usergroups TEXT NOT NULL DEFAULT '[]'
) STRICT, WITHOUT ROWID;
`

// AppAccess is who may use an app: the kind ("" none set), the people's IDs
// and the user groups' IDs named.
type AppAccess struct {
	Kind              string
	Users, Usergroups []string
}

func (store *Store) AppAccessOf(ctx context.Context, app string) (AppAccess, error) {
	access := AppAccess{}
	var users, groups string
	err := store.db.QueryRowContext(ctx, `SELECT kind, users, usergroups FROM app_access WHERE app = ?`, app).Scan(&access.Kind, &users, &groups)
	if errors.Is(err, sql.ErrNoRows) {
		return access, nil
	}
	if err != nil {
		return access, err
	}
	_ = json.Unmarshal([]byte(users), &access.Users)
	_ = json.Unmarshal([]byte(groups), &access.Usergroups)
	return access, nil
}

func (w *Writer) SetAppAccess(app string, access AppAccess) error {
	users, _ := json.Marshal(access.Users)
	groups, _ := json.Marshal(access.Usergroups)
	_, err := w.exec(`INSERT INTO app_access (app, kind, users, usergroups) VALUES (?, ?, ?, ?)`, app, access.Kind, string(users), string(groups))
	return err
}
