package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepOIDCKeys keeps the key Sign in with Slack's id_tokens are signed with
// (RS256), made the first time one is asked for; its public half is served
// as the keys address says.
const stepOIDCKeys = `
CREATE TABLE oidc_keys (
	kid TEXT PRIMARY KEY,
	private_pem TEXT NOT NULL,
	created_at INTEGER NOT NULL
) STRICT;
`

// OIDCKey is the newest signing key: its ID and its private half, PEM;
// ErrSealed for one the server's key doesn't open.
func (store *Store) OIDCKey(ctx context.Context) (kid, pem string, err error) {
	var kept Secret
	err = store.db.QueryRowContext(ctx, `SELECT kid, private_pem FROM oidc_keys ORDER BY created_at DESC, kid LIMIT 1`).Scan(&kid, &kept)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	} else if err != nil {
		return "", "", err
	}
	pem, err = store.Unseal(kept)
	return kid, pem, err
}

// AddOIDCKey keeps a signing key.
func (w *Writer) AddOIDCKey(kid string, pem Secret, at time.Time) error {
	_, err := w.exec(`INSERT INTO oidc_keys (kid, private_pem, created_at) VALUES (?, ?, ?)`, kid, pem, at.Unix())
	return err
}
