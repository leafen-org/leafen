package store

import "context"

// Usage is what the server's page of services shows of the messenger: how
// many people use it (in a workspace of it, their account on) and the
// bytes it keeps — its file and the files people share in it.
func (store *Store) Usage(ctx context.Context) (people int64, bytes int64, err error) {
	if err = store.db.QueryRowContext(ctx, `SELECT count(DISTINCT u.pk) FROM users AS u
		JOIN workspace_members AS wm ON wm.user = u.pk AND wm.left_at IS NULL
		WHERE u.kind = 'person' AND u.deactivated_at IS NULL`).Scan(&people); err != nil {
		return 0, 0, err
	}
	var file, shared int64
	if err = store.db.QueryRowContext(ctx, `SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`).Scan(&file); err != nil {
		return 0, 0, err
	}
	if err = store.db.QueryRowContext(ctx, `SELECT ifnull(sum(size), 0) FROM files WHERE deleted_at IS NULL AND stored_key IS NOT NULL`).Scan(&shared); err != nil {
		return 0, 0, err
	}
	return people, file + shared, nil
}
