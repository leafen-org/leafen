package store

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// AgentWork is how an agent's code channel stands, as every list of channels
// says it: its session's status — the weightiest of its agents', one working
// counting until it said it would — and its pull request's.
type AgentWork struct {
	// Session is active, processing, suspended or closed; Until is when
	// processing stops counting (Unix seconds).
	Session  string
	Until    int64
	PRStatus string
}

// agentWorkColumn is a conversation's (c) AgentWork as one text, "" for one
// that is no code channel: the status after its weight, until when, and the
// pull request's.
const agentWorkColumn = `ifnull((SELECT
		ifnull((SELECT max(CASE status WHEN 'suspended' THEN '4suspended' WHEN 'processing' THEN iif(until >= unixepoch(), '3processing', '2active')
			WHEN 'active' THEN '2active' ELSE '1closed' END) FROM agent_session_agents WHERE conversation = ac.conversation AND thread = 0), '2active')
		|| '|' || ifnull((SELECT max(until) FROM agent_session_agents WHERE conversation = ac.conversation AND thread = 0 AND status = 'processing'), 0)
		|| '|' || ac.pr_status
		FROM agent_channels AS ac WHERE ac.conversation = c.pk), '')`

// read takes the column apart; whether the conversation is a code channel.
func (work *AgentWork) read(text string) bool {
	parts := strings.SplitN(text, "|", 3)
	if len(parts) != 3 || parts[0] == "" {
		return false
	}
	work.Session, work.PRStatus = parts[0][1:], parts[2]
	if work.Session == "processing" {
		work.Until, _ = strconv.ParseInt(parts[1], 10, 64)
	}
	return true
}

// CodeChannels are the agents' code channels a person sees in a workspace —
// those they are in and the public ones —, the archived among them, by their
// newest message or, with none, their making, the latest first.
func (store *Store) CodeChannels(ctx context.Context, viewer int64, workspace Workspace) ([]Channel, error) {
	ids, err := json.Marshal([]string{workspace.ID})
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+channelColumns+`
		FROM agent_channels AS made JOIN conversations AS c ON c.pk = made.conversation
		LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
		WHERE `+seenIn+` AND c.pk IN (`+store.readableSetHere("?1")+`)
		ORDER BY max(ifnull(c.latest_ts, 0), c.created_at * 1000000) DESC, c.pk DESC`, viewer, workspace.Org, string(ids))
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

// CodeOrigin is whose a code channel is: its agent's bot, who asked for it
// (0 for nobody but the agent), and the message it was made from (0 for none).
type CodeOrigin struct{ Bot, Initiator, Origin, OriginTS int64 }

// CodeOrigins are some code channels', by the channel.
func (store *Store) CodeOrigins(ctx context.Context, channels []int64) (map[int64]CodeOrigin, error) {
	list, err := json.Marshal(channels)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT ac.conversation, ac.bot, ifnull(s.initiator, 0), ac.origin, ac.origin_ts
		FROM agent_channels AS ac LEFT JOIN agent_sessions AS s ON s.conversation = ac.conversation AND s.thread = 0
		WHERE ac.conversation IN (SELECT value FROM json_each(?))`, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]CodeOrigin{}
	for rows.Next() {
		var channel int64
		one := CodeOrigin{}
		if err := rows.Scan(&channel, &one.Bot, &one.Initiator, &one.Origin, &one.OriginTS); err != nil {
			return nil, err
		}
		found[channel] = one
	}
	return found, rows.Err()
}

// CodeWatchers are the accounts of whoever sees a code channel's state as it
// changes: of those in it and those in the conversation of the message it was
// made from (0 for none), whose card says it, the ones who read the channel now
// (readableCheck). Being where that message is lets no one into the channel: a
// guest there, a frontline member, someone of another workspace it is placed in
// hear nothing of one they can't open.
func (store *Store) CodeWatchers(ctx context.Context, channel, origin int64) ([]string, error) {
	return store.accounts(ctx, `SELECT DISTINCT u.account_id FROM conversations AS c
		JOIN conversation_members AS cm ON cm.conversation IN (c.pk, ?2) JOIN users AS u ON u.pk = cm.user
		WHERE c.pk = ?1 AND u.account_id IS NOT NULL AND `+readableCheck("u.pk"), channel, origin)
}

// ReadableIDs are the IDs of those of some conversations a person reads, by
// their numbers: a conversation found by its number alone is not yet theirs to
// read.
func (store *Store) ReadableIDs(ctx context.Context, viewer int64, conversations []int64) (map[int64]string, error) {
	list, err := json.Marshal(append([]int64{}, conversations...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, c.id FROM conversations AS c
		WHERE c.pk IN (SELECT value FROM json_each(?2)) AND `+store.readableHere("?1"), viewer, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]string{}
	for rows.Next() {
		var conversation int64
		var id string
		if err := rows.Scan(&conversation, &id); err != nil {
			return nil, err
		}
		found[conversation] = id
	}
	return found, rows.Err()
}

