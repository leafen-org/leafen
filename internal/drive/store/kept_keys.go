package store

import (
	"context"
	"crypto/rand"
)

// keptKeys is the migration that brings the keys the drive signs its own
// addresses with, kept with its data so that an address signed before the
// server started anew is still good.
const keptKeys = `
CREATE TABLE kept_keys (
	name         TEXT PRIMARY KEY,
	key          BLOB NOT NULL,
	created_time TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
`

// KeptKey is the drive's key of a name, made the first time it is asked for.
func (store *Store) KeptKey(ctx context.Context, name string) ([]byte, error) {
	made := make([]byte, 32)
	if _, err := rand.Read(made); err != nil {
		return nil, err
	}
	if _, err := store.DB().ExecContext(ctx, `INSERT INTO kept_keys (name, key) VALUES (?, ?) ON CONFLICT (name) DO NOTHING`, name, made); err != nil {
		return nil, err
	}
	var key []byte
	err := store.DB().QueryRowContext(ctx, `SELECT key FROM kept_keys WHERE name = ?`, name).Scan(&key)
	return key, err
}
