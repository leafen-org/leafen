package v3

import (
	"context"
	"database/sql"
)

// depthOf is how many levels below its drive's top a folder is, the top
// itself 0 — or past folderDepth for one deeper, as made before the limit
// (or a loop), the walk stopping there.
func depthOf(ctx context.Context, q querier, id string) (int, error) {
	var depth sql.NullInt64
	err := q.QueryRowContext(ctx, `WITH RECURSIVE up(id, parent, depth) AS (SELECT id, parent_id, 0 FROM files WHERE id = ?
		UNION ALL SELECT f.id, f.parent_id, up.depth + 1 FROM files f JOIN up ON f.id = up.parent WHERE up.depth <= ?)
		SELECT MAX(depth) FROM up`, id, folderDepth).Scan(&depth)
	return int(depth.Int64), err
}

// heightOf is how many levels of folders a folder holds below it, 0 for one
// with none — or past folderDepth, the walk stopping there.
func heightOf(ctx context.Context, q querier, id string) (int, error) {
	var height sql.NullInt64
	err := q.QueryRowContext(ctx, `WITH RECURSIVE below(id, depth) AS (SELECT ?, 0
		UNION ALL SELECT f.id, below.depth + 1 FROM below JOIN files f INDEXED BY files_folders ON f.parent_id = below.id
		WHERE f.mime_type = 'application/vnd.google-apps.folder' AND below.depth <= ?)
		SELECT MAX(depth) FROM below`, id, folderDepth).Scan(&height)
	return int(height.Int64), err
}

// tooDeep is the Drive API's refusal of a folder deeper than folderDepth, in My
// Drive or in a shared drive.
func tooDeep(parent *file) error {
	if parent.Drive.Valid {
		return forbidden("teamDriveHierarchyTooDeep", "The shared drive hierarchy depth will exceed the limit.")
	}
	return forbidden("myDriveHierarchyDepthLimitExceeded", "The limit for this folder's number of levels (depth) has been exceeded.")
}

// fitsBelow says whether a folder holding height levels of folders below it
// may go in parent: it would be no deeper than folderDepth, nor anything in it.
func fitsBelow(ctx context.Context, q querier, parent *file, height int) error {
	depth, err := depthOf(ctx, q, parent.ID)
	if err != nil {
		return err
	}
	if depth+1+height > folderDepth {
		return tooDeep(parent)
	}
	return nil
}
