package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepRemoteNames keeps the other names of people of other servers: someone
// met through a third — the host of a channel both are in, which knows them
// as one of that server's — has their own server's ID for them (home), as
// the host said when it introduced the two servers to each other; and
// someone a server named in a conversation it keeps here, by its ID for
// one already kept here of another server, has that ID too. By any of them,
// they are the one person.
const stepRemoteNames = `
CREATE TABLE remote_names (
	server TEXT NOT NULL REFERENCES remote_servers(id),
	remote_id TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	home INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (server, remote_id)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX remote_names_by_user ON remote_names (user, server);
CREATE UNIQUE INDEX remote_names_home ON remote_names (user) WHERE home = 1;
`

// KeepHome keeps the own server of someone met through another, and their
// ID there. One already kept here by that server's ID — met there too —
// stays the one that is, and the home is left unsaid.
func (w *Writer) KeepHome(user int64, server, remoteID string) error {
	return w.keepName(user, server, remoteID, true)
}

// KeepName keeps the ID a server gave someone kept here of another server.
func (w *Writer) KeepName(user int64, server, remoteID string) error {
	return w.keepName(user, server, remoteID, false)
}

func (w *Writer) keepName(user int64, server, remoteID string, home bool) error {
	if !RemoteIDOK(remoteID) {
		return ErrWords
	}
	var other int64
	err := w.row(`SELECT user FROM remote_users WHERE (server = ?1 AND remote_id = ?2) OR (user = ?3 AND server = ?1)
		UNION ALL SELECT user FROM remote_names WHERE (server = ?1 AND remote_id = ?2 OR user = ?3 AND server = ?1) AND NOT (?4 AND home = 1 AND user = ?3) LIMIT 1`,
		server, remoteID, user, home).Scan(&other)
	if err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if home {
		if _, err := w.exec(`DELETE FROM remote_names WHERE user = ? AND home = 1`, user); err != nil {
			return err
		}
	}
	_, err = w.exec(`INSERT INTO remote_names (server, remote_id, user, home) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, server, remoteID, user, home)
	return err
}

// HomeOf is someone of another server's own server and their ID there:
// where they were met, or the one their host said is theirs.
func (store *Store) HomeOf(ctx context.Context, user int64) (server, remoteID string, err error) {
	var first int
	err = store.db.QueryRowContext(ctx, `SELECT server, remote_id, 0 AS first FROM remote_names WHERE user = ?1 AND home = 1
		UNION ALL SELECT server, remote_id, 1 FROM remote_users WHERE user = ?1 ORDER BY first LIMIT 1`, user).Scan(&server, &remoteID, &first)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return server, remoteID, err
}

// MetThrough says whether someone of another server was met through one
// that may not be their own — none said where they are at home, or one
// did and it is another —: that server's ID and theirs there.
func (store *Store) MetThrough(ctx context.Context, user int64) (server, remoteID string, ok bool) {
	err := store.db.QueryRowContext(ctx, `SELECT r.server, r.remote_id FROM remote_users AS r LEFT JOIN remote_names AS h ON h.user = r.user AND h.home = 1
		WHERE r.user = ? AND (h.user IS NULL OR h.server != r.server)`, user).Scan(&server, &remoteID)
	return server, remoteID, err == nil
}

// RemoteRowOf is someone known here by the ID a server gave them the way
// they were met: not by another name it or another said.
func (store *Store) RemoteRowOf(ctx context.Context, server, remoteID string) (User, error) {
	var user User
	err := store.db.QueryRowContext(ctx, `SELECT u.pk, u.id FROM remote_users AS r JOIN users AS u ON u.pk = r.user WHERE r.server = ? AND r.remote_id = ?`,
		server, remoteID).Scan(&user.PK, &user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrNotFound
	}
	return user, err
}

// KnownTo says whether a server knows someone of another kept here, as far
// as this one can tell: it is where they were met or their home, it named
// them before, or they are in a conversation here, still open, that it is
// shared with or one of its own people is in. Its word for one it doesn't
// know is no more than its word for one of its own.
func (store *Store) KnownTo(ctx context.Context, server string, user int64) (bool, error) {
	var one int
	err := store.db.QueryRowContext(ctx, `SELECT 1 FROM remote_users WHERE user = ?1 AND server = ?2
		UNION ALL SELECT 1 FROM remote_names WHERE user = ?1 AND server = ?2
		UNION ALL SELECT 1 FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation
			WHERE m.user = ?1 AND c.archived_at IS NULL AND c.kind IN ('public', 'private', 'mpim') AND (
				c.host_server IS NULL AND EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND server = ?2 AND status = 'approved' AND direction = 'outgoing')
				OR EXISTS (SELECT 1 FROM conversation_members AS o JOIN remote_users AS r ON r.user = o.user WHERE o.conversation = c.pk AND r.server = ?2
					AND NOT EXISTS (SELECT 1 FROM remote_names AS h WHERE h.user = r.user AND h.home = 1 AND h.server != ?2))
				OR EXISTS (SELECT 1 FROM conversation_members AS o JOIN remote_names AS h ON h.user = o.user AND h.home = 1 WHERE o.conversation = c.pk AND h.server = ?2))
		LIMIT 1`, user, server).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// TheirIDs are, for a server, the IDs its people have there by the IDs they
// have here: those met there, and those it has another name for — its own
// met through a third, and others it named.
func (store *Store) TheirIDs(ctx context.Context, server string) (map[string]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id, r.remote_id FROM remote_users AS r JOIN users AS u ON u.pk = r.user WHERE r.server = ?1
		UNION ALL SELECT u.id, h.remote_id FROM remote_names AS h JOIN users AS u ON u.pk = h.user WHERE h.server = ?1`, server)
	return idPairs(rows, err)
}

