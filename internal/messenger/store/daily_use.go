package store

// What people do each day, as Slack's analytics count it: a day a person
// is active is one they wrote a message or read a conversation; what they
// wrote, where, the reactions and files they added, and the kinds of
// device they came from. Days are those of UTC, as Slack's analytics files
// are dated. Each change writes the one line of its person, conversation
// and day it touches.

import (
	"context"
	"database/sql"
	"time"
)

// stepDailyUse keeps each day's use: by person and conversation (0 for
// what is in none, a file added), and by person the devices they came from.
const stepDailyUse = `
CREATE TABLE daily_use (
	day INTEGER NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	conversation INTEGER NOT NULL,
	posted INTEGER NOT NULL DEFAULT 0,
	reacted INTEGER NOT NULL DEFAULT 0,
	files INTEGER NOT NULL DEFAULT 0,
	viewed INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (day, conversation, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX daily_use_user ON daily_use(user, day);
CREATE TABLE daily_clients (
	day INTEGER NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	clients INTEGER NOT NULL DEFAULT 0,
	last_at INTEGER NOT NULL,
	PRIMARY KEY (day, user)
) STRICT, WITHOUT ROWID;
`

// The kinds of device a day's use came from, as bits of daily_clients.
const (
	ClientDesktop = 1
	ClientAndroid = 2
	ClientIOS     = 4
)

type clientKey struct{}

// WithClient is a request's context carrying the kind of device it came
// from (ClientDesktop, ClientAndroid, ClientIOS), for the day's use it writes.
func WithClient(ctx context.Context, client int) context.Context {
	return context.WithValue(ctx, clientKey{}, client)
}

func clientOf(ctx context.Context) int {
	if client, ok := ctx.Value(clientKey{}).(int); ok {
		return client
	}
	return 0
}

// Day is the UTC day of a time, as daily_use counts days.
func Day(at time.Time) int64 {
	return at.UTC().Unix() / 86400
}

// DayTime is a day's start.
func DayTime(day int64) time.Time {
	return time.Unix(day*86400, 0).UTC()
}

// use is what one change adds to a day.
type use struct {
	posted, reacted, files int
	viewed                 bool
}

// noteDay adds a change of a person's to their day, in a conversation (0
// for none), and notes the device the request came from.
func (w *Writer) noteDay(user, conversation int64, add use) error {
	if user == 0 {
		return nil
	}
	now := time.Now()
	day := Day(now)
	viewed := 0
	if add.viewed {
		viewed = 1
	}
	if _, err := w.exec(`INSERT INTO daily_use (day, user, conversation, posted, reacted, files, viewed) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (day, conversation, user) DO UPDATE SET posted = posted + excluded.posted, reacted = reacted + excluded.reacted,
			files = files + excluded.files, viewed = max(viewed, excluded.viewed)`,
		day, user, conversation, add.posted, add.reacted, add.files, viewed); err != nil {
		return err
	}
	_, err := w.exec(`INSERT INTO daily_clients (day, user, clients, last_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (day, user) DO UPDATE SET clients = clients | excluded.clients, last_at = max(last_at, excluded.last_at)`,
		day, user, clientOf(w.ctx), now.Unix())
	return err
}

// ofWorkspace keeps a day's use (u) to a workspace's (?3): what was done in
// its channels and the organization's shared ones, and its people's direct
// messages and files outside a conversation — never another workspace's
// channels, though their people are the same.
const ofWorkspace = `(EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = u.conversation AND cw.workspace = ?3)
	OR EXISTS (SELECT 1 FROM conversations AS oc JOIN workspaces AS ow ON ow.org = oc.org WHERE oc.pk = u.conversation AND oc.org_wide = 1 AND ow.id = ?3)
	OR ((u.conversation = 0 OR EXISTS (SELECT 1 FROM conversations AS dc WHERE dc.pk = u.conversation AND dc.kind IN ('im', 'mpim')))
		AND EXISTS (SELECT 1 FROM workspace_members AS wm WHERE wm.user = u.user AND wm.workspace = ?3)))`

// MemberUse is a person's use over some days.
type MemberUse struct {
	User                                          int64
	ActiveDays, DesktopDays, AndroidDays, IOSDays int
	Posted, ChannelPosted, Reactions, Files       int
	LastActive, LastDesktop, LastAndroid, LastIOS int64
}

