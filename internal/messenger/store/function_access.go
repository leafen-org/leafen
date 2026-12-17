package store

import (
	"context"
	"database/sql"
	"errors"
)

// Who may use an app's function in people's workflows, as its makers and
// the organization's administrators say (functions.distributions.permissions,
// admin.functions.permissions): kept as JSON in the functions table the first
// data model laid out, a row a function's once one of them says it.

// FunctionAccessOf is what was said of a function, as JSON; "" for nothing.
func (store *Store) FunctionAccessOf(ctx context.Context, app, callback string) (string, error) {
	said := ""
	err := store.db.QueryRowContext(ctx, `SELECT permissions FROM functions WHERE app = ? AND callback_id = ?`, app, callback).Scan(&said)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return said, err
}

// FunctionAccess is what was said of each of an app's functions, as JSON,
// by callback.
func (store *Store) FunctionAccess(ctx context.Context, app string) (map[string]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT callback_id, permissions FROM functions WHERE app = ?`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	said := map[string]string{}
	for rows.Next() {
		var callback, access string
		if err := rows.Scan(&callback, &access); err != nil {
			return nil, err
		}
		said[callback] = access
	}
	return said, rows.Err()
}

// SetFunctionAccess keeps what is said now of a function.
func (w *Writer) SetFunctionAccess(id, app, callback, title, access string) error {
	_, err := w.exec(`INSERT INTO functions (id, app, callback_id, title, permissions) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (app, callback_id) DO UPDATE SET permissions = excluded.permissions, title = excluded.title`, id, app, callback, title, access)
	return err
}