// OwnIDs are, for a server, its own people kept here — those whose home it
// is — by the IDs they have here and there: not those it introduced of
// another server's.
func (store *Store) OwnIDs(ctx context.Context, server string) (map[string]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id, r.remote_id FROM remote_users AS r JOIN users AS u ON u.pk = r.user
		WHERE r.server = ?1 AND NOT EXISTS (SELECT 1 FROM remote_names AS h WHERE h.user = r.user AND h.home = 1 AND h.server != ?1)
		UNION ALL SELECT u.id, h.remote_id FROM remote_names AS h JOIN users AS u ON u.pk = h.user WHERE h.server = ?1 AND h.home = 1`, server)
	return idPairs(rows, err)
}

// metWithBoth says someone kept here as one of a server's (r, of ?1) is in a
// channel kept here, still open, and shared with both that server and
// another (?2): there they may have met that one's people.
const metWithBoth = `EXISTS (SELECT 1 FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation
	WHERE m.user = r.user AND c.host_server IS NULL AND c.archived_at IS NULL AND c.kind IN ('public', 'private')
		AND EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND server = ?1 AND status = 'approved' AND direction = 'outgoing')
		AND EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND server = ?2 AND status = 'approved' AND direction = 'outgoing'))`

// Met is someone of another server kept here, by the ID they have here and
// the one they have there.
type Met struct{ Here, There string }

// MetTogether are, of the people of one server kept here, those in a channel
// kept here and shared with both that server and another, still open: of
// them, the other server may know any, met in that channel. However many,
// they come a page at a time to the last, by their IDs there: limit of
// those after one ("" for the first), and whether more follow.
func (store *Store) MetTogether(ctx context.Context, server, other, after string, limit int) ([]Met, bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id, r.remote_id FROM remote_users AS r JOIN users AS u ON u.pk = r.user
		WHERE r.server = ?1 AND r.remote_id > ?3 AND `+metWithBoth+` ORDER BY r.remote_id LIMIT ?4`, server, other, after, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	page := []Met{}
	for rows.Next() {
		var one Met
		if err := rows.Scan(&one.Here, &one.There); err != nil {
			return nil, false, err
		}
		page = append(page, one)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(page) > limit {
		return page[:limit], true, nil
	}
	return page, false, nil
}

// MetWith says whether someone kept here as one of a server's is in such a
// channel with another server's people: asked of one, whoever else is.
func (store *Store) MetWith(ctx context.Context, server, other string, user int64) (bool, error) {
	var met bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM remote_users AS r WHERE r.user = ?3 AND r.server = ?1 AND `+metWithBoth+`)`,
		server, other, user).Scan(&met)
	return met, err
}

func idPairs(rows *sql.Rows, err error) (map[string]string, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]string{}
	for rows.Next() {
		var here, there string
		if err := rows.Scan(&here, &there); err != nil {
			return nil, err
		}
		found[here] = there
	}
	return found, rows.Err()
}

// HearOfTeam keeps an organization of another server's heard of through a
// third: one known already stays as it is, cut off or not.
func (w *Writer) HearOfTeam(id, server, name string, at time.Time) error {
	if !RemoteIDOK(id) {
		return ErrWords
	}
	_, err := w.exec(`INSERT INTO external_teams (id, server, name, connected_at) VALUES (?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`, id, server, RemoteName(name), at.Unix())
	return err
}

// HostsOf are the servers keeping conversations someone here is in, still
// open: those they may meet others' servers through, all of them, in the
// order of their IDs.
func (store *Store) HostsOf(ctx context.Context, user int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT c.host_server FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation
		WHERE m.user = ? AND c.host_server IS NOT NULL AND c.archived_at IS NULL AND c.kind IN ('public', 'private') ORDER BY c.host_server`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var one string
		if err := rows.Scan(&one); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// UserID is someone's ID by their number.
func (store *Store) UserID(ctx context.Context, pk int64) (string, error) {
	var id string
	err := store.db.QueryRowContext(ctx, `SELECT id FROM users WHERE pk = ?`, pk).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, err
}
