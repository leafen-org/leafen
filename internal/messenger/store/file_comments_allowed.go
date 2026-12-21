package store

import (
	"context"
	"time"
)

// stepCanvasComments tells who reads a canvas from who may comment on it too
// ("볼 수 있음", "코멘트할 수 있음" — Slack's canvases' alone), and keeps who
// opened a canvas or a list. Whoever was given a canvas to read could comment
// on it till now, and still can.
const stepCanvasComments = `
ALTER TABLE file_access ADD COLUMN comments INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN everyone_comments INTEGER NOT NULL DEFAULT 0;
UPDATE file_access SET comments = 1 WHERE access = 'read' AND file IN (SELECT pk FROM files WHERE filetype = '` + CanvasFiletype + `');
UPDATE files SET everyone_comments = 1 WHERE everyone = 'read' AND filetype = '` + CanvasFiletype + `';
CREATE TABLE file_views (
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	seen_at INTEGER NOT NULL,
	PRIMARY KEY (file, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX file_views_of_user ON file_views(user, seen_at);
`

// AccessComment is what a canvas's windows and methods call reading it and
// commenting on it. It is no level of FileAccess, which says "read" of both:
// what a person may change goes by that, what they may say by MayComment.
const AccessComment = "comment"

// Level is what was given, as the windows name it.
func (grant FileGrant) Level() string {
	if grant.Access == "read" && grant.Comments {
		return AccessComment
	}
	return grant.Access
}

// EveryoneLevel is what everyone with a file's link may do, named so too.
func (file File) EveryoneLevel() string {
	return FileGrant{Access: file.Everyone, Comments: file.EveryoneComments}.Level()
}

// MayComment says whether a person may comment on a canvas and react in it,
// by any way they have to it: being its owner, what they or a conversation
// they read were given, the channel it is the own one of, or its link.
// Whoever edits it may.
func (store *Store) MayComment(ctx context.Context, viewer int64, file File) (bool, error) {
	var may bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files AS o WHERE o.pk = ?1 AND `+store.ownedHere("?2", "o")+`)
		OR EXISTS (SELECT 1 FROM file_access WHERE file = ?1 AND user = ?2 AND (access = 'write' OR comments = 1))
		OR EXISTS (SELECT 1 FROM file_access AS a JOIN conversations AS c ON c.pk = a.conversation
			WHERE a.file = ?1 AND (a.access = 'write' OR a.comments = 1) AND `+store.readableHere("?2")+`)
		OR EXISTS (SELECT 1 FROM files AS k JOIN conversations AS c ON c.pk = k.home WHERE k.pk = ?1 AND `+store.readableHere("?2")+`)
		OR EXISTS (SELECT 1 FROM files AS k JOIN org_members AS om ON om.org = k.org AND om.user = ?2 AND om.deactivated_at IS NULL
			WHERE k.pk = ?1 AND (k.everyone = 'write' OR k.everyone = 'read' AND k.everyone_comments = 1))`, file.PK, viewer).Scan(&may)
	return may, err
}

// seenAgain is how long after someone opened a file their opening it again
// is written down anew.
const seenAgain = 10 * time.Minute

// SeenLately says whether a person opened a file a moment ago, as written
// down already.
func (store *Store) SeenLately(ctx context.Context, file, user int64, now time.Time) (bool, error) {
	var lately bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_views WHERE file = ? AND user = ? AND seen_at > ?)`,
		file, user, now.Add(-seenAgain).Unix()).Scan(&lately)
	return lately, err
}

// SeeFile writes down that a person opened a file.
func (w *Writer) SeeFile(file, user int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO file_views (file, user, seen_at) VALUES (?, ?, ?) ON CONFLICT (file, user) DO UPDATE SET seen_at = excluded.seen_at`, file, user, at.Unix())
	return err
}

// FileViewers is how many people opened a file.
func (store *Store) FileViewers(ctx context.Context, file int64) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM file_views WHERE file = ?`, file).Scan(&count)
	return count, err
}
