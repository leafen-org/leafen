package store

// A file anyone with its link may read, as Slack's external links
// (files.sharedPublicURL): the link holds a secret the messenger makes from
// the time it was shared, and the file keeps only the secret's hash, so the
// link is found by it and revoking one (or sharing again) makes a new one.

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepPublicFiles keeps when a file's link for anyone was made, in
// microseconds, so a link taken away and made again is never the same. Its
// secret's hash has had its place since the first data model
// (files.public_token_hash).
const stepPublicFiles = `
ALTER TABLE files ADD COLUMN public_at INTEGER;
`

// SharePublic makes a file's link for anyone, its secret's hash kept.
func (w *Writer) SharePublic(file int64, hash string, at time.Time) error {
	_, err := w.exec(`UPDATE files SET public_token_hash = ?, public_at = ? WHERE pk = ? AND deleted_at IS NULL`, hash, at.UnixMicro(), file)
	return err
}

// RevokePublic takes a file's link for anyone away; it says whether there
// was one.
func (w *Writer) RevokePublic(file int64) (bool, error) {
	result, err := w.exec(`UPDATE files SET public_token_hash = NULL, public_at = NULL WHERE pk = ? AND public_token_hash IS NOT NULL`, file)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// RevokeOrgPublic takes every link for anyone of an organization's files
// away, as its administrators turn public file sharing off.
func (w *Writer) RevokeOrgPublic(org string) (int64, error) {
	result, err := w.exec(`UPDATE files SET public_token_hash = NULL, public_at = NULL WHERE org = ? AND public_token_hash IS NOT NULL`, org)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// FileByPublicHash is the file whose link for anyone has a secret of that
// hash.
func (store *Store) FileByPublicHash(ctx context.Context, hash string) (File, error) {
	file, err := scanFile(store.db.QueryRowContext(ctx, `SELECT `+fileColumns+` FROM files AS f WHERE f.public_token_hash = ? AND f.deleted_at IS NULL`, hash).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return file, ErrNotFound
	}
	return file, err
}
