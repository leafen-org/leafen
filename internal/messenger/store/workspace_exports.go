package store

import (
	"context"
	"database/sql"
)

// The exports made of a workspace: when each was asked for, by whom and of
// which days, how far it is, and its file while it lasts.

// tableWorkspaceExports is a step's (stepImportsAgain); a file's key is let go
// of as every other of the messenger's area (heldPlaces).
const tableWorkspaceExports = `
CREATE TABLE workspace_exports (
	id TEXT PRIMARY KEY,
	workspace TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
	requested_by INTEGER REFERENCES users(pk),
	scheduled INTEGER NOT NULL DEFAULT 0,
	from_at INTEGER NOT NULL DEFAULT 0,
	to_at INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL CHECK (status IN ('running', 'ready', 'failed', 'expired')),
	messages INTEGER NOT NULL DEFAULT 0,
	size INTEGER NOT NULL DEFAULT 0,
	stored_key TEXT,
	created_at INTEGER NOT NULL,
	finished_at INTEGER
) STRICT;
CREATE INDEX workspace_exports_workspace ON workspace_exports(workspace, created_at);
CREATE INDEX workspace_exports_stored ON workspace_exports(stored_key) WHERE stored_key IS NOT NULL;
`

var workspaceExportPlace = [][2]string{{"workspace_exports", "stored_key"}}

// WorkspaceExport is one: From and To are the days' ends, 0 for either
// open; Messages is how many it holds so far, and Size how large its file is.
type WorkspaceExport struct {
	ID, Workspace, Status, Key string
	By                         int64
	Scheduled                  bool
	From, To                   int64
	Messages                   int
	Size                       int64
	CreatedAt, FinishedAt      int64
}

const workspaceExportColumns = `id, workspace, ifnull(requested_by, 0), scheduled, from_at, to_at, status, messages, size, ifnull(stored_key, ''), created_at, ifnull(finished_at, 0)`

// WorkspaceExports are a workspace's, the latest first, at most limit.
func (store *Store) WorkspaceExports(ctx context.Context, workspace string, limit int) ([]WorkspaceExport, error) {
	return store.workspaceExports(ctx, `WHERE workspace = ? ORDER BY created_at DESC, id DESC LIMIT ?`, workspace, limit)
}

// WorkspaceExportsRunning are those to go on with as the server starts.
func (store *Store) WorkspaceExportsRunning(ctx context.Context) ([]WorkspaceExport, error) {
	return store.workspaceExports(ctx, `WHERE status = 'running' ORDER BY created_at, id`)
}

// WorkspaceExportsOver are those whose files were made before a time.
func (store *Store) WorkspaceExportsOver(ctx context.Context, before int64) ([]WorkspaceExport, error) {
	return store.workspaceExports(ctx, `WHERE status = 'ready' AND finished_at < ?`, before)
}

// WorkspaceExportByID is one by its ID, ErrNotFound for none.
func (store *Store) WorkspaceExportByID(ctx context.Context, id string) (WorkspaceExport, error) {
	found, err := store.workspaceExports(ctx, `WHERE id = ?`, id)
	if err == nil && len(found) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return WorkspaceExport{}, err
	}
	return found[0], nil
}

func (store *Store) workspaceExports(ctx context.Context, where string, args ...any) ([]WorkspaceExport, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+workspaceExportColumns+` FROM workspace_exports `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []WorkspaceExport{}
	for rows.Next() {
		one := WorkspaceExport{}
		if err := rows.Scan(&one.ID, &one.Workspace, &one.By, &one.Scheduled, &one.From, &one.To, &one.Status, &one.Messages, &one.Size, &one.Key, &one.CreatedAt, &one.FinishedAt); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// SaveWorkspaceExport keeps one as it stands.
func (w *Writer) SaveWorkspaceExport(one WorkspaceExport) error {
	key, finished := sql.NullString{String: one.Key, Valid: one.Key != ""}, sql.NullInt64{Int64: one.FinishedAt, Valid: one.FinishedAt != 0}
	_, err := w.exec(`INSERT INTO workspace_exports (id, workspace, requested_by, scheduled, from_at, to_at, status, messages, size, stored_key, created_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET status = excluded.status, messages = excluded.messages, size = excluded.size, stored_key = excluded.stored_key, finished_at = excluded.finished_at`,
		one.ID, one.Workspace, one.By, one.Scheduled, one.From, one.To, one.Status, one.Messages, one.Size, key, one.CreatedAt, finished)
	return err
}
