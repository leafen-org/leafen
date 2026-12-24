package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// The addresses an app's tokens may be used from: addresses and ranges, written
// as they were saved and kept in the app's row; none for an app whose tokens
// work from anywhere.

// stepAppTokenIPs keeps the addresses an app's tokens may be used from.
const stepAppTokenIPs = `
ALTER TABLE apps ADD COLUMN token_ips TEXT NOT NULL DEFAULT '';
`

// TokenIPs are the addresses and ranges an app's tokens may be used from,
// none where they work from anywhere.
func (store *Store) TokenIPs(ctx context.Context, app string) ([]string, error) {
	written := ""
	err := store.db.QueryRowContext(ctx, `SELECT token_ips FROM apps WHERE id = ?`, app).Scan(&written)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if written == "" {
		return []string{}, nil
	}
	return strings.Split(written, ","), nil
}

// SetTokenIPs keeps the addresses and ranges an app's tokens may be used
// from, none for anywhere.
func (w *Writer) SetTokenIPs(app string, ranges []string) error {
	_, err := w.exec(`UPDATE apps SET token_ips = ? WHERE id = ?`, strings.Join(ranges, ","), app)
	return err
}
