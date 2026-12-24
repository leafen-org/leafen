package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Member is a person of a workspace as its administrators see them: those
// who left too.
type Member struct {
	Person
	JoinedAt, LeftAt, ExpiresAt int64
	// Invite is the invitation someone invited stands for, "" for the rest.
	Invite string
}

// Members are a workspace's, by name.
func (store *Store) Members(ctx context.Context, workspace Workspace) ([]Member, error) {
	people, err := store.People(ctx, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT user, joined_at, ifnull(left_at, 0), ifnull(guest_expires_at, 0),
		ifnull((SELECT id FROM invites WHERE invitee = workspace_members.user AND accepted_at IS NULL AND revoked_at IS NULL ORDER BY created_at DESC LIMIT 1), '')
		FROM workspace_members WHERE workspace = ?`, workspace.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	when := map[int64]Member{}
	for rows.Next() {
		var user int64
		one := Member{}
		if err := rows.Scan(&user, &one.JoinedAt, &one.LeftAt, &one.ExpiresAt, &one.Invite); err != nil {
			return nil, err
		}
		when[user] = one
	}
	members := make([]Member, 0, len(people))
	for _, person := range people {
		one := when[person.PK]
		one.Person = person
		members = append(members, one)
	}
	return members, rows.Err()
}

// SetRole gives a person of a workspace another role, as a guest until a
// time (0 for good).
func (w *Writer) SetRole(workspace Workspace, user int64, role string, expires int64) error {
	var until any
	if expires != 0 {
		until = expires
	}
	if _, err := w.exec(`UPDATE workspace_members SET role = ?, guest_expires_at = ? WHERE workspace = ? AND user = ?`, role, until, workspace.ID, user); err != nil {
		return err
	}
	// In the organization a guest is a member of nothing more; a role in one
	// workspace is that workspace's alone (an organization's owners and
	// admins are those it names — personColumns).
	if role != "multi_channel_guest" && role != "single_channel_guest" {
		return nil
	}
	_, err := w.exec(`UPDATE org_members SET role = 'member' WHERE org = ? AND user = ? AND role != 'primary_owner'`, workspace.Org, user)
	return err
}

// HandWorkspaceOn makes a member a workspace's primary owner in place of
// whoever is (from, 0 for nobody), who is one of its owners from then on. An
// organization's primary owner who has none of its workspaces left hands that
// on with the last one: it is nobody's who looks after nothing of it; and one
// with none has them. ErrNotFound where either isn't what they were any more.
func (w *Writer) HandWorkspaceOn(workspace Workspace, from, to int64) error {
	if from != 0 {
		if err := w.one(`UPDATE workspace_members SET role = 'owner' WHERE workspace = ? AND user = ? AND role = 'primary_owner'`, workspace.ID, from); err != nil {
			return err
		}
	}
	if err := w.one(`UPDATE workspace_members SET role = 'primary_owner', guest_expires_at = NULL
		WHERE workspace = ? AND user = ? AND left_at IS NULL AND role IN ('member', 'admin', 'owner')`, workspace.ID, to); err != nil {
		return err
	}
	err := w.one(`UPDATE org_members SET role = 'owner' WHERE org = ?1 AND user = ?2 AND role = 'primary_owner' AND NOT EXISTS (SELECT 1 FROM workspace_members AS wm
		JOIN workspaces AS w ON w.id = wm.workspace WHERE w.org = ?1 AND w.deleted_at IS NULL AND wm.user = ?2 AND wm.role = 'primary_owner' AND wm.left_at IS NULL)`, workspace.Org, from)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	_, err = w.exec(`UPDATE org_members SET role = 'primary_owner' WHERE org = ?1 AND user = ?2 AND deactivated_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM org_members WHERE org = ?1 AND role = 'primary_owner')`, workspace.Org, to)
	return err
}

// one runs a change that is of one row: ErrNotFound where there was none.
func (w *Writer) one(query string, args ...any) error {
	result, err := w.exec(query, args...)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// EndMember takes a person out of a workspace, or has them back as they
// were, in its channels too (putAside, backIn). What they wrote stays. Someone
// who hasn't come yet goes with their invitation, which would let them in all
// the same (endInvitee).
func (w *Writer) EndMember(workspace string, user int64, at time.Time, back bool) error {
	var left any
	if !back {
		left = at.Unix()
	}
	if _, err := w.exec(`UPDATE workspace_members SET left_at = ? WHERE workspace = ? AND user = ?`, left, workspace, user); err != nil {
		return err
	}
	if back {
		return w.backIn(workspace, user, at)
	}
	if err := w.endInvitee(workspace, user, at); err != nil {
		return err
	}
	if err := w.putAside(workspace, user); err != nil {
		return err
	}
	return w.EndTokensOut(user, at)
}

// KeepOnly leaves a person in the channels named alone: a guest is where
// they were asked to be.
func (w *Writer) KeepOnly(user int64, org string, channels []int64) error {
	kept, err := json.Marshal(channels)
	if err != nil {
		return err
	}
	w.noticeTo(user)
	_, err = w.exec(`DELETE FROM conversation_members WHERE user = ?1 AND conversation IN (SELECT pk FROM conversations WHERE org = ?2 AND kind IN ('public', 'private'))
		AND conversation NOT IN (SELECT value FROM json_each(?3))`, user, org, string(kept))
	return err
}

// TurnedAway says whether a person was taken out of every workspace they
// were in: they don't come in again by themselves.
func (store *Store) TurnedAway(ctx context.Context, user int64) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT 1 FROM workspace_members WHERE user = ?1 AND left_at IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM workspace_members WHERE user = ?1 AND left_at IS NULL) LIMIT 1`, user).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// ExpiredGuests are the guests whose time is over, by their workspace.
func (store *Store) ExpiredGuests(ctx context.Context, at time.Time) (map[int64]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT user, workspace FROM workspace_members WHERE guest_expires_at IS NOT NULL AND guest_expires_at <= ? AND left_at IS NULL`, at.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	guests := map[int64]string{}
	for rows.Next() {
		var user int64
		var workspace string
		if err := rows.Scan(&user, &workspace); err != nil {
			return nil, err
		}
		guests[user] = workspace
	}
	return guests, rows.Err()
}

// AuditAsk is what to find in an organization's record: of some actions,
// by someone, on something, from a time up to another, before a record.
type AuditAsk struct {
	Actions                []string
	Actor, Entity          string
	Oldest, Latest, Before int64
	Limit                  int
}

// AuditedLike are an organization's records that fit, newest first, and the
// number to go on before, 0 at the end.
func (store *Store) AuditedLike(ctx context.Context, org string, ask AuditAsk) ([]Audited, int64, error) {
	actions, err := json.Marshal(append([]string{}, ask.Actions...))
	if err != nil {
		return nil, 0, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id, event_id, action, actor, entity, details, created_at FROM audit_events
		WHERE org = ?1 AND (?2 = '[]' OR action IN (SELECT value FROM json_each(?2))) AND (?3 = '' OR actor ->> '$.user.id' = ?3)
			AND (?4 = '' OR json_extract(entity, '$.' || (entity ->> '$.type') || '.id') = ?4)
			AND (?5 = 0 OR created_at >= ?5) AND (?6 = 0 OR created_at <= ?6) AND (?7 = 0 OR id < ?7)
		ORDER BY id DESC LIMIT ?8`, org, string(actions), ask.Actor, ask.Entity, ask.Oldest, ask.Latest, ask.Before, ask.Limit+1)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list, last := []Audited{}, int64(0)
	for rows.Next() {
		one, id := Audited{}, int64(0)
		if err := rows.Scan(&id, &one.ID, &one.Action, &one.Actor, &one.Entity, &one.Details, &one.At); err != nil {
			return nil, 0, err
		}
		if len(list) == ask.Limit {
			return list, last, rows.Err()
		}
		list, last = append(list, one), id
	}
	return list, 0, rows.Err()
}

