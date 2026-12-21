package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
)

// stepConnectInvites gives a channel's invitation to another Leafen server
// what it travels with: its one-use secret, whether those invited may only
// post (external_limited), which way it goes — sent from here, or one
// accepted here that another server hosts —, who accepted it, and the
// hosting server's address for one accepted here.
// stepInviteRequests marks an invitation its workspace's administrators look
// at before it is sent (Slack's invite requests): 1 waiting, 2 approved, 3
// denied, 0 for one sent at once.
const stepInviteRequests = `
ALTER TABLE connect_invites ADD COLUMN requested INTEGER NOT NULL DEFAULT 0;
`

const stepConnectInvites = `
ALTER TABLE connect_invites ADD COLUMN secret TEXT NOT NULL DEFAULT '';
ALTER TABLE connect_invites ADD COLUMN limited INTEGER NOT NULL DEFAULT 1;
ALTER TABLE connect_invites ADD COLUMN direction TEXT NOT NULL DEFAULT 'outgoing';
ALTER TABLE connect_invites ADD COLUMN accepting TEXT NOT NULL DEFAULT '';
ALTER TABLE connect_invites ADD COLUMN host TEXT NOT NULL DEFAULT '';
`

// ConnectInvite is a channel's invitation to another server.
type ConnectInvite struct {
	ID           string
	Conversation int64
	Server       string
	Email        string
	Team         string
	InvitedBy    int64
	Status       string
	CreatedAt    int64
	DecidedAt    int64
	Secret       Secret
	Limited      bool
	Direction    string
	Accepting    string
	Host         string
	Requested    int
	// Note is what its inviter wrote to whom it invites (stepInviteNotes).
	Note string
	// MadeMs is when it was made, in Unix milliseconds (stepCutMoments).
	MadeMs int64
	// A share link anyone may take keeps its secret only as SecretHash,
	// until ExpiresAt (Unix seconds); one taken by a link names it as Link
	// (stepShareLinks).
	SecretHash string
	ExpiresAt  int64
	Link       string
	// Invitee is whom one made by name is for, 0 for one by email
	// (stepInvitees).
	Invitee int64
}

const connectInviteColumns = `id, conversation, ifnull(server, ''), ifnull(email, ''), ifnull(external_team, ''), ifnull(invited_by, 0), status, created_at,
	ifnull(decided_at, 0), secret, limited, direction, accepting, host, requested, note, ` + madeMs + `, secret_hash, expires_at, link, ifnull(invitee, 0)`

