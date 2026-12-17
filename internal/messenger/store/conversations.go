package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
)

// Channel is a conversation as one person sees it.
type Channel struct {
	PK        int64
	ID        string
	Kind      string
	Org       string
	Name      string
	Topic     string
	Purpose   string
	CreatedAt int64
	Creator   string
	General   bool
	Archived  bool
	Members   int
	IsMember  bool
	LastRead  int64
	Latest    int64
	// Others are a direct message's or group direct message's other people
	// (none for a note to oneself, nor read for a channel).
	Others []int64
	// Starred says the person reading it starred it (their sidebar's starred section).
	Starred bool
	// GroupName is a group direct message's name, when its people gave it one.
	GroupName string
	// TemporaryUntil is when the reader, joined for a while, leaves it (unix seconds; 0 for a member for good).
	TemporaryUntil int64
	// Closed says the reader put a direct message away from their list, and
	// nothing has been said in it since.
	Closed bool
	// Workspaces are the workspaces a channel is placed in, the oldest
	// first (none for a direct message); OrgWide says the whole
	// organization shares it, its every workspace without being listed.
	Workspaces []string
	OrgWide    bool
	// Agent says it is an agent's code channel.
	Agent bool
	// ExtShared says it is shared with another server's organization: kept
	// here and shared, or a copy of one kept there (Slack's is_ext_shared);
	// Copy says it is such a copy, Frozen one archived as its sharing ended
	// (copyFrozen).
	ExtShared, Copy, Frozen bool
	ChannelSettings
}

const channelColumns = `c.pk, c.id, c.kind, c.org, ifnull(c.name, ''), c.topic, c.purpose, c.created_at,
	ifnull((SELECT id FROM users WHERE pk = c.created_by), ''), c.is_general, c.archived_at IS NOT NULL,
	(SELECT count(*) FROM conversation_members WHERE conversation = c.pk),
	mine.user IS NOT NULL, ifnull(mine.last_read, 0), ifnull(c.latest_ts, 0),
	CASE WHEN c.kind IN ('im', 'mpim')
		THEN ifnull((SELECT group_concat(user) FROM conversation_members WHERE conversation = c.pk AND user != ?), '') ELSE '' END,
	` + starredColumn + `, c.group_name, ifnull(mine.leave_at, 0), ifnull(mine.closed_ts, 0) > 0 AND ifnull(c.latest_ts, 0) <= mine.closed_ts,
	ifnull((SELECT group_concat(printf('%020d%020d', w.created_at, w.rowid) || w.id) FROM conversation_workspaces AS cw
		JOIN workspaces AS w ON w.id = cw.workspace WHERE cw.conversation = c.pk), ''), c.org_wide,
	EXISTS (SELECT 1 FROM agent_channels WHERE conversation = c.pk),
	c.host_server IS NOT NULL OR EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND status = 'approved' AND direction = 'outgoing'),
	c.host_server IS NOT NULL, ` + copyFrozen + `, ` + channelSettingsColumns

func scanChannel(scan func(...any) error) (Channel, error) {
	channel := Channel{}
	var others, places string
	err := scan(append([]any{&channel.PK, &channel.ID, &channel.Kind, &channel.Org, &channel.Name, &channel.Topic, &channel.Purpose,
		&channel.CreatedAt, &channel.Creator, &channel.General, &channel.Archived, &channel.Members, &channel.IsMember,
		&channel.LastRead, &channel.Latest, &others, &channel.Starred, &channel.GroupName, &channel.TemporaryUntil, &channel.Closed,
		&places, &channel.OrgWide, &channel.Agent, &channel.ExtShared, &channel.Copy, &channel.Frozen}, channel.ChannelSettings.targets()...)...)
	if err == nil {
		err = channel.ChannelSettings.read()
	}
	// Each workspace comes led by its making's time and row, so they sort
	// oldest first without the query sorting them.
	if err == nil && places != "" {
		led := strings.Split(places, ",")
		slices.Sort(led)
		for _, one := range led {
			channel.Workspaces = append(channel.Workspaces, one[40:])
		}
	}
	if err == nil && others != "" {
		for _, part := range strings.Split(others, ",") {
			var pk int64
			for _, digit := range part {
				pk = pk*10 + int64(digit-'0')
			}
			channel.Others = append(channel.Others, pk)
		}
	}
	return channel, err
}

