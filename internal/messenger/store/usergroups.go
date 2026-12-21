package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Usergroup is a user group (@design-team), as Slack's: people called on by
// one handle, and the channels its people come into.
type Usergroup struct {
	ID, Org, Handle, Name, Description string
	CreatedBy                          string
	CreatedAt, UpdatedAt, DisabledAt   int64
	// Company is the company's group it is, "" for one made here: its people
	// and its name are the server's, and it has a handle and is on only while
	// it may be called on (idp_groups.go).
	Company string
	// Users are its people's IDs, Channels its channels', each in the order
	// of their IDs.
	Users, Channels []string
}

// companyHidden is true of a company group (g) none of the organization's
// people is in any more: neither its name nor anything else of it is shown,
// but the handle it was called on by, so what was written reads the same.
const companyHidden = `(g.company_group IS NOT NULL AND g.company_shown != 1)`

// Usergroups are an organization's user groups by name, the disabled too
// when asked. A company group is one of them once it was made one to call on.
func (store *Store) Usergroups(ctx context.Context, org string, disabled bool) ([]Usergroup, error) {
	return store.usergroups(ctx, org, disabled, "")
}

// usergroups are an organization's user groups, or the one id names.
func (store *Store) usergroups(ctx context.Context, org string, disabled bool, id string) ([]Usergroup, error) {
	which := `g.org = ?1 AND (?2 OR (g.disabled_at IS NULL AND NOT ` + companyHidden + `)) AND (g.company_group IS NULL OR g.handle != '')`
	if id != "" {
		which = `g.id = ?3 AND g.org = ?1`
	}
	rows, err := store.db.QueryContext(ctx, `SELECT g.id, g.org, g.handle, CASE WHEN NOT `+companyHidden+` THEN g.name WHEN g.handle = '' THEN '' ELSE '@' || g.handle END,
			g.description, ifnull(c.id, ''), g.created_at, g.updated_at,
			CASE WHEN `+companyHidden+` THEN ifnull(g.disabled_at, g.updated_at) ELSE ifnull(g.disabled_at, 0) END, ifnull(g.company_group, ''),
			(SELECT json_group_array(id) FROM (SELECT u.id FROM usergroup_users AS gu JOIN users AS u ON u.pk = gu.user
				WHERE gu.usergroup = g.id AND u.deactivated_at IS NULL ORDER BY u.id)),
			(SELECT json_group_array(id) FROM (SELECT v.id FROM usergroup_channels AS gc JOIN conversations AS v ON v.pk = gc.conversation
				WHERE gc.usergroup = g.id ORDER BY v.id))
		FROM usergroups AS g LEFT JOIN users AS c ON c.pk = g.created_by
		WHERE `+which+` ORDER BY g.name, g.id`, org, disabled, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []Usergroup{}
	for rows.Next() {
		one := Usergroup{}
		var users, channels string
		if err := rows.Scan(&one.ID, &one.Org, &one.Handle, &one.Name, &one.Description, &one.CreatedBy, &one.CreatedAt, &one.UpdatedAt,
			&one.DisabledAt, &one.Company, &users, &channels); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(users), &one.Users), json.Unmarshal([]byte(channels), &one.Channels)); err != nil {
			return nil, err
		}
		groups = append(groups, one)
	}
	return groups, rows.Err()
}

// Usergroup is one of an organization's user groups, disabled or not: that
// one read, not the others.
func (store *Store) Usergroup(ctx context.Context, org, id string) (Usergroup, error) {
	if id == "" {
		return Usergroup{}, ErrNotFound
	}
	groups, err := store.usergroups(ctx, org, true, id)
	if err != nil {
		return Usergroup{}, err
	}
	if len(groups) == 0 {
		return Usergroup{}, ErrNotFound
	}
	return groups[0], nil
}

// ErrHandleTaken is a handle another enabled group already goes by.
var ErrHandleTaken = errors.New("store: handle taken")

