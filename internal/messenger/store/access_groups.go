package store

// A private channel kept to the people of some user groups, as Slack's
// admin.conversations.restrictAccess: once a group is linked, no one but
// those of a linked group is let in.

import (
	"context"
	"errors"
)

// stepAccessGroups keeps the groups a private channel is kept to. The first
// data model laid a table of that name keyed by company group that nothing
// ever wrote; it gives way to one keyed by the user group the Web API's calls
// name.
const stepAccessGroups = `
DROP TABLE conversation_access_groups;
CREATE TABLE conversation_access_groups (
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	usergroup TEXT NOT NULL REFERENCES usergroups(id) ON DELETE CASCADE,
	PRIMARY KEY (conversation, usergroup)
) STRICT, WITHOUT ROWID;
CREATE INDEX conversation_access_groups_group ON conversation_access_groups(usergroup);
`

// ErrRestricted is someone let into a channel kept to groups they are in
// none of, or a guest into one kept from guests.
var ErrRestricted = errors.New("messenger store: the channel is kept from the person")

// ErrLinked is a group linked to a channel already.
var ErrLinked = errors.New("messenger store: the group is linked to the channel already")

// restricted says whether a channel is kept to groups a person is in none of.
func (w *Writer) restricted(conversation, user int64) (bool, error) {
	var kept bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM conversation_access_groups WHERE conversation = ?1)
		AND NOT EXISTS (SELECT 1 FROM conversation_access_groups AS g JOIN usergroup_users AS gu ON gu.usergroup = g.usergroup
			WHERE g.conversation = ?1 AND gu.user = ?2)`, conversation, user).Scan(&kept)
	return kept, err
}

// LinkAccessGroup keeps a channel to a group's people too; ErrLinked when it
// is already.
func (w *Writer) LinkAccessGroup(conversation int64, group string) error {
	result, err := w.exec(`INSERT INTO conversation_access_groups (conversation, usergroup) VALUES (?, ?) ON CONFLICT DO NOTHING`, conversation, group)
	if err != nil {
		return err
	}
	if added, _ := result.RowsAffected(); added == 0 {
		return ErrLinked
	}
	return nil
}

// UnlinkAccessGroup lets a group go from those a channel is kept to;
// ErrNotFound when it wasn't.
func (w *Writer) UnlinkAccessGroup(conversation int64, group string) error {
	result, err := w.exec(`DELETE FROM conversation_access_groups WHERE conversation = ? AND usergroup = ?`, conversation, group)
	if err != nil {
		return err
	}
	if gone, _ := result.RowsAffected(); gone == 0 {
		return ErrNotFound
	}
	return nil
}

// AccessGroups are the groups a channel is kept to, by their IDs.
func (store *Store) AccessGroups(ctx context.Context, conversation int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT usergroup FROM conversation_access_groups WHERE conversation = ? ORDER BY usergroup`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		groups = append(groups, id)
	}
	return groups, rows.Err()
}

// MembersOutsideGroups are a channel's people in none of the groups it is
// kept to — or, with a group named, in no other than that one: those who go
// as it is linked first, or let go.
func (store *Store) MembersOutsideGroups(ctx context.Context, conversation int64, but string) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT cm.user FROM conversation_members AS cm
		WHERE cm.conversation = ?1 AND NOT EXISTS (SELECT 1 FROM conversation_access_groups AS g JOIN usergroup_users AS gu ON gu.usergroup = g.usergroup
			WHERE g.conversation = ?1 AND g.usergroup != ?2 AND gu.user = cm.user)
		ORDER BY cm.user`, conversation, but)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []int64{}
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}
