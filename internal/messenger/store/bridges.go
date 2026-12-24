package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepBridges is a workspace joined to one on Slack by an app of that
// workspace's own (its tokens, kept here alone), each bridge a channel here
// and one there; and whose each bridged message is at first.
const stepBridges = `
CREATE TABLE slack_links (
	id TEXT PRIMARY KEY,
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	team TEXT NOT NULL,
	team_name TEXT NOT NULL DEFAULT '',
	team_url TEXT NOT NULL DEFAULT '',
	bot_user TEXT NOT NULL DEFAULT '',
	bot_id TEXT NOT NULL DEFAULT '',
	bot_token TEXT NOT NULL,
	app_token TEXT NOT NULL,
	trouble TEXT NOT NULL DEFAULT '',
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX slack_links_workspace ON slack_links(workspace);
ALTER TABLE bridges ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE bridges ADD COLUMN sent_ts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bridge_messages ADD COLUMN from_slack INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX bridges_conversation ON bridges(conversation) WHERE stopped_at IS NULL;
`

// stepBridgesStand keeps with each bridge why it stopped and how far Slack's
// channel was heard: 0 for one joined before that was kept, which an
// administrator has go on once it has stopped. What waits to go to Slack waits
// by its channel from now on, not by its connection: what a connection made
// anew left behind is let go, and so is a connection's word of a trouble that
// was one channel's.
const stepBridgesStand = `
ALTER TABLE bridges ADD COLUMN trouble TEXT NOT NULL DEFAULT '';
ALTER TABLE bridges ADD COLUMN heard_ts INTEGER NOT NULL DEFAULT 0;
UPDATE slack_links SET trouble = '' WHERE trouble IN ('not_in_channel', 'channel_not_found', 'is_archived', 'unreachable');
DELETE FROM outbound WHERE target LIKE 'slack:%' AND substr(target, 7) NOT IN (SELECT id FROM slack_links);
UPDATE outbound SET target = 'slack:' || json_extract(job, '$.bridge')
	WHERE target LIKE 'slack:%' AND json_valid(job) AND json_extract(job, '$.bridge') IS NOT NULL;
`

// SlackLink is a workspace's connection to one on Slack.
type SlackLink struct {
	ID, Workspace, Team, TeamName, TeamURL string
	BotUser, BotID                         string
	BotToken, AppToken                     Secret
	// Trouble is why it isn't working, as Slack's refusal named it.
	Trouble   string
	CreatedBy int64
	CreatedAt int64
}

// SlackLinks are every workspace's.
func (store *Store) SlackLinks(ctx context.Context) ([]SlackLink, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, workspace, team, team_name, team_url, bot_user, bot_id, bot_token, app_token, trouble, ifnull(created_by, 0), created_at
		FROM slack_links`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := []SlackLink{}
	for rows.Next() {
		one := SlackLink{}
		if err := rows.Scan(&one.ID, &one.Workspace, &one.Team, &one.TeamName, &one.TeamURL, &one.BotUser, &one.BotID, &one.BotToken, &one.AppToken, &one.Trouble, &one.CreatedBy, &one.CreatedAt); err != nil {
			return nil, err
		}
		links = append(links, one)
	}
	return links, rows.Err()
}

// PutSlackLink joins a workspace to one on Slack, in place of the one it
// was joined to.
func (w *Writer) PutSlackLink(one SlackLink) error {
	if err := w.DropSlackLink(one.Workspace, time.Unix(one.CreatedAt, 0), one.Team); err != nil {
		return err
	}
	_, err := w.exec(`INSERT INTO slack_links (id, workspace, team, team_name, team_url, bot_user, bot_id, bot_token, app_token, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		one.ID, one.Workspace, one.Team, one.TeamName, one.TeamURL, one.BotUser, one.BotID, one.BotToken, one.AppToken, one.CreatedBy, one.CreatedAt)
	return err
}

// DropSlackLink ends a workspace's connection and, unless it is joined to
// the same Slack workspace anew (same), its bridges; what came over stays.
func (w *Writer) DropSlackLink(workspace string, at time.Time, same string) error {
	if _, err := w.exec(`UPDATE bridges SET stopped_at = ? WHERE stopped_at IS NULL
		AND slack_team IN (SELECT team FROM slack_links WHERE workspace = ? AND team != ?)`,
		at.Unix(), workspace, same); err != nil {
		return err
	}
	_, err := w.exec(`DELETE FROM slack_links WHERE workspace = ?`, workspace)
	return err
}

