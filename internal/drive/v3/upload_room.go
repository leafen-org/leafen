package v3

import (
	"context"
	"database/sql"
	"errors"
	"io"
)

// roomBeforeUpload refuses, before any of its bytes are read, an upload
// whose declared size can't fit the storage limit it would count against,
// as the Drive API does (storageQuotaExceeded) — or, whatever its size, one the
// person may not make: a new file for a folder they may not add to, or from
// someone the organization doesn't let make any; new content for a file they
// may not edit. A new file counts against the person's limit, or the shared
// drive's its folder is in; a new version the file's, by what it adds. A size
// not declared (below zero) is left to the check after the bytes are in
// (roomFor), which still decides the rest. So is a new file for a folder that
// holds all it may, and a locked file, which the same request may unlock.
func (api *API) roomBeforeUpload(ctx context.Context, person member, fileID string, parents []string, declared int64) error {
	db := api.store.DB()
	if fileID == "" {
		if err := api.mayMakeFiles(ctx, person.UserID); err != nil {
			return err
		}
		if _, err := api.parentFor(ctx, db, person, parents); err != nil {
			return err
		}
	} else if _, _, err := api.find(ctx, db, person, fileID, "writer"); err != nil {
		return findRefusal(err, fileID)
	}
	if declared < 0 {
		return nil
	}
	var drive, owner sql.NullString
	added := declared
	if fileID != "" {
		var size sql.NullInt64
		err := db.QueryRowContext(ctx, `SELECT drive_id, owner_id, size FROM files WHERE id = ?`, fileID).Scan(&drive, &owner, &size)
		if errors.Is(err, sql.ErrNoRows) {
			// The write itself answers that the file isn't there.
			return nil
		}
		if err != nil {
			return err
		}
		added -= size.Int64
	} else {
		owner = sql.NullString{String: person.UserID, Valid: true}
		parent := person.rootFolderID
		if len(parents) > 0 && parents[0] != "" && parents[0] != "root" {
			parent = parents[0]
		}
		var top bool
		if err := db.QueryRowContext(ctx, `SELECT drive_id, parent_id IS NULL FROM files WHERE id = ?`, parent).Scan(&drive, &top); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if drive.Valid {
			owner = sql.NullString{}
		} else if !top {
			if err := api.crowd(ctx, db, parent, 0); err != nil {
				return err
			}
		}
	}
	if added <= 0 || !drive.Valid && !owner.Valid {
		return nil
	}
	limit, used, limited, err := api.limitFor(ctx, db, drive.String, owner.String)
	if err != nil || !limited || used+added <= limit {
		return err
	}
	if drive.Valid {
		return forbidden("storageQuotaExceeded", "The shared drive's storage limit has been reached.")
	}
	return forbidden("storageQuotaExceeded", "The user's Drive storage quota has been exceeded.")
}

// counted is a request body that says how much of it has been read: a
// multipart upload's media part is at most what's left of the body's length
// after the metadata (the reader may have read a little ahead of it, so this
// errs low and never refuses what fits).
type counted struct {
	io.Reader
	read int64
}

func (c *counted) Read(buffer []byte) (int, error) {
	n, err := c.Reader.Read(buffer)
	c.read += int64(n)
	return n, err
}
