package store

import (
	"context"
	"encoding/json"
	"time"
)

// stepCommentFiles keeps the files put in what people say of a canvas or a
// list, in the order they were put there. (Those of another server's were noted
// in comment_files_elsewhere, now files_elsewhere: files_stood.go.)
const stepCommentFiles = `
CREATE TABLE comment_files (
	comment TEXT NOT NULL REFERENCES file_comments(id) ON DELETE CASCADE,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	place INTEGER NOT NULL,
	PRIMARY KEY (comment, file)
) STRICT, WITHOUT ROWID;
CREATE INDEX comment_files_file ON comment_files(file);
CREATE TABLE comment_files_elsewhere (
	file INTEGER PRIMARY KEY REFERENCES files(pk) ON DELETE CASCADE,
	canvas TEXT NOT NULL
) STRICT;
`

// PutInComment puts files in a comment. They are shared in no message, so
// they go by the rule of those shared nowhere (LooseFiles), as the comment
// itself is no conversation's.
func (w *Writer) PutInComment(comment string, files []File, at time.Time) error {
	for place, file := range files {
		if _, err := w.exec(`INSERT INTO comment_files (comment, file, place) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, comment, file.PK, place); err != nil {
			return err
		}
		if err := w.loosen(file.PK, at); err != nil {
			return err
		}
		if err := w.lookAtCommentFile(file.PK, file.User); err != nil {
			return err
		}
	}
	return nil
}

// loosen has a file shared in no message found by the rule for those.
func (w *Writer) loosen(file int64, at time.Time) error {
	_, err := w.exec(`UPDATE files SET loose_at = ? WHERE pk = ? AND loose_at IS NULL AND NOT EXISTS (SELECT 1 FROM file_shares WHERE file = files.pk)`, at.Unix(), file)
	return err
}

// CommentFiles are the files of some comments, by the comment, as far as
// they are still there.
func (store *Store) CommentFiles(ctx context.Context, comments []string) (map[string][]File, error) {
	found := map[string][]File{}
	if len(comments) == 0 {
		return found, nil
	}
	list, err := json.Marshal(comments)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT c.comment, `+fileColumns+` FROM comment_files AS c JOIN files AS f ON f.pk = c.file
		WHERE c.comment IN (SELECT value FROM json_each(?)) AND f.deleted_at IS NULL ORDER BY c.comment, c.place`, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var comment string
		file, err := scanFile(func(dest ...any) error { return rows.Scan(append([]any{&comment}, dest...)...) })
		if err != nil {
			return nil, err
		}
		found[comment] = append(found[comment], file)
	}
	return found, rows.Err()
}

// ThreadFiles are the files put in a thread, in the order they came.
func (store *Store) ThreadFiles(ctx context.Context, thread string) ([]File, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+fileColumns+` FROM file_comments AS c JOIN comment_files AS h ON h.comment = c.id JOIN files AS f ON f.pk = h.file
		WHERE (c.id = ?1 OR c.thread = ?1) AND f.deleted_at IS NULL ORDER BY c.created_at, c.id, h.place`, thread)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []File{}
	for rows.Next() {
		file, err := scanFile(rows.Scan)
		if err != nil {
			return nil, err
		}
		found = append(found, file)
	}
	return found, rows.Err()
}

// CommentsWith are the comments a file is in.
func (store *Store) CommentsWith(ctx context.Context, file int64) ([]Comment, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+commentColumns+` FROM file_comments WHERE id IN (SELECT comment FROM comment_files WHERE file = ?)
		ORDER BY created_at, id`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Comment{}
	for rows.Next() {
		one, err := scanComment(rows.Scan)
		if err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// saidOn are the canvases and lists a file is in a comment on.
func (store *Store) saidOn(ctx context.Context, file int64) ([]int64, error) {
	return store.numbers(ctx, `SELECT DISTINCT c.file FROM comment_files AS h JOIN file_comments AS c ON c.id = h.comment WHERE h.file = ?`, file)
}
