package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepAppConnections keeps, beside whether each person is connected to an
// app's own service (the first data model's app_user_connections), its
// provider as the app describes it and when the app was last asked.
const stepAppConnections = `
ALTER TABLE app_user_connections ADD COLUMN provider TEXT NOT NULL DEFAULT '';
ALTER TABLE app_user_connections ADD COLUMN asked_at INTEGER NOT NULL DEFAULT 0;
`

// AppConnection is one person's connection to an app's service.
type AppConnection struct {
	Status, Provider string
	AskedAt          int64
}

// AppConnectionOf is a person's connection to an app ("" status: never said).
func (store *Store) AppConnectionOf(ctx context.Context, app string, user int64) (AppConnection, error) {
	one := AppConnection{}
	err := store.db.QueryRowContext(ctx, `SELECT status, provider, asked_at FROM app_user_connections WHERE app = ? AND user = ?`, app, user).
		Scan(&one.Status, &one.Provider, &one.AskedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return one, nil
	}
	return one, err
}

// SetAppConnection keeps what an app says of a person's connection: its
// status (kept when ""), its provider (kept when "").
func (w *Writer) SetAppConnection(app string, user int64, status, provider string, at int64) error {
	_, err := w.exec(`INSERT INTO app_user_connections (app, user, status, provider, updated_at) VALUES (?1, ?2, ?3, ?4, ?5)
		ON CONFLICT (app, user) DO UPDATE SET status = CASE WHEN ?3 = '' THEN status ELSE ?3 END,
			provider = CASE WHEN ?4 = '' THEN provider ELSE ?4 END, updated_at = ?5`, app, user, status, provider, at)
	return err
}

// AskedAppConnection notes when the app was asked of a person's connection.
func (w *Writer) AskedAppConnection(app string, user int64, at int64) error {
	_, err := w.exec(`INSERT INTO app_user_connections (app, user, status, asked_at, updated_at) VALUES (?1, ?2, '', ?3, ?3)
		ON CONFLICT (app, user) DO UPDATE SET asked_at = ?3`, app, user, at)
	return err
}

// ConnectedApps are the apps a person is connected to, by their IDs.
func (store *Store) ConnectedApps(ctx context.Context, user int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT app FROM app_user_connections WHERE user = ? AND status = 'connected' ORDER BY updated_at DESC`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := []string{}
	for rows.Next() {
		var app string
		if err := rows.Scan(&app); err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	return apps, rows.Err()
}
