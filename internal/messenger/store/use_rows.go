package store

import (
	"context"
	"encoding/json"
)

// The days' use read line by line, for the analytics to put together
// themselves (use_days.go of the messenger): a big organization's month is
// millions of lines, which a query sorting them by person took a minute over.

// UsePlace is where a conversation is, as its use counts: its kind, whether
// the whole organization has it, and the workspaces it is in.
type UsePlace struct {
	Kind       string
	OrgWide    bool
	Workspaces []string
}

// UsePlaces are an organization's conversations by number.
func (store *Store) UsePlaces(ctx context.Context, org string) (map[int64]UsePlace, error) {
	found := map[int64]UsePlace{}
	rows, err := store.db.QueryContext(ctx, `SELECT pk, kind, org_wide FROM conversations WHERE org = ?`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pk int64
		one := UsePlace{}
		if err := rows.Scan(&pk, &one.Kind, &one.OrgWide); err != nil {
			return nil, err
		}
		found[pk] = one
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	in, err := store.db.QueryContext(ctx, `SELECT cw.conversation, cw.workspace FROM workspaces AS w
		JOIN conversation_workspaces AS cw ON cw.workspace = w.id WHERE w.org = ?`, org)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	for in.Next() {
		var pk int64
		var workspace string
		if err := in.Scan(&pk, &workspace); err != nil {
			return nil, err
		}
		if one, ok := found[pk]; ok {
			one.Workspaces = append(one.Workspaces, workspace)
			found[pk] = one
		}
	}
	return found, in.Err()
}

// UseRow is what a person did in a conversation (0 for none) on a day.
type UseRow struct {
	Conversation, User     int64
	Posted, Reacted, Files int
	Viewed                 bool
}

// EachUse hands over a day's lines, by conversation and then by person.
func (store *Store) EachUse(ctx context.Context, day int64, each func(UseRow)) error {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, user, posted, reacted, files, viewed FROM daily_use
		WHERE day = ? ORDER BY conversation, user`, day)
	if err != nil {
		return err
	}
	defer rows.Close()
	one := UseRow{}
	for rows.Next() {
		if err := rows.Scan(&one.Conversation, &one.User, &one.Posted, &one.Reacted, &one.Files, &one.Viewed); err != nil {
			return err
		}
		each(one)
	}
	return rows.Err()
}

// OrgPerson is a person of an organization and their place in each of its
// workspaces, by the workspace's ID; those they left aren't there.
type OrgPerson struct {
	PK                                          int64
	ID, AccountID, RealName, DisplayName, Email string
	// Role is theirs in the organization.
	Role             string
	JoinedAt, LeftAt int64
	Roles            map[string]string
}

// OrgPeople are an organization's people — never bots, nor names an import
// brought — by their number, those deactivated too.
func (store *Store) OrgPeople(ctx context.Context, org string) (map[int64]*OrgPerson, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.pk, u.id, ifnull(u.account_id, ''), coalesce(nullif(p.real_name, ''), u.tomb_name, ''), ifnull(p.display_name, ''),
		ifnull(p.email, ''), om.role, om.joined_at, coalesce(om.deactivated_at, u.deactivated_at, 0)
		FROM org_members AS om JOIN users AS u ON u.pk = om.user LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = om.org
		WHERE om.org = ? AND u.kind = 'person'`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]*OrgPerson{}
	for rows.Next() {
		one := &OrgPerson{Roles: map[string]string{}}
		if err := rows.Scan(&one.PK, &one.ID, &one.AccountID, &one.RealName, &one.DisplayName, &one.Email, &one.Role, &one.JoinedAt, &one.LeftAt); err != nil {
			return nil, err
		}
		found[one.PK] = one
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	in, err := store.db.QueryContext(ctx, `SELECT wm.workspace, wm.user, wm.role FROM workspaces AS w JOIN workspace_members AS wm ON wm.workspace = w.id
		WHERE w.org = ? AND w.deleted_at IS NULL AND wm.left_at IS NULL`, org)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	for in.Next() {
		var workspace, role string
		var user int64
		if err := in.Scan(&workspace, &user, &role); err != nil {
			return nil, err
		}
		if one := found[user]; one != nil {
			one.Roles[workspace] = role
		}
	}
	return found, in.Err()
}

// EverIn are the workspaces of an organization each person was ever a member
// of, by their number: whose their direct messages' use counts as.
func (store *Store) EverIn(ctx context.Context, org string) (map[int64][]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT wm.user, wm.workspace FROM workspaces AS w JOIN workspace_members AS wm ON wm.workspace = w.id WHERE w.org = ?`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64][]string{}
	for rows.Next() {
		var user int64
		var workspace string
		if err := rows.Scan(&user, &workspace); err != nil {
			return nil, err
		}
		found[user] = append(found[user], workspace)
	}
	return found, rows.Err()
}

// ClientUse is when a person was last here over some days, and on how many
// of them from each kind of device.
type ClientUse struct {
	DesktopDays, AndroidDays, IOSDays             int
	LastActive, LastDesktop, LastAndroid, LastIOS int64
}

// ClientsUse is each person's ClientUse from one day to another, both
// counted.
func (store *Store) ClientsUse(ctx context.Context, from, to int64) (map[int64]ClientUse, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT user, max(last_at),
		sum(clients & 1 != 0), sum(clients & 2 != 0), sum(clients & 4 != 0),
		ifnull(max(CASE WHEN clients & 1 != 0 THEN last_at END), 0), ifnull(max(CASE WHEN clients & 2 != 0 THEN last_at END), 0),
		ifnull(max(CASE WHEN clients & 4 != 0 THEN last_at END), 0)
		FROM daily_clients WHERE day BETWEEN ? AND ? GROUP BY user`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]ClientUse{}
	for rows.Next() {
		var user int64
		one := ClientUse{}
		if err := rows.Scan(&user, &one.LastActive, &one.DesktopDays, &one.AndroidDays, &one.IOSDays, &one.LastDesktop, &one.LastAndroid, &one.LastIOS); err != nil {
			return nil, err
		}
		found[user] = one
	}
	return found, rows.Err()
}

// MessagesWritten are how many messages were written in each of the
// conversations between two times (the first counted, the last not): by
// people, by apps, and the lines the messenger writes itself — but none an
// import brought over, which were written elsewhere.
func (store *Store) MessagesWritten(ctx context.Context, conversations []int64, from, to int64) (map[int64]int, error) {
	asked, err := json.Marshal(conversations)
	if err != nil {
		return nil, err
	}
	found := map[int64]int{}
	count := func(query string, sign int, args ...any) error {
		rows, err := store.db.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var conversation int64
			var messages int
			if err := rows.Scan(&conversation, &messages); err != nil {
				return err
			}
			found[conversation] += sign * messages
		}
		return rows.Err()
	}
	if err := count(`SELECT c.value, (SELECT count(*) FROM messages WHERE conversation = c.value AND ts >= ? AND ts < ?) FROM json_each(?) AS c`,
		1, from, to, string(asked)); err != nil {
		return nil, err
	}
	return found, count(`SELECT m.conversation, count(*) FROM import_jobs AS j JOIN messages AS m ON m.import_job = j.id
		WHERE m.ts >= ? AND m.ts < ? AND m.conversation IN (SELECT value FROM json_each(?)) GROUP BY m.conversation`, -1, from, to, string(asked))
}