// KeepUsergroup makes a user group, or changes one by its ID: its name,
// handle and description.
func (w *Writer) KeepUsergroup(group Usergroup, by int64, workspace string, at time.Time) error {
	var other string
	err := w.row(`SELECT id FROM usergroups WHERE org = ? AND handle = ? AND handle != '' AND disabled_at IS NULL AND id != ?`,
		group.Org, group.Handle, group.ID).Scan(&other)
	if err == nil {
		return ErrHandleTaken
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := w.exec(`INSERT INTO usergroups (id, org, handle, name, description, created_by, created_at, updated_at)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?7)
		ON CONFLICT (id) DO UPDATE SET handle = excluded.handle, name = excluded.name, description = excluded.description, updated_at = excluded.updated_at`,
		group.ID, group.Org, group.Handle, group.Name, group.Description, by, seconds(at)); err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO usergroup_workspaces (usergroup, workspace) VALUES (?, ?) ON CONFLICT DO NOTHING`, group.ID, workspace)
	return err
}

// EnableUsergroup turns a user group on again, or off; a handle taken since
// keeps it off.
func (w *Writer) EnableUsergroup(group Usergroup, on bool, at time.Time) error {
	if !on {
		_, err := w.exec(`UPDATE usergroups SET disabled_at = ?1, updated_at = ?1 WHERE id = ?2 AND disabled_at IS NULL`, seconds(at), group.ID)
		return err
	}
	var other string
	err := w.row(`SELECT id FROM usergroups WHERE org = ? AND handle = ? AND disabled_at IS NULL AND id != ?`, group.Org, group.Handle, group.ID).Scan(&other)
	if err == nil {
		return ErrHandleTaken
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = w.exec(`UPDATE usergroups SET disabled_at = NULL, updated_at = ? WHERE id = ?`, seconds(at), group.ID)
	return err
}

// SetUsergroupUsers makes the given users (their numbers) a group's people.
func (w *Writer) SetUsergroupUsers(id string, users []int64, at time.Time) error {
	named, err := json.Marshal(users)
	if err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM usergroup_users WHERE usergroup = ? AND user NOT IN (SELECT value FROM json_each(?))`, id, string(named)); err != nil {
		return err
	}
	if _, err := w.exec(`INSERT INTO usergroup_users (usergroup, user, added_at) SELECT ?, value, ? FROM json_each(?) WHERE true
		ON CONFLICT DO NOTHING`, id, seconds(at), string(named)); err != nil {
		return err
	}
	_, err = w.exec(`UPDATE usergroups SET updated_at = ? WHERE id = ?`, seconds(at), id)
	return err
}

// AddUsergroupUsers puts people in a group beside those in it.
func (w *Writer) AddUsergroupUsers(id string, users []int64, at time.Time) error {
	named, err := json.Marshal(append([]int64{}, users...))
	if err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO usergroup_users (usergroup, user, added_at) SELECT ?, value, ? FROM json_each(?) WHERE true
		ON CONFLICT DO NOTHING`, id, seconds(at), string(named))
	return w.touchedUsergroup(id, at, err)
}

// DropUsergroupUsers takes people, by their IDs, out of a group; the others
// stay.
func (w *Writer) DropUsergroupUsers(id string, users []string, at time.Time) error {
	named, err := json.Marshal(append([]string{}, users...))
	if err != nil {
		return err
	}
	_, err = w.exec(`DELETE FROM usergroup_users WHERE usergroup = ? AND user IN (SELECT pk FROM users WHERE id IN (SELECT value FROM json_each(?)))`, id, string(named))
	return w.touchedUsergroup(id, at, err)
}

func (w *Writer) touchedUsergroup(id string, at time.Time, err error) error {
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE usergroups SET updated_at = ? WHERE id = ?`, seconds(at), id)
	return err
}

