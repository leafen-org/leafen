package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepRemoteCanvases keeps which server keeps a canvas of a shared channel
// copied here: its tabs and canvases are that server's, asked there.
const stepRemoteCanvases = `
CREATE TABLE remote_canvases (
	file TEXT PRIMARY KEY,
	server TEXT NOT NULL REFERENCES remote_servers(id)
) STRICT;
`

// KeepRemoteCanvas notes a canvas another server keeps. One noted as a third
// server's stays that one's: what is written in it goes nowhere else.
func (w *Writer) KeepRemoteCanvas(file, server string) error {
	if !RemoteIDOK(file) {
		return ErrWords
	}
	_, err := w.exec(`INSERT INTO remote_canvases (file, server) VALUES (?, ?) ON CONFLICT (file) DO NOTHING`, file, server)
	return err
}

// RemoteCanvas is the server that keeps a canvas, ErrNotFound for none.
func (store *Store) RemoteCanvas(ctx context.Context, file string) (string, error) {
	var server string
	err := store.db.QueryRowContext(ctx, `SELECT server FROM remote_canvases WHERE file = ?`, file).Scan(&server)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return server, err
}

// RemoteUserOf is someone of another server already known here, by their
// ID there, with the organization they were met in.
func (store *Store) RemoteUserOf(ctx context.Context, server, remoteID string) (User, error) {
	var user User
	err := store.db.QueryRowContext(ctx, `SELECT u.pk, u.id FROM remote_users AS r JOIN users AS u ON u.pk = r.user WHERE r.server = ? AND r.remote_id = ?`,
		server, remoteID).Scan(&user.PK, &user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrNotFound
	}
	return user, err
}

// TabServers are the servers a file is shared with as a tab of their shared
// channels kept here.
func (store *Store) TabServers(ctx context.Context, file string) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT i.server FROM conversation_tabs AS t JOIN connect_invites AS i ON i.conversation = t.conversation
		WHERE t.target = ? AND i.status = 'approved' AND i.direction = 'outgoing' AND i.server IS NOT NULL`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []string{}
	for rows.Next() {
		var server string
		if err := rows.Scan(&server); err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}
	return servers, rows.Err()
}

// SharesWith says whether someone here is in a conversation shared with a
// server, or kept by it, that goes on.
func (store *Store) SharesWith(ctx context.Context, server string, user int64) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation
		WHERE m.user = ? AND c.archived_at IS NULL AND (c.host_server = ? OR EXISTS (SELECT 1 FROM connect_invites AS i WHERE i.conversation = c.pk AND i.server = ?
			AND i.status = 'approved' AND i.direction = 'outgoing')))`, user, server, server).Scan(&found)
	return found == 1, err
}

// IsAdminPK says whether someone looks after a workspace they are in.
func (store *Store) IsAdminPK(ctx context.Context, user int64) bool {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_members WHERE user = ? AND left_at IS NULL
		AND role IN ('primary_owner', 'owner', 'admin'))`, user).Scan(&found)
	return err == nil && found == 1
}