func scanConnectInvite(row interface{ Scan(...any) error }) (ConnectInvite, error) {
	one := ConnectInvite{}
	err := row.Scan(&one.ID, &one.Conversation, &one.Server, &one.Email, &one.Team, &one.InvitedBy, &one.Status, &one.CreatedAt, &one.DecidedAt,
		&one.Secret, &one.Limited, &one.Direction, &one.Accepting, &one.Host, &one.Requested, &one.Note, &one.MadeMs, &one.SecretHash, &one.ExpiresAt, &one.Link, &one.Invitee)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

func (store *Store) ConnectInviteByID(ctx context.Context, id string) (ConnectInvite, error) {
	return scanConnectInvite(store.db.QueryRowContext(ctx, `SELECT `+connectInviteColumns+` FROM connect_invites WHERE id = ?`, id))
}

// ConnectInvites are the invitations of conversations of an organization,
// the newest first; pending says only those not decided yet.
func (store *Store) ConnectInvites(ctx context.Context, org string, pending bool) ([]ConnectInvite, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+connectInviteColumns+` FROM connect_invites
		WHERE conversation IN (SELECT pk FROM conversations WHERE org = ?) AND (? = 0 OR status IN ('pending', 'accepted'))
		ORDER BY created_at DESC, id`, org, pending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ConnectInvite{}
	for rows.Next() {
		one, err := scanConnectInvite(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// SharedServers are the servers a conversation is shared with: those whose
// invitation to it was approved.
func (store *Store) SharedServers(ctx context.Context, conversation int64) ([]RemoteServer, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+remoteServerColumns+` FROM remote_servers WHERE trust != 'blocked'
		AND id IN (SELECT server FROM connect_invites WHERE conversation = ? AND status = 'approved' AND direction = 'outgoing')`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []RemoteServer{}
	for rows.Next() {
		one, err := scanRemoteServer(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

func (w *Writer) AddConnectInvite(one ConnectInvite) error {
	nothing := func(word string) any {
		if word == "" {
			return nil
		}
		return word
	}
	_, err := w.exec(`INSERT INTO connect_invites (id, conversation, server, email, external_team, invited_by, status, created_at, secret, limited, direction, accepting, host, requested,
		note, made_ms, secret_hash, expires_at, link, invitee)
		VALUES (?, ?, ?, ?, ?, nullif(?, 0), ?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?, ?, ?, nullif(?, 0))`, one.ID, one.Conversation, nothing(one.Server),
		nothing(one.Email), nothing(one.Team), one.InvitedBy, one.Status, one.CreatedAt, one.Secret, one.Limited, one.Direction, one.Accepting, one.Host, one.Requested, one.Note, one.MadeMs,
		one.SecretHash, one.ExpiresAt, one.Link, one.Invitee)
	return err
}

// TookInvite keeps an invitation of another server's someone here took; one
// taken again stays one.
func (w *Writer) TookInvite(one ConnectInvite) error {
	if _, err := w.exec(`DELETE FROM connect_invites WHERE id = ? AND direction = 'incoming' AND conversation = ?`, one.ID, one.Conversation); err != nil {
		return err
	}
	return w.AddConnectInvite(one)
}

// KnowTeam keeps another server's organization by its ID, connected from
// now on — as someone here takes its invitation, or one of theirs it took
// is approved. One kept as a third server's stays that one's (ErrAnothers).
func (w *Writer) KnowTeam(id, server, name string, at time.Time) error {
	return w.keepTeam(id, server, name, at, `NULL`)
}

// MeetTeam keeps an organization that waits on an administrator here to
// approve it: not connected until then, one connected already staying so.
func (w *Writer) MeetTeam(id, server, name string, at time.Time) error {
	return w.keepTeam(id, server, name, at, `external_teams.disconnected_at`)
}

// keepTeam keeps an organization of another server's: a name not said
// ("") leaves the one known, as no organization goes by none. One kept as
// another server's stays so, but for one set aside for this one
// (KnowServerInPlace): it goes on as this one's, met anew — disconnected
// there by the server set aside, it waits on an approval here as any.
func (w *Writer) keepTeam(id, server, name string, at time.Time, ended string) error {
	if !RemoteIDOK(id) {
		return ErrWords
	}
	result, err := w.exec(`INSERT INTO external_teams (id, server, name, connected_at, disconnected_at) VALUES (?1, ?2, ?3, ?4, iif(?5, NULL, ?4))
		ON CONFLICT (id) DO UPDATE SET name = iif(excluded.name = '', external_teams.name, excluded.name), server = excluded.server, disconnected_at = `+ended+`,
			connected_at = iif(?5 AND external_teams.disconnected_at IS NOT NULL, excluded.connected_at, external_teams.connected_at),
			cut_at = iif(ifnull(external_teams.server, excluded.server) = excluded.server, external_teams.cut_at, nullif(external_teams.cut_at, 0))
			WHERE external_teams.server IS NULL OR external_teams.server = excluded.server
				OR external_teams.server IN (SELECT id FROM remote_servers WHERE address LIKE 'set-aside:' || id || ':' || ?2 || ':%')`,
		id, server, RemoteName(name), at.Unix(), ended == `NULL`)
	if err != nil {
		return err
	}
	if kept, err := result.RowsAffected(); err != nil || kept == 0 {
		return errors.Join(err, ErrAnothers)
	}
	return nil
}

// TeamOf says whether an organization is a server's and connected: not one
// kept as another's, nor one an administrator here cut off. One not known
// yet is the server's to name.
func (store *Store) TeamOf(ctx context.Context, id, server string) (bool, error) {
	var keeper string
	var ended bool
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(server, ''), disconnected_at IS NOT NULL FROM external_teams WHERE id = ?`, id).Scan(&keeper, &ended)
	if errors.Is(err, sql.ErrNoRows) {
		return RemoteIDOK(id), nil
	}
	return err == nil && keeper == server && !ended, err
}

// RemoteUser is someone of another server, kept here by the ID they have
// there where nothing here has it, named in an organization's profiles.
func (w *Writer) RemoteUser(org, server, remoteID, name, photo string, at time.Time) (User, error) {
	var user User
	if name = RemoteName(name); !RemoteIDOK(remoteID) {
		return user, ErrWords
	}
	err := w.row(`SELECT u.pk, u.id FROM remote_users AS r JOIN users AS u ON u.pk = r.user WHERE r.server = ?1 AND r.remote_id = ?2
		UNION ALL SELECT u.pk, u.id FROM remote_names AS h JOIN users AS u ON u.pk = h.user WHERE h.server = ?1 AND h.remote_id = ?2 LIMIT 1`, server, remoteID).
		Scan(&user.PK, &user.ID)
	if err == nil {
		// A name not told keeps the one known.
		if name == "" {
			return user, nil
		}
		_, err = w.exec(`UPDATE remote_users SET name = ?, photo_url = ?, updated_at = ? WHERE user = ?`, name, photo, at.Unix(), user.PK)
		if err == nil {
			err = w.RealName(user.PK, org, name, "", at)
		}
		return user, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return user, err
	}
	id, err := w.free("users", remoteID, func() (string, error) { return ids.New(ids.User) })
	if err != nil {
		return user, err
	}
	result, err := w.exec(`INSERT INTO users (id, kind, tomb_name, created_at) VALUES (?, 'remote', ?, ?)`, id, name, at.Unix())
	if err != nil {
		return user, err
	}
	user.ID = id
	if user.PK, err = result.LastInsertId(); err != nil {
		return user, err
	}
	if _, err := w.exec(`INSERT INTO remote_users (user, server, remote_id, name, photo_url, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		user.PK, server, remoteID, name, photo, at.Unix()); err != nil {
		return user, err
	}
	return user, w.RealName(user.PK, org, name, "", at)
}

// HostedBy says a conversation's keeper is another server, by its ID.
func (w *Writer) HostedBy(conversation int64, server string) error {
	_, err := w.exec(`UPDATE conversations SET host_server = ? WHERE pk = ?`, server, conversation)
	return err
}

// HostOf is the server keeping a conversation, "" for this one.
func (store *Store) HostOf(ctx context.Context, conversation int64) (string, error) {
	var host sql.NullString
	err := store.db.QueryRowContext(ctx, `SELECT host_server FROM conversations WHERE pk = ?`, conversation).Scan(&host)
	return host.String, err
}

// SharedChannels are the conversations kept here and shared with other
// servers: by each conversation's ID, the servers' IDs.
func (store *Store) SharedChannels(ctx context.Context) (map[string][]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT c.id, i.server FROM connect_invites AS i JOIN conversations AS c ON c.pk = i.conversation
		JOIN remote_servers AS s ON s.id = i.server WHERE i.status = 'approved' AND i.direction = 'outgoing' AND c.host_server IS NULL AND s.trust != 'blocked'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string][]string{}
	for rows.Next() {
		var channel, server string
		if err := rows.Scan(&channel, &server); err != nil {
			return nil, err
		}
		found[channel] = append(found[channel], server)
	}
	return found, rows.Err()
}

// ConversationPK is a conversation's number by its ID.
func (store *Store) ConversationPK(ctx context.Context, id string) (int64, error) {
	var pk int64
	err := store.db.QueryRowContext(ctx, `SELECT pk FROM conversations WHERE id = ?`, id).Scan(&pk)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return pk, err
}

// UserPK is a user's number by their ID, for anyone kept here.
func (store *Store) UserPK(ctx context.Context, id string) (int64, string, error) {
	var pk int64
	var kind string
	err := store.db.QueryRowContext(ctx, `SELECT pk, kind FROM users WHERE id = ?`, id).Scan(&pk, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	return pk, kind, err
}

// ExternalTeam is another server's organization this one is connected with.
type ExternalTeam struct {
	ID, Server, Name   string
	ConnectedAt, Ended int64
	// Waits says it isn't connected for waiting on an approval (MeetTeam).
	Waits bool
}

// ExternalTeams are the organizations of other servers known here, with the
// channels of an organization's shared with each.
func (store *Store) ExternalTeams(ctx context.Context) ([]ExternalTeam, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, ifnull(server, ''), name, connected_at, ifnull(disconnected_at, 0), disconnected_at IS NOT NULL AND cut_at IS NULL
		FROM external_teams ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ExternalTeam{}
	for rows.Next() {
		one := ExternalTeam{}
		if err := rows.Scan(&one.ID, &one.Server, &one.Name, &one.ConnectedAt, &one.Ended, &one.Waits); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// TeamChannels are the conversations of an organization shared with another
// organization, kept here or there, by kind.
func (store *Store) TeamChannels(ctx context.Context, org, team string) (map[string]int, []int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT c.pk, c.kind FROM connect_invites AS i JOIN conversations AS c ON c.pk = i.conversation
		LEFT JOIN external_teams AS t ON t.server = i.server
		WHERE c.org = ? AND i.status = 'approved' AND (i.external_team = ? OR t.id = ?)`, org, team, team)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	counts, pks := map[string]int{}, []int64{}
	for rows.Next() {
		var pk int64
		var kind string
		if err := rows.Scan(&pk, &kind); err != nil {
			return nil, nil, err
		}
		counts[kind]++
		pks = append(pks, pk)
	}
	return counts, pks, rows.Err()
}

// Unshare ends a conversation's sharing with a server: its invitations to
// it are revoked.
func (w *Writer) Unshare(conversation int64, server string, at time.Time) error {
	_, err := w.exec(`UPDATE connect_invites SET status = 'revoked', decided_at = ? WHERE conversation = ? AND server = ? AND status IN ('approved', 'accepted', 'pending')`,
		at.Unix(), conversation, server)
	return err
}

// SetInviteLimited changes whether a server's people only post in a
// conversation (Slack's external_limited).
func (w *Writer) SetInviteLimited(conversation int64, server string, limited bool) (int64, error) {
	result, err := w.exec(`UPDATE connect_invites SET limited = ? WHERE conversation = ? AND server = ? AND status = 'approved'`, limited, conversation, server)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// AcceptedBy says whether someone of another server with an email accepted
// an invitation of an organization's. Direct messages opened with someone of
// another server are approved with no one's acceptance kept, so an empty
// acceptance is no one's.
func (store *Store) AcceptedBy(ctx context.Context, org, email string) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM connect_invites AS i JOIN conversations AS c ON c.pk = i.conversation
		WHERE c.org = ? AND i.direction = 'outgoing' AND i.status = 'approved'
			AND lower(json_extract(CASE WHEN json_valid(i.accepting) THEN i.accepting END, '$.accepting_user.email')) = lower(?)`, org, email).Scan(&found)
	return found > 0, err
}

// NamesOf are the names people go by, by their IDs: their display name in an
// organization, else their real one, else the name kept on them.
func (store *Store) NamesOf(ctx context.Context, ids []string) (map[string]string, error) {
	found := map[string]string{}
	for _, id := range ids {
		var name string
		err := store.db.QueryRowContext(ctx, `SELECT coalesce((SELECT coalesce(nullif(trim(p.display_name), ''), nullif(p.real_name, '')) FROM profiles AS p WHERE p.user = u.pk LIMIT 1), u.tomb_name, '')
			FROM users AS u WHERE u.id = ?`, id).Scan(&name)
		if err == nil && name != "" {
			found[id] = name
		}
	}
	return found, nil
}

// ConnectRequests are an organization's invite requests: those waiting, and
// those approved or denied when asked.
func (store *Store) ConnectRequests(ctx context.Context, org string, approved, denied bool) ([]ConnectInvite, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+connectInviteColumns+` FROM connect_invites
		WHERE conversation IN (SELECT pk FROM conversations WHERE org = ?) AND (requested = 1 OR (? AND requested = 2) OR (? AND requested = 3))
		ORDER BY created_at DESC, id`, org, approved, denied)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ConnectInvite{}
	for rows.Next() {
		one, err := scanConnectInvite(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// stepIncomingInvites keeps the invitations other servers send this one's
// people by name (Slack Connect between organizations already connected):
// the host, its one-use secret, the channel as named there, who invited,
// and whether it was taken.
const stepIncomingInvites = `
CREATE TABLE incoming_invites (
	id TEXT PRIMARY KEY,
	host TEXT NOT NULL,
	server TEXT NOT NULL,
	secret TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	about TEXT NOT NULL DEFAULT '{}',
	status TEXT NOT NULL DEFAULT 'pending',
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX incoming_invites_user ON incoming_invites(user, status);
`

// IncomingInvite is an invitation of another server's to someone here.
type IncomingInvite struct {
	ID, Host, Server string
	Secret           Secret
	User             int64
	About, Status    string
	// MadeMs is when it came, in Unix milliseconds (stepCutMoments).
	CreatedAt, MadeMs int64
}

func (w *Writer) AddIncomingInvite(one IncomingInvite) error {
	_, err := w.exec(`INSERT INTO incoming_invites (id, host, server, secret, user, about, status, created_at, made_ms) VALUES (?, ?, ?, ?, ?, ?, 'pending', ?, nullif(?, 0))
		ON CONFLICT (id) DO NOTHING`, one.ID, one.Host, one.Server, one.Secret, one.User, one.About, one.CreatedAt, one.MadeMs)
	return err
}

func (w *Writer) TakeIncomingInvite(id, status string) error {
	_, err := w.exec(`UPDATE incoming_invites SET status = ? WHERE id = ?`, status, id)
	return err
}

func (store *Store) IncomingInvites(ctx context.Context, user int64, all bool) ([]IncomingInvite, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, host, server, secret, user, about, status, created_at, `+madeMs+` FROM incoming_invites
		WHERE (user = ? OR ?) AND status = 'pending' ORDER BY created_at DESC, id`, user, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []IncomingInvite{}
	for rows.Next() {
		one := IncomingInvite{}
		if err := rows.Scan(&one.ID, &one.Host, &one.Server, &one.Secret, &one.User, &one.About, &one.Status, &one.CreatedAt, &one.MadeMs); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

func (store *Store) IncomingInviteByID(ctx context.Context, id string) (IncomingInvite, error) {
	one := IncomingInvite{}
	err := store.db.QueryRowContext(ctx, `SELECT id, host, server, secret, user, about, status, created_at, `+madeMs+` FROM incoming_invites WHERE id = ?`, id).
		Scan(&one.ID, &one.Host, &one.Server, &one.Secret, &one.User, &one.About, &one.Status, &one.CreatedAt, &one.MadeMs)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// RemotePerson is the server and the ID there of someone of another server.
func (store *Store) RemotePerson(ctx context.Context, id string) (server, remoteID string, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT r.server, r.remote_id FROM remote_users AS r JOIN users AS u ON u.pk = r.user WHERE u.id = ?`, id).Scan(&server, &remoteID)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return server, remoteID, err
}