// Conversations are what a person sees in a workspace: its public channels,
// joined or not, and the private channels and direct messages they are in.
func (store *Store) Conversations(ctx context.Context, viewer int64, workspace Workspace) ([]Channel, error) {
	return store.ConversationsIn(ctx, viewer, workspace.Org, []string{workspace.ID})
}

// ConversationsIn are what a person sees in some workspaces of an
// organization at once, as Slack's screens show an organization: the
// public channels of any of them, those the whole organization shares
// too, and the private channels and direct messages they are in.
func (store *Store) ConversationsIn(ctx context.Context, viewer int64, org string, workspaces []string) ([]Channel, error) {
	ids, err := json.Marshal(workspaces)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+channelColumns+`
		FROM conversations AS c
		LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
		WHERE c.org = ?2 AND (
			(c.kind = 'public' AND (c.org_wide = 1 OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw
				WHERE cw.conversation = c.pk AND cw.workspace IN (SELECT value FROM json_each(?3)))))
			OR mine.user IS NOT NULL)
		AND c.pk IN (`+store.readableSetHere("?1")+`)
		ORDER BY c.kind, lower(ifnull(c.name, '')), c.pk`, viewer, org, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	channels := []Channel{}
	for rows.Next() {
		channel, err := scanChannel(rows.Scan)
		if err != nil {
			return nil, err
		}
		channels = append(channels, channel)
	}
	return channels, rows.Err()
}

// DMCursor is where a page of direct messages starts: after the one whose
// newest message is at Latest (0 for none yet), ties by number; the zero
// cursor starts at the newest.
type DMCursor struct{ Latest, Conversation int64 }

// DirectMessages are a page of a person's direct and group direct messages,
// the one with the newest message first, those with none last, and where the
// next page starts, the zero cursor after the last.
func (store *Store) DirectMessages(ctx context.Context, viewer int64, workspace Workspace, after DMCursor, limit int) ([]Channel, DMCursor, error) {
	if after == (DMCursor{}) {
		after.Latest = math.MaxInt64
	}
	rows, err := store.db.QueryContext(ctx, directMessagesQuery, viewer, workspace.Org, after.Latest, after.Conversation, limit+1)
	if err != nil {
		return nil, DMCursor{}, err
	}
	defer rows.Close()
	channels := []Channel{}
	for rows.Next() {
		channel, err := scanChannel(rows.Scan)
		if err != nil {
			return nil, DMCursor{}, err
		}
		channels = append(channels, channel)
	}
	if err := rows.Err(); err != nil || len(channels) <= limit {
		return channels, DMCursor{}, err
	}
	last := channels[limit-1]
	return channels[:limit], DMCursor{Latest: last.Latest, Conversation: last.PK}, nil
}

// directMessagesQuery picks the page from the person's own conversations
// first and reads the rest of only those.
const directMessagesQuery = `SELECT ` + channelColumns + `
	FROM (SELECT c.pk, ifnull(c.latest_ts, 0) AS newest FROM conversation_members AS cm CROSS JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ?1 AND c.org = ?2 AND c.kind IN ('im', 'mpim') AND (ifnull(c.latest_ts, 0), c.pk) < (?3, ?4)
		ORDER BY newest DESC, c.pk DESC LIMIT ?5) AS page
	JOIN conversations AS c ON c.pk = page.pk
	JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
	ORDER BY page.newest DESC, page.pk DESC`

