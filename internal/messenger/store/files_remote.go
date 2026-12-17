package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// KeepRemote keeps what an app says of a file it keeps elsewhere, anew for
// one it has told of before (by its ID there), and answers the file.
func (w *Writer) KeepRemote(one File, words string, at time.Time) (File, error) {
	err := w.row(`SELECT pk, id, created_at FROM files WHERE remote_app = ? AND external_id = ? AND deleted_at IS NULL`, one.App, one.External).Scan(&one.PK, &one.ID, &one.CreatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return one, err
	}
	terms := searchTerms(one.Title + " " + words)
	if err == nil {
		_, err := w.exec(`UPDATE files SET name = ?1, title = ?1, filetype = ?2, external_url = ?3, thumb_key = ifnull(nullif(?4, ''), thumb_key),
			search_terms = iif(?5 = '', search_terms, ?6), updated_at = ?7 WHERE pk = ?8`, one.Title, one.Filetype, one.URL, one.ThumbKey, words, terms, at.Unix(), one.PK)
		return one, err
	}
	one.CreatedAt = at.Unix()
	result, err := w.exec(`INSERT INTO files (id, user, org, name, title, filetype, thumb_key, remote_app, external_id, external_url, search_terms, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?)`, one.ID, one.User, one.Org, one.Title, one.Title, one.Filetype, one.ThumbKey,
		one.App, one.External, one.URL, terms, at.Unix(), at.Unix())
	if err != nil {
		return one, err
	}
	one.PK, err = result.LastInsertId()
	return one, err
}

// RemoteFile is a file an app keeps, by its ID there, ErrNotFound for none.
func (store *Store) RemoteFile(ctx context.Context, app, external string) (File, error) {
	file, err := scanFile(store.db.QueryRowContext(ctx, `SELECT `+fileColumns+` FROM files AS f WHERE f.remote_app = ? AND f.external_id = ? AND f.deleted_at IS NULL`, app, external).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return file, err
}

// RemoteFiles are those an app keeps, the latest first: shared in one
// conversation (0 for all) and told of between two times (0 for any).
func (store *Store) RemoteFiles(ctx context.Context, app string, conversation, from, to int64, after, limit int) ([]File, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+fileColumns+` FROM files AS f WHERE f.remote_app = ?1 AND f.deleted_at IS NULL
		AND (?2 = 0 OR EXISTS (SELECT 1 FROM file_shares s WHERE s.file = f.pk AND s.conversation = ?2))
		AND (?3 = 0 OR f.created_at >= ?3) AND (?4 = 0 OR f.created_at <= ?4)
		ORDER BY f.created_at DESC, f.pk DESC LIMIT ?5 OFFSET ?6`, app, conversation, from, to, limit, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := []File{}
	for rows.Next() {
		file, err := scanFile(rows.Scan)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}
