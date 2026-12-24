package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// stepComments keeps what people say of a canvas or a list where they say
// it: at a block of the canvas or an item of the list (anchor), or of the
// whole of it (""), each thread's first comment with its replies and
// whether it was settled. Nothing had been kept in the table before it.
const stepComments = `
DROP TABLE file_comments;
CREATE TABLE file_comments (
	id TEXT PRIMARY KEY,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	anchor TEXT NOT NULL DEFAULT '',
	quote TEXT NOT NULL DEFAULT '',
	thread TEXT REFERENCES file_comments(id) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	text TEXT NOT NULL,
	blocks TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	edited_at INTEGER,
	resolved_at INTEGER,
	resolved_by INTEGER REFERENCES users(pk)
) STRICT;
CREATE INDEX file_comments_file ON file_comments(file, created_at, id);
CREATE INDEX file_comments_thread ON file_comments(thread) WHERE thread IS NOT NULL;
`

// Comment is something said of a canvas or a list: the first of a thread
// (Thread "") or a reply in one. Its times are in milliseconds.
type Comment struct {
	ID     string
	File   int64
	Anchor string
	// Quote is what a canvas's words were as they were commented on.
	Quote      string
	Thread     string
	User       int64
	Text       string
	Blocks     string
	CreatedAt  int64
	EditedAt   int64
	ResolvedAt int64
	ResolvedBy int64
}

const commentColumns = `id, file, anchor, quote, ifnull(thread, ''), user, text, blocks, created_at, ifnull(edited_at, 0), ifnull(resolved_at, 0), ifnull(resolved_by, 0)`

func scanComment(scan func(...any) error) (Comment, error) {
	one := Comment{}
	err := scan(&one.ID, &one.File, &one.Anchor, &one.Quote, &one.Thread, &one.User, &one.Text, &one.Blocks, &one.CreatedAt, &one.EditedAt, &one.ResolvedAt, &one.ResolvedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// Comments are a file's comments, the oldest first, after a place (a
// comment's ID, "" from the first), at most some.
func (store *Store) Comments(ctx context.Context, file int64, after string, limit int) ([]Comment, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+commentColumns+` FROM file_comments
		WHERE file = ?1 AND (?2 = '' OR (created_at, id) > (SELECT created_at, id FROM file_comments WHERE id = ?2))
		ORDER BY created_at, id LIMIT ?3`, file, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := []Comment{}
	for rows.Next() {
		one, err := scanComment(rows.Scan)
		if err != nil {
			return nil, err
		}
		comments = append(comments, one)
	}
	return comments, rows.Err()
}

// CommentByID is a comment by its ID.
func (store *Store) CommentByID(ctx context.Context, id string) (Comment, error) {
	return scanComment(store.db.QueryRowContext(ctx, `SELECT `+commentColumns+` FROM file_comments WHERE id = ?`, id).Scan)
}

// AddComment keeps a new comment.
func (w *Writer) AddComment(one Comment) error {
	var thread any
	if one.Thread != "" {
		thread = one.Thread
	}
	_, err := w.exec(`INSERT INTO file_comments (id, file, anchor, quote, thread, user, text, blocks, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		one.ID, one.File, one.Anchor, one.Quote, thread, one.User, one.Text, one.Blocks, one.CreatedAt)
	return err
}

// EditComment puts other words in a comment.
func (w *Writer) EditComment(id, text, blocks string, at time.Time) error {
	_, err := w.exec(`UPDATE file_comments SET text = ?, blocks = ?, edited_at = ? WHERE id = ?`, text, blocks, at.UnixMilli(), id)
	return err
}

// DeleteComment lets go of a comment, a thread's first with its replies, and
// of the activity about it.
func (w *Writer) DeleteComment(id string) error {
	if _, err := w.exec(`DELETE FROM file_comments WHERE id = ?`, id); err != nil {
		return err
	}
	_, err := w.exec(`DELETE FROM activity WHERE key = ? AND key != ''`, commentKey(id))
	return err
}

// ResolveComment settles a thread, or opens it again (by 0).
func (w *Writer) ResolveComment(thread string, by int64, at time.Time) error {
	var who, when any
	if by != 0 {
		who, when = by, at.UnixMilli()
	}
	_, err := w.exec(`UPDATE file_comments SET resolved_at = ?, resolved_by = ? WHERE id = ? AND thread IS NULL`, when, who, thread)
	return err
}

// ThreadPeople are who wrote in a thread.
func (w *Writer) ThreadPeople(thread string) ([]int64, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT DISTINCT user FROM file_comments WHERE id = ?1 OR thread = ?1`, thread)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []int64{}
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		people = append(people, user)
	}
	return people, rows.Err()
}

// RepliesTo is how many replies a thread has.
func (store *Store) RepliesTo(ctx context.Context, thread string) (int, error) {
	var count int
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM file_comments WHERE thread = ?`, thread).Scan(&count)
	return count, err
}

// A thread's newest comment is one item of a person's activity.
func commentKey(thread string) string { return "comment:" + thread }

// NoteComment puts a comment on someone's activity: in place of the one
// before it in its thread.
func (w *Writer) NoteComment(user int64, one Comment) error {
	thread := one.Thread
	if thread == "" {
		thread = one.ID
	}
	detail, err := json.Marshal(map[string]string{"comment": one.ID})
	if err != nil {
		return err
	}
	return w.putActivity(user, Activity{Key: commentKey(thread), Kind: ActivityComment, Actor: one.User, Detail: string(detail), At: one.CreatedAt * 1000})
}