// MembersUse is each person's use of a workspace from one day to another,
// both counted, of those who used it; the kinds of device they came from are
// theirs, whichever workspace they were in.
func (store *Store) MembersUse(ctx context.Context, workspace string, from, to int64) (map[int64]MemberUse, error) {
	found := map[int64]MemberUse{}
	rows, err := store.db.QueryContext(ctx, `SELECT u.user, count(DISTINCT u.day), sum(u.posted),
		sum(CASE WHEN c.kind IN ('public', 'private') THEN u.posted ELSE 0 END), sum(u.reacted), sum(u.files)
		FROM daily_use AS u LEFT JOIN conversations AS c ON c.pk = u.conversation
		WHERE u.day BETWEEN ?1 AND ?2 AND `+ofWorkspace+` GROUP BY u.user`, from, to, workspace)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		one := MemberUse{}
		if err := rows.Scan(&one.User, &one.ActiveDays, &one.Posted, &one.ChannelPosted, &one.Reactions, &one.Files); err != nil {
			rows.Close()
			return nil, err
		}
		found[one.User] = one
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	rows, err = store.db.QueryContext(ctx, `SELECT user, max(last_at),
		sum(clients & 1 != 0), sum(clients & 2 != 0), sum(clients & 4 != 0),
		ifnull(max(CASE WHEN clients & 1 != 0 THEN last_at END), 0), ifnull(max(CASE WHEN clients & 2 != 0 THEN last_at END), 0),
		ifnull(max(CASE WHEN clients & 4 != 0 THEN last_at END), 0)
		FROM daily_clients WHERE day BETWEEN ? AND ? GROUP BY user`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var user int64
		var last, desktop, android, ios int64
		var desktopDays, androidDays, iosDays int
		if err := rows.Scan(&user, &last, &desktopDays, &androidDays, &iosDays, &desktop, &android, &ios); err != nil {
			return nil, err
		}
		one := found[user]
		one.User, one.LastActive = user, last
		one.DesktopDays, one.AndroidDays, one.IOSDays = desktopDays, androidDays, iosDays
		one.LastDesktop, one.LastAndroid, one.LastIOS = desktop, android, ios
		found[user] = one
	}
	return found, rows.Err()
}

// ChannelUse is a conversation's use over some days.
type ChannelUse struct {
	Conversation                                  int64
	Posted, Posters, Viewers, Reactions, Reactors int
	LastActive                                    int64
}