// SlackTrouble notes why a connection isn't working, "" as it is again.
func (w *Writer) SlackTrouble(id, why string) error {
	_, err := w.exec(`UPDATE slack_links SET trouble = ? WHERE id = ?`, why, id)
	return err
}

// Bridge is a channel here and one on Slack that say the same.
type Bridge struct {
	ID            string
	Conversation  int64
	Team, Channel string
	// Name is the channel's on Slack.
	Name      string
	CreatedAt int64
	// Sent is the time up to which what was said here went to Slack, and
	// Heard Slack's time up to which nothing said there is missed here, 0
	// where that isn't known.
	Sent, Heard int64
	// Trouble is why it has stopped, "" while it goes on.
	Trouble string
}

// Bridges are those to a Slack workspace that go on.
func (store *Store) Bridges(ctx context.Context, team string) ([]Bridge, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, conversation, slack_team, slack_channel, name, created_at, sent_ts, heard_ts, trouble
		FROM bridges WHERE slack_team = ? AND stopped_at IS NULL ORDER BY created_at`, team)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bridges := []Bridge{}
	for rows.Next() {
		one := Bridge{}
		if err := rows.Scan(&one.ID, &one.Conversation, &one.Team, &one.Channel, &one.Name, &one.CreatedAt, &one.Sent, &one.Heard, &one.Trouble); err != nil {
			return nil, err
		}
		bridges = append(bridges, one)
	}
	return bridges, rows.Err()
}

// BridgeOn is the bridge of a channel here, ErrNotFound for none that goes on.
func (store *Store) BridgeOn(ctx context.Context, conversation int64) (Bridge, error) {
	one := Bridge{Conversation: conversation}
	err := store.db.QueryRowContext(ctx, `SELECT id, slack_team, slack_channel, name, created_at, sent_ts, heard_ts, trouble FROM bridges WHERE conversation = ? AND stopped_at IS NULL`, conversation).
		Scan(&one.ID, &one.Team, &one.Channel, &one.Name, &one.CreatedAt, &one.Sent, &one.Heard, &one.Trouble)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// AddBridge joins two channels; ErrTaken when either is joined already.
func (w *Writer) AddBridge(one Bridge, link string, by int64) error {
	result, err := w.exec(`INSERT INTO bridges (id, conversation, slack_team, slack_channel, name, token_ref, created_by, created_at, sent_ts, heard_ts)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, (SELECT ts_high FROM conversations WHERE pk = ?2), ?8 * 1000000) ON CONFLICT DO NOTHING`,
		one.ID, one.Conversation, one.Team, one.Channel, one.Name, link, by, one.CreatedAt)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrTaken
}

// BridgeTrouble notes why a bridge has stopped, "" as it goes on.
func (w *Writer) BridgeTrouble(id, why string) error {
	_, err := w.exec(`UPDATE bridges SET trouble = ? WHERE id = ? AND stopped_at IS NULL`, why, id)
	return err
}

// HeardUpTo notes Slack's time up to which nothing said in a bridge's channel
// there is missed here.
func (w *Writer) HeardUpTo(bridge string, ts int64) error {
	_, err := w.exec(`UPDATE bridges SET heard_ts = max(heard_ts, ?) WHERE id = ?`, ts, bridge)
	return err
}

// SentAll notes that nothing said in a bridge's channel here so far is to go
// to Slack.
func (w *Writer) SentAll(bridge Bridge) error {
	_, err := w.exec(`UPDATE bridges SET sent_ts = (SELECT ts_high FROM conversations WHERE pk = ?) WHERE id = ?`, bridge.Conversation, bridge.ID)
	return err
}

// StopBridge ends one; what came over stays.
func (w *Writer) StopBridge(id string, at time.Time) error {
	_, err := w.exec(`UPDATE bridges SET stopped_at = ? WHERE id = ? AND stopped_at IS NULL`, at.Unix(), id)
	return err
}

// PairMessage notes that a message here and one on Slack are the same;
// fromSlack says which was first.
func (w *Writer) PairMessage(bridge string, local int64, remote string, fromSlack bool) error {
	_, err := w.exec(`INSERT INTO bridge_messages (bridge, local_ts, remote_ts, from_slack)
		VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, bridge, local, remote, fromSlack)
	return err
}

// RemoteOf is a message's time on Slack, "" for one that isn't there, and
// LocalOf the other way about, 0 for none; each with whether it was on
// Slack first.
func (store *Store) RemoteOf(ctx context.Context, bridge string, local int64) (remote string, fromSlack bool, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT remote_ts, from_slack FROM bridge_messages WHERE bridge = ? AND local_ts = ?`, bridge, local).Scan(&remote, &fromSlack)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return remote, fromSlack, err
}

func (store *Store) LocalOf(ctx context.Context, bridge, remote string) (local int64, fromSlack bool, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT local_ts, from_slack FROM bridge_messages WHERE bridge = ? AND remote_ts = ?`, bridge, remote).Scan(&local, &fromSlack)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return local, fromSlack, err
}