// SetWorkspaceSetting keeps one of a workspace's settings.
func (w *Writer) SetWorkspaceSetting(workspace, key, value string) error {
	_, err := w.exec(`INSERT INTO workspace_settings (workspace, key, value) VALUES (?, ?, ?) ON CONFLICT (workspace, key) DO UPDATE SET value = excluded.value`, workspace, key, value)
	return err
}

// SetWorkspaceIcon gives a workspace its picture ("" takes it away).
func (w *Writer) SetWorkspaceIcon(workspace, key string) error {
	_, err := w.exec(`UPDATE workspaces SET icon_key = nullif(?, '') WHERE id = ?`, key, workspace)
	return err
}

// NameWorkspace gives a workspace its name and what it says of itself.
func (w *Writer) NameWorkspace(workspace, name, description string) error {
	_, err := w.exec(`UPDATE workspaces SET name = ?, description = ? WHERE id = ?`, name, description, workspace)
	return err
}

// WorkspaceAbout is what a workspace says of itself.
func (store *Store) WorkspaceAbout(ctx context.Context, workspace string) (string, error) {
	var about string
	err := store.db.QueryRowContext(ctx, `SELECT description FROM workspaces WHERE id = ?`, workspace).Scan(&about)
	return about, err
}

// WorkspaceCreated is when a workspace was made, in Unix seconds.
func (store *Store) WorkspaceCreated(ctx context.Context, workspace string) (int64, error) {
	var at int64
	err := store.db.QueryRowContext(ctx, `SELECT created_at FROM workspaces WHERE id = ?`, workspace).Scan(&at)
	return at, err
}

