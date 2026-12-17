package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// RoleIn is a person's role in a workspace, "" when they aren't in it or
// left it.
func (store *Store) RoleIn(ctx context.Context, workspace string, user int64) (string, error) {
	role := ""
	err := store.db.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace = ? AND user = ? AND left_at IS NULL`, workspace, user).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}

// guestRoles are the roles of a workspace's guests, as SQL.
const guestRoles = `('multi_channel_guest', 'single_channel_guest')`

// onlyGuest says that the user a column names is a guest in each workspace
// of an organization they are in — at least one —, as GuestsAmong counts
// one: someone let into some channels, who reads no other.
func onlyGuest(user, org string) string {
	return `(EXISTS (SELECT 1 FROM workspace_members AS gm JOIN workspaces AS gw ON gw.id = gm.workspace AND gw.org = ` + org + `
			WHERE gm.user = ` + user + ` AND gm.left_at IS NULL AND gm.role IN ` + guestRoles + `)
		AND NOT EXISTS (SELECT 1 FROM workspace_members AS fm JOIN workspaces AS fw ON fw.id = fm.workspace AND fw.org = ` + org + `
			WHERE fm.user = ` + user + ` AND fm.left_at IS NULL AND fm.role NOT IN ` + guestRoles + `))`
}

// sees is whether the person a viewer column names sees the one a person
// column names, as Slack's guests see people: the members of the channels
// and direct messages they are in, and themselves. Whoever wrote in one of
// those is seen too — what a guest reads keeps its writers' names, as Slack's
// messages carry them.
func sees(viewer, person string) string {
	return `(` + person + ` = ` + viewer + `
		OR EXISTS (SELECT 1 FROM conversation_members AS mine JOIN conversation_members AS theirs
			ON theirs.conversation = mine.conversation AND theirs.user = ` + person + ` WHERE mine.user = ` + viewer + `)
		OR EXISTS (SELECT 1 FROM conversation_members AS mine JOIN messages AS m
			ON m.user = ` + person + ` AND m.conversation = mine.conversation WHERE mine.user = ` + viewer + `))`
}

// Seen are those of some people a guest sees (sees).
func (store *Store) Seen(ctx context.Context, guest int64, others []int64) (map[int64]bool, error) {
	asked, err := json.Marshal(append([]int64{}, others...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT asked.value FROM json_each(?2) AS asked WHERE `+sees("?1", "asked.value"), guest, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	for rows.Next() {
		var pk int64
		if err := rows.Scan(&pk); err != nil {
			return nil, err
		}
		seen[pk] = true
	}
	return seen, rows.Err()
}

// Unseen are those of some IDs that name a user a guest doesn't see (sees)
// — a person's, a bot's or another server's person's —, or a conversation
// they don't read (readableCheck, as the file is read): a public channel
// they aren't in among them. An ID that names nothing is none of them, nor
// is a conversation deleted: it is no one's to read, and those who were in
// it hear that it went.
func (store *Store) Unseen(ctx context.Context, guest int64, ids []string) (map[string]bool, error) {
	asked, err := json.Marshal(append([]string{}, ids...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT u.id FROM users AS u WHERE u.id IN (SELECT value FROM json_each(?2)) AND NOT `+sees("?1", "u.pk")+`
		UNION ALL SELECT c.id FROM conversations AS c WHERE c.id IN (SELECT value FROM json_each(?2)) AND c.erased_at IS NULL
			AND NOT `+store.readableHere("?1"), guest, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	unseen := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		unseen[id] = true
	}
	return unseen, rows.Err()
}

// GuestsAmong are, by account, the users of those of some accounts who are
// guests wherever they are — no member of any workspace, as GuestsNotSeeing
// counts a guest of one organization.
func (store *Store) GuestsAmong(ctx context.Context, accounts []string) (map[string]int64, error) {
	asked, err := json.Marshal(append([]string{}, accounts...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT u.account_id, u.pk FROM users AS u
		WHERE u.account_id IN (SELECT value FROM json_each(?))
			AND EXISTS (SELECT 1 FROM workspace_members AS wm WHERE wm.user = u.pk AND wm.left_at IS NULL AND wm.role IN `+guestRoles+`)
			AND NOT EXISTS (SELECT 1 FROM workspace_members AS wm WHERE wm.user = u.pk AND wm.left_at IS NULL AND wm.role NOT IN `+guestRoles+`)`, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	guests := map[string]int64{}
	for rows.Next() {
		var account string
		var pk int64
		if err := rows.Scan(&account, &pk); err != nil {
			return nil, err
		}
		guests[account] = pk
	}
	return guests, rows.Err()
}

// GuestsNotSeeing are the accounts of an organization's guests who don't see
// a person (sees): those who are guests in each of its workspaces they are in.
func (store *Store) GuestsNotSeeing(ctx context.Context, org string, person int64) ([]string, error) {
	return store.accounts(ctx, `SELECT DISTINCT u.account_id FROM workspace_members AS wm
		JOIN workspaces AS w ON w.id = wm.workspace AND w.org = ?1 JOIN users AS u ON u.pk = wm.user
		WHERE wm.role IN `+guestRoles+` AND wm.left_at IS NULL AND u.account_id IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM workspace_members AS other JOIN workspaces AS ow ON ow.id = other.workspace AND ow.org = ?1
				WHERE other.user = wm.user AND other.left_at IS NULL AND other.role NOT IN `+guestRoles+`)
			AND NOT `+sees("wm.user", "?2"), org, person)
}

// ChannelMates are those of some people who are in a channel, public or
// private, with a person.
func (store *Store) ChannelMates(ctx context.Context, user int64, others []int64) (map[int64]bool, error) {
	asked, err := json.Marshal(append([]int64{}, others...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT other.user FROM conversation_members AS mine
		JOIN conversations AS c ON c.pk = mine.conversation AND c.kind IN ('public', 'private')
		JOIN conversation_members AS other ON other.conversation = mine.conversation
		WHERE mine.user = ? AND other.user IN (SELECT value FROM json_each(?))`, user, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mates := map[int64]bool{}
	for rows.Next() {
		var pk int64
		if err := rows.Scan(&pk); err != nil {
			return nil, err
		}
		mates[pk] = true
	}
	return mates, rows.Err()
}

// InOtherChannel says whether a person is in a channel, public or private,
// besides one.
func (store *Store) InOtherChannel(ctx context.Context, user, conversation int64) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT 1 FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ? AND cm.conversation != ? AND c.kind IN ('public', 'private') LIMIT 1`, user, conversation).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
