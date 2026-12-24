package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepAppManagers keeps which app manages another (the Web API's manager apps):
// the one now, "" once let go, and the first one, which alone may take it up
// again.
const stepAppManagers = `
CREATE TABLE app_managers (
	app TEXT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
	manager TEXT NOT NULL DEFAULT '',
	first TEXT NOT NULL
) STRICT, WITHOUT ROWID;
`

// AppManager is the app that manages an app now ("" for none) and the first
// that did ("" for none ever).
func (store *Store) AppManager(ctx context.Context, app string) (now, first string, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT manager, first FROM app_managers WHERE app = ?`, app).Scan(&now, &first)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return now, first, err
}

// SetAppManager has an app managed by another, or by none ("").
func (w *Writer) SetAppManager(app, manager string) error {
	_, err := w.exec(`INSERT INTO app_managers (app, manager, first) VALUES (?1, ?2, ?2)
		ON CONFLICT (app) DO UPDATE SET manager = excluded.manager`, app, manager)
	return err
}