// Audited is something an administrator's record keeps: who did what, to
// what.
type Audited struct {
	ID, Action             string
	Actor, Entity, Details string
	At                     int64
}

// Audit records something done.
func (w *Writer) Audit(org string, one Audited) error {
	_, err := w.exec(`INSERT INTO audit_events (org, event_id, action, actor, entity, details, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		org, one.ID, one.Action, one.Actor, one.Entity, one.Details, one.At)
	return err
}

// IntegrationLogs are a page of what was recorded of apps put in and taken
// out (actions), an app's alone when app names one, the latest first, and
// how many there are in all.
func (store *Store) IntegrationLogs(ctx context.Context, org string, actions []string, app string, offset, limit int) ([]Audited, int, error) {
	list, _ := json.Marshal(actions)
	which := `org = ?1 AND action IN (SELECT value FROM json_each(?2)) AND (?3 = '' OR json_extract(entity, '$.app.id') = ?3)`
	var total int
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM audit_events WHERE `+which, org, string(list), app).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT event_id, action, actor, entity, details, created_at FROM audit_events WHERE `+which+`
		ORDER BY id DESC LIMIT ?4 OFFSET ?5`, org, string(list), app, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	page := []Audited{}
	for rows.Next() {
		one := Audited{}
		if err := rows.Scan(&one.ID, &one.Action, &one.Actor, &one.Entity, &one.Details, &one.At); err != nil {
			return nil, 0, err
		}
		page = append(page, one)
	}
	return page, total, rows.Err()
}

// Everything is a page of a conversation's messages, replies among them, in
// the order they were written, after a time and before another.
func (store *Store) Everything(ctx context.Context, conversation, after, before int64, limit int) ([]Stored, error) {
	return store.pageOf(ctx, conversation, `m.conversation = ? AND m.ts > ? AND m.ts < ? AND m.deleted_at IS NULL ORDER BY m.ts LIMIT ?`, conversation, after, before, limit)
}

// pageOf are the messages of a conversation a condition finds, whole.
func (store *Store) pageOf(ctx context.Context, conversation int64, where string, args ...any) ([]Stored, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+` FROM messages AS m WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	page := []Stored{}
	for rows.Next() {
		message, err := scanStored(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		page = append(page, message)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return page, store.gather(ctx, conversation, page)
}

// LeaveWorkspace takes a person out of a workspace by their own choice: out
// of its channels no other workspace they stay in has (one the whole
// organization shares stays), their direct messages kept.
func (w *Writer) LeaveWorkspace(workspace string, user int64, at time.Time) error {
	w.noticeTo(user)
	if _, err := w.exec(`DELETE FROM conversation_members WHERE user = ?1 AND conversation IN (`+leftBehind+`)`, user, workspace); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE workspace_members SET left_at = ? WHERE workspace = ? AND user = ?`, at.Unix(), workspace, user)
	return err
}

// GuestExpires is when a person's time as a guest of a workspace ends, 0
// for none.
func (store *Store) GuestExpires(ctx context.Context, workspace string, user int64) (int64, error) {
	var until int64
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(guest_expires_at, 0) FROM workspace_members WHERE workspace = ? AND user = ?`, workspace, user).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return until, err
}