// readableSet is the one rule of which conversations a person reads, a
// query of their numbers with the person's number at viewer: those they are
// in; a public channel of a workspace they are in as more than a guest; a
// public channel the whole organization shares, for its members but those
// who are only its guests (onlyGuest) — as Slack's guests, they read the
// channels they were let into alone —; and for an app's bot, the public
// channels of where the app is installed, those the whole organization
// shares among them. Listing and searching keep to it,
// and finding one conversation keeps to the same rule said of that one
// (readableCheck), so no way reaches a conversation another doesn't. A call
// confined to one workspace (Within) keeps to it there (readableSetHere).
func readableSet(viewer string) string {
	return `SELECT conversation FROM conversation_members WHERE user = ` + viewer + `
		UNION SELECT cw.conversation FROM workspace_members AS wm
			JOIN conversation_workspaces AS cw ON cw.workspace = wm.workspace
			JOIN conversations AS c ON c.pk = cw.conversation AND c.kind = 'public'
		WHERE wm.user = ` + viewer + ` AND wm.left_at IS NULL AND wm.role IN ('primary_owner', 'owner', 'admin', 'member')
		UNION SELECT c.pk FROM org_members AS om
			JOIN conversations AS c ON c.org = om.org AND c.org_wide = 1 AND c.kind = 'public'
		WHERE om.user = ` + viewer + ` AND om.deactivated_at IS NULL AND NOT ` + onlyGuest("om.user", "om.org") + `
		UNION SELECT c.pk FROM app_installations AS ai
			JOIN conversations AS c ON c.org = ai.org AND c.kind = 'public'
		WHERE ai.bot_user = ` + viewer + ` AND ai.uninstalled_at IS NULL AND (ai.workspace IS NULL OR c.org_wide = 1
			OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace = ai.workspace))`
}

// readableCheck is readableSet's rule said of one conversation (its row at
// c): whether the person at viewer reads it, each of the ways a
// look-up by key, so finding a conversation costs the same however many
// there are.
func readableCheck(viewer string) string {
	return `(EXISTS (SELECT 1 FROM conversation_members WHERE conversation = c.pk AND user = ` + viewer + `)
		OR (c.kind = 'public' AND EXISTS (SELECT 1 FROM conversation_workspaces AS cw
			JOIN workspace_members AS wm ON wm.workspace = cw.workspace AND wm.user = ` + viewer + `
			WHERE cw.conversation = c.pk AND wm.left_at IS NULL AND wm.role IN ('primary_owner', 'owner', 'admin', 'member')))
		OR (c.kind = 'public' AND c.org_wide = 1 AND EXISTS (SELECT 1 FROM org_members AS om
			WHERE om.org = c.org AND om.user = ` + viewer + ` AND om.deactivated_at IS NULL AND NOT ` + onlyGuest("om.user", "om.org") + `))
		OR (c.kind = 'public' AND EXISTS (SELECT 1 FROM app_installations AS ai
			WHERE ai.bot_user = ` + viewer + ` AND ai.org = c.org AND ai.uninstalled_at IS NULL AND (ai.workspace IS NULL OR c.org_wide = 1
				OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace = ai.workspace)))))`
}

// conversationByIDQuery finds one conversation as the person at ?1 sees it.
const conversationByIDQuery = `SELECT ` + channelColumns + `
		FROM conversations AS c
		LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
		WHERE c.id = ?2 AND c.org = ?3 AND `

// ConversationByID is a conversation as a person sees it — ErrNotFound when
// there is none or it is not theirs to read (readableCheck).
func (store *Store) ConversationByID(ctx context.Context, viewer int64, workspace Workspace, id string) (Channel, error) {
	channel, err := scanChannel(store.db.QueryRowContext(ctx, conversationByIDQuery+store.readableHere("?1"), viewer, id, workspace.Org).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return channel, ErrNotFound
	}
	return channel, err
}