// SetUsergroupChannels makes the given conversations (their numbers) a
// group's channels.
func (w *Writer) SetUsergroupChannels(id string, channels []int64) error {
	named, err := json.Marshal(channels)
	if err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM usergroup_channels WHERE usergroup = ? AND conversation NOT IN (SELECT value FROM json_each(?))`, id, string(named)); err != nil {
		return err
	}
	if _, err = w.exec(`INSERT INTO usergroup_channels (usergroup, conversation) SELECT ?, value FROM json_each(?) WHERE true ON CONFLICT DO NOTHING`, id, string(named)); err != nil {
		return err
	}
	// A company group's people were put in a channel it is no longer
	// connected to once; connected again, they come into it again.
	_, err = w.exec(`DELETE FROM idp_group_placed WHERE usergroup = ?1 AND place NOT IN (SELECT workspace FROM idp_group_workspaces WHERE usergroup = ?1)
		AND place NOT IN (SELECT v.id FROM usergroup_channels AS gc JOIN conversations AS v ON v.pk = gc.conversation WHERE gc.usergroup = ?1)`, id)
	return err
}

// groupMarks are how a message's text calls on the groups a person is in
// ("<!subteam^S…"), as a JSON list.
func (store *Store) groupMarks(ctx context.Context, user int64) (string, error) {
	var marks string
	err := store.db.QueryRowContext(ctx, `SELECT json_group_array('<!subteam^' || g.id) FROM usergroup_users AS gu
		JOIN usergroups AS g ON g.id = gu.usergroup WHERE gu.user = ? AND g.disabled_at IS NULL`, user).Scan(&marks)
	return marks, err
}

// usergroupPeople are the people of the enabled groups a message's text
// calls on.
func (w *Writer) usergroupPeople(text string) ([]int64, error) {
	ids := []string{}
	for _, found := range groupMention.FindAllStringSubmatch(text, -1) {
		ids = append(ids, found[1])
	}
	if len(ids) == 0 {
		return nil, nil
	}
	named, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	stmt, err := w.prepare(`SELECT DISTINCT gu.user FROM usergroup_users AS gu JOIN usergroups AS g ON g.id = gu.usergroup
		WHERE g.disabled_at IS NULL AND g.id IN (SELECT value FROM json_each(?))`)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(w.ctx, string(named))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var people []int64
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		people = append(people, user)
	}
	return people, rows.Err()
}

// GroupHandles are the handles of user groups by their IDs, for a message's
// words said plainly.
func (store *Store) GroupHandles(ctx context.Context, org string, ids []string) (map[string]string, error) {
	handles := map[string]string{}
	if len(ids) == 0 {
		return handles, nil
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id, handle FROM usergroups WHERE org = ? AND id IN (?`+strings.Repeat(", ?", len(ids)-1)+`)`,
		append([]any{org}, anyOf(ids)...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, handle string
		if err := rows.Scan(&id, &handle); err != nil {
			return nil, err
		}
		handles[id] = handle
	}
	return handles, rows.Err()
}

func anyOf(ids []string) []any {
	list := make([]any, len(ids))
	for i, id := range ids {
		list[i] = id
	}
	return list
}

// UsergroupWorkspaces are the workspaces a user group made here is of.
func (store *Store) UsergroupWorkspaces(ctx context.Context, id string) ([]string, error) {
	return store.accounts(ctx, `SELECT workspace FROM usergroup_workspaces WHERE usergroup = ? ORDER BY workspace`, id)
}

// GroupOutOfWorkspaces makes a group one of some workspaces no longer.
func (w *Writer) GroupOutOfWorkspaces(group string, workspaces []string) error {
	for _, workspace := range workspaces {
		if _, err := w.exec(`DELETE FROM usergroup_workspaces WHERE usergroup = ? AND workspace = ?`, group, workspace); err != nil {
			return err
		}
	}
	return nil
}

// GroupInWorkspaces makes a user group one of some workspaces too.
func (w *Writer) GroupInWorkspaces(group string, workspaces []string) error {
	for _, workspace := range workspaces {
		if _, err := w.exec(`INSERT INTO usergroup_workspaces (usergroup, workspace) VALUES (?, ?) ON CONFLICT DO NOTHING`, group, workspace); err != nil {
			return err
		}
	}
	return nil
}
