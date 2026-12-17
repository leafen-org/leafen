package store

import "context"

// stepRetentionKept keeps what each workspace's data retention keeps beyond
// its messages: their edits and deletions, by the kind of conversation
// ("edits:public", "edits:private", "edits:dms" — Slack's "never delete
// messages, keep edits").
const stepRetentionKept = `
CREATE TABLE retention_kept (
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	org TEXT NOT NULL REFERENCES organizations(id),
	what TEXT NOT NULL,
	PRIMARY KEY (workspace, what)
) STRICT, WITHOUT ROWID;
`

// editsKept says whether a workspace's retention keeps what a message, m,
// said before it was changed or deleted: one of its conversation's
// workspaces does for its kind, or for a direct message one of its
// organization's.
const editsKept = `EXISTS (SELECT 1 FROM conversations AS rc JOIN retention_kept AS rk
	ON rk.what = 'edits:' || (CASE rc.kind WHEN 'public' THEN 'public' WHEN 'private' THEN 'private' ELSE 'dms' END)
	WHERE rc.pk = m.conversation AND (rk.workspace IN (SELECT cw.workspace FROM conversation_workspaces AS cw WHERE cw.conversation = rc.pk)
		OR (rc.kind IN ('im', 'mpim') AND rk.org = rc.org)))`

// keptMessage says whether what a message, m, said before keeps: a hold
// covers it, or its workspace's retention keeps edits.
const keptMessage = `(` + heldMessage + ` OR ` + editsKept + `)`

// SetRetentionKept makes what a workspace's retention keeps beyond its
// messages these, and no others.
func (w *Writer) SetRetentionKept(workspace, org string, whats []string) error {
	if _, err := w.exec(`DELETE FROM retention_kept WHERE workspace = ?`, workspace); err != nil {
		return err
	}
	for _, what := range whats {
		if _, err := w.exec(`INSERT INTO retention_kept (workspace, org, what) VALUES (?, ?, ?)`, workspace, org, what); err != nil {
			return err
		}
	}
	return nil
}

// keptFile says whether a deleted file, f, stays kept: a hold covers it, or
// its organization's retention keeps deleted files (or canvases and lists)
// for their period ("deleted_files", "deleted_canvases").
const keptFile = `(` + heldFile + ` OR EXISTS (SELECT 1 FROM retention_kept AS rk WHERE rk.org = f.org
	AND rk.what = (CASE WHEN f.filetype IN ('` + CanvasFiletype + `', '` + ListFiletype + `') THEN 'deleted_canvases' ELSE 'deleted_files' END)))`

// CanvasesDue are an organization's canvases and lists last changed before a
// time, at most limit, after one read before: what a hold covers stays.
func (store *Store) CanvasesDue(ctx context.Context, org string, before int64, after FileDue, limit int) ([]FileDue, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT f.pk, f.id, f.updated_at FROM files AS f
		WHERE f.org = ?1 AND f.filetype IN ('`+CanvasFiletype+`', '`+ListFiletype+`') AND f.deleted_at IS NULL AND f.updated_at < ?2
			AND NOT `+heldFile+` AND (f.updated_at, f.pk) > (?4, ?5) ORDER BY f.updated_at, f.pk LIMIT ?3`, org, before, limit, after.CreatedAt, after.PK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := []FileDue{}
	for rows.Next() {
		one := FileDue{}
		if err := rows.Scan(&one.PK, &one.ID, &one.CreatedAt); err != nil {
			return nil, err
		}
		due = append(due, one)
	}
	return due, rows.Err()
}

// ForgetKeptDeleted lets go, some at once, of what an organization's
// deleted files its retention kept held, for those made before a time and
// covered by no hold — its canvases and lists (canvases set true), for
// those last changed before it. It says how many went.
func (w *Writer) ForgetKeptDeleted(org string, canvases bool, before int64, limit int) (int64, error) {
	if canvases {
		return w.dropDeleted(`f.org = ? AND f.filetype IN `+givenKinds+` AND f.updated_at < ? AND NOT `+heldFile, org, before, limit)
	}
	return w.dropDeleted(`f.org = ? AND f.filetype NOT IN `+givenKinds+` AND f.created_at < ? AND NOT `+heldFile, org, before, limit)
}