// ThreadSession is a thread agents work in, of a person's: its session's title
// and who began it, its newest reply (else its first message's time), and the
// status of the weightiest of its agents with that one's bot.
type ThreadSession struct {
	Conversation, Thread int64
	Title                string
	Initiator            int64
	Latest               int64
	Status               string
	Bot                  int64
}

// threadSessionsOf are the threads agents work in that a person (?1) began,
// wrote in or follows, in the conversations of an organization (?2) they are
// in, the ones they stopped following left out.
const threadSessionsOf = `FROM conversation_members AS cm CROSS JOIN agent_sessions AS s ON s.conversation = cm.conversation AND cm.user = ?1
	JOIN conversations AS c ON c.pk = s.conversation AND c.org = ?2 AND c.archived_at IS NULL
	JOIN messages AS m ON m.conversation = s.conversation AND m.ts = s.thread AND m.deleted_at IS NULL
	LEFT JOIN thread_subscriptions AS f ON f.user = ?1 AND f.conversation = s.conversation AND f.thread_ts = s.thread
	WHERE s.thread != 0 AND ifnull(f.subscribed, 2) != 0 AND (s.initiator = ?1 OR f.subscribed = 1
		OR EXISTS (SELECT 1 FROM messages AS r WHERE r.conversation = s.conversation AND r.thread_ts = s.thread AND r.user = ?1 AND r.deleted_at IS NULL))`

// ThreadSessions are a person's (threadSessionsOf), the latest first, most of
// them at most.
func (store *Store) ThreadSessions(ctx context.Context, user int64, org string, most int) ([]ThreadSession, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT s.conversation, s.thread, s.title, s.initiator, max(ifnull(m.latest_reply, 0), s.thread) AS newest,
			ifnull((SELECT printf('%d%s|%d', CASE status WHEN 'suspended' THEN 4 WHEN 'processing' THEN iif(until >= unixepoch(), 3, 2) WHEN 'active' THEN 2 ELSE 1 END,
				iif(status = 'processing' AND until < unixepoch(), 'active', status), bot) AS works
				FROM agent_session_agents WHERE conversation = s.conversation AND thread = s.thread ORDER BY works DESC LIMIT 1), '2active|0')
		`+threadSessionsOf+` ORDER BY newest DESC LIMIT ?3`, user, org, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ThreadSession{}
	for rows.Next() {
		one, works := ThreadSession{}, ""
		if err := rows.Scan(&one.Conversation, &one.Thread, &one.Title, &one.Initiator, &one.Latest, &works); err != nil {
			return nil, err
		}
		status, bot, _ := strings.Cut(works[1:], "|")
		one.Status = status
		one.Bot, _ = strconv.ParseInt(bot, 10, 64)
		found = append(found, one)
	}
	return found, rows.Err()
}

// HasThreadSession is whether a person has any of them.
func (store *Store) HasThreadSession(ctx context.Context, user int64, org string) (bool, error) {
	has := false
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 `+threadSessionsOf+`)`, user, org).Scan(&has)
	return has, err
}

// Inside is who is in a conversation: those who came first, and how many are
// people, its apps' bots apart.
type Inside struct {
	First  []string
	People int
}

// InsideOf is who is in some conversations, at most most of those who came
// first of each, by the conversation.
func (store *Store) InsideOf(ctx context.Context, conversations []int64, most int) (map[int64]Inside, error) {
	list, err := json.Marshal(conversations)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, id, people FROM (SELECT cm.conversation, u.id,
			row_number() OVER (PARTITION BY cm.conversation ORDER BY cm.joined_at, u.pk) AS place,
			count(*) FILTER (WHERE u.kind != 'bot') OVER (PARTITION BY cm.conversation) AS people
		FROM conversation_members AS cm JOIN users AS u ON u.pk = cm.user WHERE cm.conversation IN (SELECT value FROM json_each(?)))
		WHERE place <= ? ORDER BY conversation, place`, string(list), most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]Inside{}
	for rows.Next() {
		var conversation int64
		var id string
		var people int
		if err := rows.Scan(&conversation, &id, &people); err != nil {
			return nil, err
		}
		found[conversation] = Inside{First: append(found[conversation].First, id), People: people}
	}
	return found, rows.Err()
}
