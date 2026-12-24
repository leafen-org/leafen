package store

import (
	"context"
	"encoding/json"
	"time"
)

// stepScheduledComments keeps comments on a canvas or a list to be made at a
// time: where, as whom in which of the organization's workspaces, what they
// say, and why one that couldn't be made stays (refused).
const stepScheduledComments = `
CREATE TABLE scheduled_comments (
	id TEXT PRIMARY KEY,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	workspace TEXT NOT NULL,
	anchor TEXT NOT NULL DEFAULT '',
	quote TEXT NOT NULL DEFAULT '',
	thread TEXT NOT NULL DEFAULT '',
	text TEXT NOT NULL,
	blocks TEXT NOT NULL DEFAULT '',
	post_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	refused TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX scheduled_comments_due ON scheduled_comments(post_at) WHERE refused = '';
CREATE INDEX scheduled_comments_user ON scheduled_comments(user, post_at);
CREATE INDEX scheduled_comments_file ON scheduled_comments(file);
`

// ScheduledComment is a comment to be made at a time (PostAt, Unix seconds),
// gone once it is: the comment it will be, on a file named by its ID, title and
// kind too. Its writer alone knows of it till then.
type ScheduledComment struct {
	Comment
	Workspace string
	PostAt    int64
	// Refused is why it couldn't be made as its time came, "" while it waits.
	Refused                              string
	FileID, FileTitle, Filetype, FileOrg string
}

// ScheduleComment keeps a comment to be made at its time.
func (w *Writer) ScheduleComment(one ScheduledComment) error {
	_, err := w.exec(`INSERT INTO scheduled_comments (id, file, user, workspace, anchor, quote, thread, text, blocks, post_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		one.ID, one.File, one.User, one.Workspace, one.Anchor, one.Quote, one.Thread, one.Text, one.Blocks, one.PostAt, one.CreatedAt)
	return err
}

// UnscheduleComment takes away one of a person's that waits, as it is made or
// they let go of it; ErrNotFound where it is there no more, so one is made once.
func (w *Writer) UnscheduleComment(id string, user int64) error {
	result, err := w.exec(`DELETE FROM scheduled_comments WHERE id = ? AND user = ?`, id, user)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RefuseComment keeps why one couldn't be made: it stays its writer's, to be
// made at another time, now or not at all.
func (w *Writer) RefuseComment(id, why string) error {
	_, err := w.exec(`UPDATE scheduled_comments SET refused = ? WHERE id = ?`, why, id)
	return err
}

func (store *Store) scheduledComments(ctx context.Context, where string, args ...any) ([]ScheduledComment, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT s.id, s.file, s.user, s.workspace, s.anchor, s.quote, s.thread, s.text, s.blocks, s.post_at, s.created_at, s.refused,
		f.id, f.title, f.filetype, f.org FROM scheduled_comments AS s JOIN files AS f ON f.pk = s.file WHERE `+where+` ORDER BY s.post_at, s.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ScheduledComment{}
	for rows.Next() {
		one := ScheduledComment{}
		if err := rows.Scan(&one.ID, &one.File, &one.User, &one.Workspace, &one.Anchor, &one.Quote, &one.Thread, &one.Text, &one.Blocks, &one.PostAt, &one.CreatedAt, &one.Refused,
			&one.FileID, &one.FileTitle, &one.Filetype, &one.FileOrg); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// ScheduledCommentsBy are a person's in a workspace, soonest first.
func (store *Store) ScheduledCommentsBy(ctx context.Context, user int64, workspace string) ([]ScheduledComment, error) {
	return store.scheduledComments(ctx, `s.user = ? AND s.workspace = ?`, user, workspace)
}

// ScheduledCommentBy is one of a person's by its ID.
func (store *Store) ScheduledCommentBy(ctx context.Context, user int64, id string) (ScheduledComment, error) {
	list, err := store.scheduledComments(ctx, `s.user = ? AND s.id = ?`, user, id)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return ScheduledComment{}, err
	}
	return list[0], nil
}

// CommentsDue are those whose time has come, but for those not to be tried
// now (later).
func (store *Store) CommentsDue(ctx context.Context, now time.Time, later []string) ([]ScheduledComment, error) {
	skipped, err := json.Marshal(append([]string{}, later...))
	if err != nil {
		return nil, err
	}
	return store.scheduledComments(ctx, `s.post_at <= ? AND s.refused = '' AND s.id NOT IN (SELECT value FROM json_each(?))`, now.Unix(), string(skipped))
}