// ChannelNamed is an organization's channel of a name, ErrNotFound when none.
// A name is a workspace's (two may each have a #general), so given some
// workspaces it is the one in the first of them that has it — one shared
// with the whole organization, or placed nowhere, is in each — and none of
// another workspace.
func (store *Store) ChannelNamed(ctx context.Context, org, name string, workspaces ...string) (int64, error) {
	var pk int64
	ids, err := json.Marshal(append([]string{}, workspaces...))
	if err != nil {
		return 0, err
	}
	err = store.db.QueryRowContext(ctx, `SELECT c.pk FROM conversations AS c WHERE c.org = ?1 AND c.name = ?2
		AND (?3 = '[]' OR c.org_wide = 1 OR NOT EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk)
			OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace IN (SELECT value FROM json_each(?3))))
		ORDER BY ifnull((SELECT min(j.key) FROM conversation_workspaces AS cw JOIN json_each(?3) AS j ON j.value = cw.workspace
			WHERE cw.conversation = c.pk), 0), c.pk LIMIT 1`, org, name, string(ids)).Scan(&pk)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return pk, err
}

// NameTakenIn says whether a channel of a name is already in any of some
// workspaces — one the organization shares is in all of them — leaving out
// one channel (its own number when it is renamed or moved; 0 for none). A
// name is a workspace's, as Slack's: two workspaces of one organization may
// each have a #general.
func (store *Store) NameTakenIn(ctx context.Context, org, name string, workspaces []string, except int64) (bool, error) {
	ids, err := json.Marshal(workspaces)
	if err != nil {
		return false, err
	}
	var found int
	err = store.db.QueryRowContext(ctx, `SELECT 1 FROM conversations AS c WHERE c.org = ?1 AND c.name = ?2 AND c.pk != ?4
		AND (c.org_wide = 1 OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw
			WHERE cw.conversation = c.pk AND cw.workspace IN (SELECT value FROM json_each(?3)))) LIMIT 1`,
		org, name, string(ids), except).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// DirectMessage is the direct message between two people of an
// organization (the same person twice for a note to oneself), ErrNotFound
// when they have none yet.
func (store *Store) DirectMessage(ctx context.Context, org string, a, b int64) (string, error) {
	low, high := min(a, b), max(a, b)
	var id string
	err := store.db.QueryRowContext(ctx, `SELECT c.id FROM dm_pairs AS d JOIN conversations AS c ON c.pk = d.conversation
		WHERE d.org = ? AND d.low = ? AND d.high = ?`, org, low, high).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// MemberIDs are a conversation's members' Slack-shaped IDs.
func (store *Store) MemberIDs(ctx context.Context, conversation int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id FROM conversation_members AS cm JOIN users AS u ON u.pk = cm.user
		WHERE cm.conversation = ? ORDER BY cm.joined_at, u.pk`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		members = append(members, id)
	}
	return members, rows.Err()
}

// MemberPeople are a conversation's people with an account on the server,
// active, as their user IDs and accounts, in the order they joined.
func (store *Store) MemberPeople(ctx context.Context, conversation int64) (users, accounts []string, err error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id, u.account_id FROM conversation_members AS cm JOIN users AS u ON u.pk = cm.user
		WHERE cm.conversation = ? AND u.kind = 'person' AND u.account_id IS NOT NULL AND u.deactivated_at IS NULL ORDER BY cm.joined_at, u.pk`, conversation)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var user, account string
		if err := rows.Scan(&user, &account); err != nil {
			return nil, nil, err
		}
		users, accounts = append(users, user), append(accounts, account)
	}
	return users, accounts, rows.Err()
}

