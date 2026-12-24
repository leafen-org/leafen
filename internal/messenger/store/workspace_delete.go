package store

import (
	"context"
	"database/sql"
	"time"
)

// Deleting a workspace: its channels go with what is written in them — one
// shared with other workspaces stays with those —, its apps, workflows,
// invitations and its bridge end, and no one finds it any more. What its
// channels held is let go of by the clean-up as of any channel deleted whole, a
// legal hold's kept until it is released. The last of an organization takes its
// direct messages and files with it.

// DeletedWorkspace is what a workspace deleted took with it.
type DeletedWorkspace struct {
	// Accounts are its people's.
	Accounts []string
	Last     bool
}

// DeleteWorkspace deletes a workspace.
func (w *Writer) DeleteWorkspace(workspace Workspace, at time.Time) (DeletedWorkspace, error) {
	gone := DeletedWorkspace{}
	if err := w.row(`SELECT NOT EXISTS (SELECT 1 FROM workspaces WHERE org = ? AND id != ? AND deleted_at IS NULL)`, workspace.Org, workspace.ID).Scan(&gone.Last); err != nil {
		return gone, err
	}
	var err error
	if gone.Accounts, err = w.texts(`SELECT u.account_id FROM workspace_members AS wm JOIN users AS u ON u.pk = wm.user
		WHERE wm.workspace = ? AND wm.left_at IS NULL AND u.account_id IS NOT NULL`, workspace.ID); err != nil {
		return gone, err
	}
	for _, one := range []struct {
		query string
		end   func(string, time.Time) error
	}{
		{`SELECT id FROM workflows WHERE workspace = ? AND deleted_at IS NULL`, w.DeleteWorkflow},
		// An app installed nowhere else goes with its installation here.
		{`SELECT a.id FROM apps AS a JOIN app_installations AS i ON i.app = a.id AND i.uninstalled_at IS NULL
			WHERE i.workspace = ? AND a.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM app_installations AS o
				WHERE o.app = a.id AND o.uninstalled_at IS NULL AND ifnull(o.workspace, '') != i.workspace)`, w.DeleteApp},
		{`SELECT id FROM app_installations WHERE workspace = ? AND uninstalled_at IS NULL`, w.Uninstall},
		{`SELECT b.id FROM bridges AS b JOIN conversation_workspaces AS cw ON cw.conversation = b.conversation
			WHERE cw.workspace = ? AND b.stopped_at IS NULL`, w.StopBridge},
		{`SELECT id FROM invites WHERE workspace = ? AND revoked_at IS NULL AND accepted_at IS NULL`, w.EndInvite},
	} {
		ids, err := w.texts(one.query, workspace.ID)
		if err != nil {
			return gone, err
		}
		for _, id := range ids {
			if err := one.end(id, at); err != nil {
				return gone, err
			}
		}
	}
	if err := w.DropSlackLink(workspace.ID, at, ""); err != nil {
		return gone, err
	}
	channels, err := w.numbers(`SELECT c.pk FROM conversations AS c JOIN conversation_workspaces AS cw ON cw.conversation = c.pk
		WHERE cw.workspace = ?1 AND c.erased_at IS NULL AND NOT EXISTS (SELECT 1 FROM conversation_workspaces AS o JOIN workspaces AS ow ON ow.id = o.workspace
			WHERE o.conversation = c.pk AND o.workspace != ?1 AND ow.deleted_at IS NULL)`, workspace.ID)
	if err != nil {
		return gone, err
	}
	if gone.Last {
		if channels, err = w.numbers(`SELECT pk FROM conversations WHERE org = ? AND erased_at IS NULL`, workspace.Org); err != nil {
			return gone, err
		}
	}
	for _, channel := range channels {
		if err := w.Erase(channel, at); err != nil {
			return gone, err
		}
	}
	for _, change := range []string{
		`DELETE FROM conversation_workspaces WHERE workspace = ?1 AND ?2 = ?2`,
		`DELETE FROM idp_group_placed WHERE place = ?1 AND ?2 = ?2`,
		`DELETE FROM idp_group_workspaces WHERE workspace = ?1 AND ?2 = ?2`,
		`DELETE FROM workspace_exports WHERE workspace = ?1 AND ?2 = ?2`,
		`DELETE FROM app_installation_teams WHERE workspace = ?1 AND ?2 = ?2`,
		// Its address is free for another at once.
		`UPDATE workspaces SET deleted_at = ?2, domain = 'deleted-' || lower(id), icon_key = NULL WHERE id = ?1`,
	} {
		if _, err := w.exec(change, workspace.ID, at.Unix()); err != nil {
			return gone, err
		}
	}
	return gone, nil
}

// texts and numbers are a query's one column.
func (w *Writer) texts(query string, args ...any) ([]string, error) {
	return column(w, func(rows *sql.Rows, one *string) error { return rows.Scan(one) }, query, args...)
}

func (w *Writer) numbers(query string, args ...any) ([]int64, error) {
	return column(w, func(rows *sql.Rows, one *int64) error { return rows.Scan(one) }, query, args...)
}

func column[T any](w *Writer, scan func(*sql.Rows, *T) error, query string, args ...any) ([]T, error) {
	rows, err := w.tx.QueryContext(w.ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []T{}
	for rows.Next() {
		var one T
		if err := scan(rows, &one); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// SharedFrom are a workspace's channels other servers are in.
func (store *Store) SharedFrom(ctx context.Context, workspace string) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT i.conversation FROM connect_invites AS i JOIN conversation_workspaces AS cw ON cw.conversation = i.conversation
		WHERE cw.workspace = ? AND i.status = 'approved' AND i.direction = 'outgoing'`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []int64{}
	for rows.Next() {
		var one int64
		if err := rows.Scan(&one); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// AppsMadeFor counts the apps that go with a workspace: those installed
// there and nowhere else.
func (store *Store) AppsMadeFor(ctx context.Context, workspace string) (int, error) {
	var count int
	err := store.db.QueryRowContext(ctx, `SELECT count(DISTINCT a.id) FROM apps AS a JOIN app_installations AS i ON i.app = a.id AND i.uninstalled_at IS NULL
		WHERE i.workspace = ? AND a.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM app_installations AS o
			WHERE o.app = a.id AND o.uninstalled_at IS NULL AND ifnull(o.workspace, '') != i.workspace)`, workspace).Scan(&count)
	return count, err
}

// GoneOrganizations are those whose last workspace was deleted, while
// something of theirs is still kept: a conversation's messages, or a file.
func (store *Store) GoneOrganizations(ctx context.Context) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT o.id FROM organizations AS o WHERE EXISTS (SELECT 1 FROM workspaces WHERE org = o.id)
		AND NOT EXISTS (SELECT 1 FROM workspaces WHERE org = o.id AND deleted_at IS NULL)
		AND (EXISTS (SELECT 1 FROM files WHERE org = o.id AND deleted_at IS NULL)
			OR EXISTS (SELECT 1 FROM conversations AS c JOIN messages AS m ON m.conversation = c.pk WHERE c.org = o.id))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var org string
		if err := rows.Scan(&org); err != nil {
			return nil, err
		}
		found = append(found, org)
	}
	return found, rows.Err()
}

// FilesLeft are some of an organization's files not yet deleted.
func (store *Store) FilesLeft(ctx context.Context, org string, most int) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id FROM files WHERE org = ? AND deleted_at IS NULL ORDER BY pk LIMIT ?`, org, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