// ChannelsUse is each conversation's use from one day to another, both
// counted, of those used.
func (store *Store) ChannelsUse(ctx context.Context, from, to int64) (map[int64]ChannelUse, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, sum(posted), count(DISTINCT CASE WHEN posted > 0 THEN user END),
		count(DISTINCT CASE WHEN viewed > 0 THEN user END), sum(reacted), count(DISTINCT CASE WHEN reacted > 0 THEN user END), max(day)
		FROM daily_use WHERE day BETWEEN ? AND ? AND conversation != 0 GROUP BY conversation`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]ChannelUse{}
	for rows.Next() {
		one := ChannelUse{}
		if err := rows.Scan(&one.Conversation, &one.Posted, &one.Posters, &one.Viewers, &one.Reactions, &one.Reactors, &one.LastActive); err != nil {
			return nil, err
		}
		found[one.Conversation] = one
	}
	return found, rows.Err()
}

// DayUse is one person's day: whether they wrote anything.
type DayUse struct {
	Day, User int64
	Posted    bool
}

// ActiveDays are the people's active days from one day to another: who was
// active each day and whether they wrote.
func (store *Store) ActiveDays(ctx context.Context, workspace string, from, to int64) ([]DayUse, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.day, u.user, max(u.posted) > 0 FROM daily_use AS u WHERE u.day BETWEEN ?1 AND ?2 AND `+ofWorkspace+`
		GROUP BY u.day, u.user`, from, to, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []DayUse{}
	for rows.Next() {
		one := DayUse{}
		if err := rows.Scan(&one.Day, &one.User, &one.Posted); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// DayTotals are what a day held across conversations of each kind: the
// messages written and the reads, and the files added.
type DayTotals struct {
	Day                   int64
	Kind                  string
	Posted, Viewed, Files int
}

// DaysTotals are the totals of each day and conversation kind ("" for
// files added outside one) from one day to another.
func (store *Store) DaysTotals(ctx context.Context, workspace string, from, to int64) ([]DayTotals, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.day, ifnull(c.kind, ''), sum(u.posted), sum(u.viewed), sum(u.files)
		FROM daily_use AS u LEFT JOIN conversations AS c ON c.pk = u.conversation
		WHERE u.day BETWEEN ?1 AND ?2 AND `+ofWorkspace+` GROUP BY u.day, c.kind`, from, to, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []DayTotals{}
	for rows.Next() {
		one := DayTotals{}
		if err := rows.Scan(&one.Day, &one.Kind, &one.Posted, &one.Viewed, &one.Files); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// ChannelPeople is who a channel holds as its analytics count them: its
// members, the guests of them, and the Slack workspaces it is joined to.
type ChannelPeople struct {
	Members, Guests, Outside int
}

// ChannelsPeople are the people counts of a workspace's public channels.
func (store *Store) ChannelsPeople(ctx context.Context, workspace string) (map[int64]ChannelPeople, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT cw.conversation,
		(SELECT count(*) FROM conversation_members AS cm WHERE cm.conversation = cw.conversation),
		(SELECT count(*) FROM conversation_members AS cm JOIN workspace_members AS wm ON wm.user = cm.user AND wm.workspace = cw.workspace
			WHERE cm.conversation = cw.conversation AND wm.role IN ('multi_channel_guest', 'single_channel_guest')),
		(SELECT count(*) FROM bridges AS b WHERE b.conversation = cw.conversation AND b.stopped_at IS NULL)
		FROM conversation_workspaces AS cw JOIN conversations AS c ON c.pk = cw.conversation
		WHERE cw.workspace = ? AND c.kind = 'public'`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]ChannelPeople{}
	for rows.Next() {
		var pk int64
		one := ChannelPeople{}
		if err := rows.Scan(&pk, &one.Members, &one.Guests, &one.Outside); err != nil {
			return nil, err
		}
		found[pk] = one
	}
	return found, rows.Err()
}

// PendingInviteCount is how many invitations to a workspace wait to be
// taken: sent, not taken back, not out of time.
func (store *Store) PendingInviteCount(ctx context.Context, workspace string) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM invites WHERE workspace = ? AND accepted_at IS NULL AND revoked_at IS NULL
		AND (expires_at IS NULL OR expires_at > ?)`, workspace, time.Now().Unix()).Scan(&count)
	return count, err
}

// ChannelRef is a channel by its number, ID, kind and name.
type ChannelRef struct {
	PK             int64
	ID, Kind, Name string
}

// ChannelHolds is how many people a channel has, and how many of them are a
// workspace's guests.
func (store *Store) ChannelHolds(ctx context.Context, conversation int64, workspace string) (members, guests int, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT count(*), count(CASE WHEN wm.role IN ('multi_channel_guest', 'single_channel_guest') THEN 1 END)
		FROM conversation_members AS cm LEFT JOIN workspace_members AS wm ON wm.user = cm.user AND wm.workspace = ?
		WHERE cm.conversation = ?`, workspace, conversation).Scan(&members, &guests)
	return members, guests, err
}

// WorkspaceChannels are a workspace's channels, public and private (but
// none deleted), by ID.
func (store *Store) WorkspaceChannels(ctx context.Context, workspace string) ([]ChannelRef, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, c.id, c.kind, ifnull(c.name, '') FROM conversation_workspaces AS cw JOIN conversations AS c ON c.pk = cw.conversation
		WHERE cw.workspace = ? AND c.kind IN ('public', 'private') AND c.erased_at IS NULL ORDER BY c.id`, workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ChannelRef{}
	for rows.Next() {
		one := ChannelRef{}
		if err := rows.Scan(&one.PK, &one.ID, &one.Kind, &one.Name); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// FirstUseDay is the first day anything was used, 0 for none yet.
func (store *Store) FirstUseDay(ctx context.Context) (int64, error) {
	var day sql.NullInt64
	err := store.db.QueryRowContext(ctx, `SELECT min(day) FROM daily_use`).Scan(&day)
	return day.Int64, err
}
