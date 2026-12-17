package store

import "context"

// stepAppIcons keeps an app's own picture (apps.icon.set), its bots'.
const stepAppIcons = `
ALTER TABLE apps ADD COLUMN icon TEXT;
`

// SetAppIcon keeps an app's picture by its stored key.
func (w *Writer) SetAppIcon(app, key string) error {
	_, err := w.exec(`UPDATE apps SET icon = ? WHERE id = ?`, key, app)
	return err
}

// AppIcon is an app's picture's stored key, "" for none.
func (store *Store) AppIcon(ctx context.Context, app string) (string, error) {
	var key string
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(icon, '') FROM apps WHERE id = ?`, app).Scan(&key)
	return key, err
}
