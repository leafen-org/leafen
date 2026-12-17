package v3

import (
	"context"
	"database/sql"
	"errors"
)

// errOnlyVersion is a file's only version asked to be deleted: a file keeps
// one at least.
var errOnlyVersion = errors.New("v3: a file's only version")

// headBack makes the version before the current one current, as Google's
// drive does when the current one is deleted: the file's content, size and
// checksums become that version's, and every client hears the file changed.
// Where the current version is no longer head (a newer one came meanwhile),
// it is an older version like any other and nothing changes here.
func (api *API) headBack(ctx context.Context, tx *sql.Tx, item *file, head string) error {
	var before string
	var size int64
	var md5, sha256 sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT id, size, md5_checksum, sha256_checksum FROM revisions WHERE file_id = ? AND id <> ?
		ORDER BY modified_time DESC, rowid DESC LIMIT 1`, item.ID, head).Scan(&before, &size, &md5, &sha256)
	if errors.Is(err, sql.ErrNoRows) {
		return errOnlyVersion
	}
	if err != nil {
		return err
	}
	written, err := tx.ExecContext(ctx, `UPDATE files SET head_revision_id = ?, size = ?, md5_checksum = ?, sha256_checksum = ?
		WHERE id = ? AND head_revision_id = ?`, before, size, md5, sha256, item.ID, head)
	if err != nil {
		return err
	}
	if changed, err := written.RowsAffected(); err != nil || changed == 0 {
		return err
	}
	if err := api.contentChanged(ctx, tx, item); err != nil {
		return err
	}
	return noteChange(ctx, tx, item.ID)
}
