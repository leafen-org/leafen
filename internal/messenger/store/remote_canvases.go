package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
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

// KeepElsewhere keeps a canvas or a list another server keeps, which one of
// its people put at the top of a channel kept here: by its ID there, theirs,
// marked as that server's (its address). One kept so before is told its
// title anew; a file of this server's, or another's, by that ID stays as it
// is, and ErrAnothers says so.
func (w *Writer) KeepElsewhere(file OldFile, server string, at time.Time) error {
	if !RemoteIDOK(file.ID) || file.Filetype != CanvasFiletype && file.Filetype != ListFiletype {
		return ErrWords
	}
	var address string
	err := w.row(`SELECT ifnull(external_url, '') FROM files WHERE id = ?`, file.ID).Scan(&address)
	switch {
	case err == nil && address != file.URL:
		return ErrAnothers
	case err == nil:
		_, err = w.exec(`UPDATE files SET name = ?1, title = ?1, deleted_at = NULL, updated_at = ?2 WHERE id = ?3`, file.Title, at.Unix(), file.ID)
	case errors.Is(err, sql.ErrNoRows):
		_, err = w.exec(`INSERT INTO files (id, user, org, name, title, filetype, external_url, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			file.ID, file.User, file.Org, file.Title, file.Title, file.Filetype, file.URL, at.Unix(), at.Unix())
	}
	if err != nil {
		return err
	}
	return w.KeepRemoteCanvas(file.ID, server)
}

// TellElsewhere is what the server keeping a canvas or a list kept here as
// its (KeepElsewhere) told of it: its title now, or that it went. It answers
// whether anything changed.
func (w *Writer) TellElsewhere(id, address, title string, gone bool, at time.Time) (bool, error) {
	result, err := w.exec(`UPDATE files SET name = iif(?1 = '', name, ?1), title = iif(?1 = '', title, ?1), deleted_at = iif(?2, ?3, deleted_at), updated_at = ?3
		WHERE id = ?4 AND external_url = ?5 AND deleted_at IS NULL AND (?2 OR ?1 != '' AND title != ?1)`, title, gone, at.Unix(), id, address)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed > 0, err
}

// TabbedIn are the conversations a file is a tab of, by their IDs.
func (store *Store) TabbedIn(ctx context.Context, file string) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT c.id FROM conversation_tabs AS t JOIN conversations AS c ON c.pk = t.conversation WHERE t.target = ?`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		found = append(found, id)
	}
	return found, rows.Err()
}

// RemoteUserOf is someone of another server already known here, by their
// ID there, with the organization they were met in: met there, or met
// by another name a server gave them (remote_names).
func (store *Store) RemoteUserOf(ctx context.Context, server, remoteID string) (User, error) {
	var user User
	err := store.db.QueryRowContext(ctx, `SELECT u.pk, u.id FROM remote_users AS r JOIN users AS u ON u.pk = r.user WHERE r.server = ?1 AND r.remote_id = ?2
		UNION ALL SELECT u.pk, u.id FROM remote_names AS h JOIN users AS u ON u.pk = h.user WHERE h.server = ?1 AND h.remote_id = ?2 LIMIT 1`,
		server, remoteID).Scan(&user.PK, &user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrNotFound
	}
	return user, err
}

// TabServers are the servers a file is shown on as a tab of a shared
// channel: those a channel kept here is shared with, and the host of a
// channel kept elsewhere that it is given to here.
func (store *Store) TabServers(ctx context.Context, file string) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT i.server FROM conversation_tabs AS t JOIN connect_invites AS i ON i.conversation = t.conversation
		WHERE t.target = ?1 AND i.status = 'approved' AND i.direction = 'outgoing' AND i.server IS NOT NULL
		UNION SELECT c.host_server FROM files AS f JOIN file_access AS a ON a.file = f.pk JOIN conversations AS c ON c.pk = a.conversation
		WHERE f.id = ?1 AND c.host_server IS NOT NULL AND c.archived_at IS NULL`, file)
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