// MemberAccounts are the accounts of a conversation's people, whom its live
// events go to.
func (store *Store) MemberAccounts(ctx context.Context, conversation int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.account_id FROM conversation_members AS cm JOIN users AS u ON u.pk = cm.user
		WHERE cm.conversation = ? AND u.account_id IS NOT NULL`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		accounts = append(accounts, id)
	}
	return accounts, rows.Err()
}

// PlacesAccounts are the accounts of the people in any of some workspaces
// (each once) — who sees a channel placed in them come or change.
func (store *Store) PlacesAccounts(ctx context.Context, workspaces []string) ([]string, error) {
	ids, err := json.Marshal(workspaces)
	if err != nil {
		return nil, err
	}
	return store.accounts(ctx, `SELECT DISTINCT u.account_id FROM workspace_members AS wm JOIN users AS u ON u.pk = wm.user
		WHERE wm.workspace IN (SELECT value FROM json_each(?)) AND wm.left_at IS NULL AND u.account_id IS NOT NULL`, string(ids))
}

// OrgAccounts are the accounts of an organization's people — who sees what
// is the organization's (its people, emoji, groups) change.
func (store *Store) OrgAccounts(ctx context.Context, org string) ([]string, error) {
	return store.accounts(ctx, `SELECT u.account_id FROM org_members AS om JOIN users AS u ON u.pk = om.user
		WHERE om.org = ? AND om.deactivated_at IS NULL AND u.account_id IS NOT NULL`, org)
}

func (store *Store) accounts(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		accounts = append(accounts, id)
	}
	return accounts, rows.Err()
}

// WorkspaceAccounts are the accounts of a workspace's members now, whom a
// new public channel's event goes to.
func (store *Store) WorkspaceAccounts(ctx context.Context, workspace string) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.account_id FROM workspace_members AS wm JOIN users AS u ON u.pk = wm.user
		WHERE wm.workspace = ? AND wm.left_at IS NULL AND u.account_id IS NOT NULL`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		accounts = append(accounts, id)
	}
	return accounts, rows.Err()
}

// Message is one message of a conversation by its time, ErrNotFound when it
// has none then.
func (store *Store) Message(ctx context.Context, conversation, ts int64) (Stored, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+` FROM messages AS m
		WHERE m.conversation = ? AND m.ts = ?`, conversation, ts)
	if err != nil {
		return Stored{}, err
	}
	page, err := collect(rows)
	if err != nil {
		return Stored{}, err
	}
	if len(page) == 0 {
		return Stored{}, ErrNotFound
	}
	if err := store.gather(ctx, conversation, page); err != nil {
		return Stored{}, err
	}
	return page[0], nil
}

// JoinGeneral makes a user a member of a workspace's general channel and
// its other default channels (MakeDefault), as a new member of the
// workspace is.
func (w *Writer) JoinGeneral(workspace string, user int64, at time.Time) ([]int64, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT c.pk FROM conversations AS c
		JOIN conversation_workspaces AS cw ON cw.conversation = c.pk
		WHERE cw.workspace = ? AND c.archived_at IS NULL
			AND (c.is_general = 1 OR json_extract(c.prefs, '$.default_for_new') = 1)`, workspace)
	if err != nil {
		return nil, err
	}
	var general []int64
	for rows.Next() {
		var pk int64
		if err := rows.Scan(&pk); err != nil {
			rows.Close()
			return nil, err
		}
		general = append(general, pk)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, pk := range general {
		if err := w.Join(pk, user, at); err != nil {
			return nil, err
		}
	}
	return general, nil
}

// IsMember says whether a user is in a conversation.
func (w *Writer) IsMember(conversation, user int64) (bool, error) {
	var found int
	err := w.row(`SELECT 1 FROM conversation_members WHERE conversation = ? AND user = ?`, conversation, user).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// ChannelByPK is a conversation by its number, as a person sees it.
func (store *Store) ChannelByPK(ctx context.Context, viewer int64, pk int64) (Channel, error) {
	channel, err := scanChannel(store.db.QueryRowContext(ctx, `SELECT `+channelColumns+`
		FROM conversations AS c
		LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?
		WHERE c.pk = ?`, viewer, viewer, pk).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return channel, ErrNotFound
	}
	return channel, err
}

// MakeDefault makes a channel one every new member of its workspaces comes
// into, as the general channel is.
func (w *Writer) MakeDefault(conversation int64) error {
	_, err := w.exec(`UPDATE conversations SET prefs = json_set(prefs, '$.default_for_new', 1) WHERE pk = ?`, conversation)
	return err
}