// LastFromSlack is the latest time on Slack a bridge has, "" before the
// first.
func (store *Store) LastFromSlack(ctx context.Context, bridge string) (remote string, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT ifnull(max(remote_ts), '') FROM bridge_messages WHERE bridge = ? AND remote_ts NOT LIKE '-%'`, bridge).Scan(&remote)
	return remote, err
}

// Unsent are the messages said in a bridge's channel here since a time,
// oldest first, at most limit; paired says which came from Slack.
func (store *Store) Unsent(ctx context.Context, bridge Bridge, after int64, limit int) (times []int64, paired []bool, err error) {
	rows, err := store.db.QueryContext(ctx, `SELECT m.ts, p.local_ts IS NOT NULL FROM messages AS m LEFT JOIN bridge_messages AS p ON p.bridge = ? AND p.local_ts = m.ts
		WHERE m.conversation = ? AND m.ts > ? ORDER BY m.ts LIMIT ?`, bridge.ID, bridge.Conversation, after, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		ts, known := int64(0), false
		if err := rows.Scan(&ts, &known); err != nil {
			return nil, nil, err
		}
		times, paired = append(times, ts), append(paired, known)
	}
	return times, paired, rows.Err()
}

// SentUpTo notes up to what time a bridge's words here went to Slack.
func (w *Writer) SentUpTo(bridge string, ts int64) error {
	_, err := w.exec(`UPDATE bridges SET sent_ts = max(sent_ts, ?) WHERE id = ?`, ts, bridge)
	return err
}

// BridgedTime is where a message on Slack is here, or where one that came
// with an import is: its time there is its time here.
func (store *Store) BridgedTime(ctx context.Context, bridge Bridge, remote string, at int64) (int64, error) {
	local, _, err := store.LocalOf(ctx, bridge.ID, remote)
	if err != nil || local != 0 {
		return local, err
	}
	err = store.db.QueryRowContext(ctx, `SELECT ts FROM messages WHERE conversation = ? AND ts = ? AND origin_ts = ts`, bridge.Conversation, at).Scan(&local)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return local, err
}

// RemoteTime is the other way about: a message's time on Slack, "" for one
// that isn't there.
func (store *Store) RemoteTime(ctx context.Context, bridge Bridge, local int64) (string, error) {
	remote, _, err := store.RemoteOf(ctx, bridge.ID, local)
	if err != nil || remote != "" {
		return remote, err
	}
	var same bool
	err = store.db.QueryRowContext(ctx, `SELECT 1 FROM messages WHERE conversation = ? AND ts = ? AND origin_ts = ts`, bridge.Conversation, local).Scan(&same)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return TS(local), err
}

// BroughtUser is who someone of a Slack team's is here, ErrNotFound for
// nobody yet; BroughtFrom the other way about, "" for someone who isn't
// BridgedHere are the messages a conversation joined to a Slack channel has
// from there or sent there, by their times on Slack, with their times here.
func (store *Store) BridgedHere(ctx context.Context, conversation int64) (map[string]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT m.remote_ts, m.local_ts FROM bridge_messages AS m JOIN bridges AS b ON b.id = m.bridge
		WHERE b.conversation = ? AND m.remote_ts NOT LIKE '-%'`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	here := map[string]int64{}
	for rows.Next() {
		var remote string
		var local int64
		if err := rows.Scan(&remote, &local); err != nil {
			return nil, err
		}
		here[remote] = local
	}
	return here, rows.Err()
}

// there as far as is known.
func (store *Store) BroughtUser(ctx context.Context, team, source string) (User, error) {
	user := User{}
	err := store.db.QueryRowContext(ctx, `SELECT u.pk, u.id FROM import_id_map AS m JOIN users AS u ON u.id = m.target_id
		WHERE m.source_team = ? AND m.source_id = ? AND m.target_kind = 'user'`, team, source).Scan(&user.PK, &user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrNotFound
	}
	return user, err
}

func (store *Store) BroughtFrom(ctx context.Context, team, kind, target string) (source string, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT source_id FROM import_id_map WHERE source_team = ? AND target_kind = ? AND target_id = ?
		AND source_id NOT LIKE 'bot:%' LIMIT 1`, team, kind, target).Scan(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return source, err
}
