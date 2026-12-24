package store

// A channel's new posts on the activity of whoever hears of every post there —
// set so, or left at a default of every post —: one item for the channel, its
// newest post. It is read from the channel's messages as the list is, never
// written as one is posted: in a big channel left at the default, that would be
// a row for each of its people with every message. What is kept is only what its
// person did with it (activity, by the key postsKey writes): read, unread again
// or cleared, up to the post it was then; a newer post is as the channel is.

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

const postsPrefix = "c:"

func postsKey(conversation int64) string {
	return postsPrefix + strconv.FormatInt(conversation, 10)
}

// newPosts is the SQL for a person's (?1) items of channels' posts at a time
// (?2), under the names an activity row has; waiting leaves out channels with
// nothing they haven't read.
func newPosts(waiting bool) string {
	only := ""
	if waiting {
		only = `AND (c.latest_ts > cm.last_read OR EXISTS (SELECT 1 FROM activity WHERE user = ?1 AND key = 'c:' || cm.conversation AND key != '' AND read_at IS NULL))`
	}
	return `(SELECT -h.conversation AS id, 'c:' || h.conversation AS key, 'channel_post' AS kind, h.conversation, m.ts, 0 AS thread_ts, m.user AS actor, '{}' AS detail,
			m.ts AS created_at, CASE WHEN r.ts >= m.ts THEN r.read_at IS NOT NULL ELSE m.ts <= h.last_read END AS read,
			ifnull(r.ts >= m.ts AND r.cleared_at IS NOT NULL, 0) AS cleared
		FROM (SELECT cm.conversation, cm.last_read, cm.joined_at FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
			WHERE cm.user = ?1 AND c.kind IN ('public', 'private') AND c.archived_at IS NULL AND NOT (cm.muted = 1 OR cm.muted > ?2)
				AND (cm.notify = 'all' OR cm.notify = 'default' AND NOT EXISTS
					(SELECT 1 FROM user_prefs WHERE user = ?1 AND key = 'notify_default' AND value IN ('mentions', 'nothing')))
				AND NOT EXISTS (SELECT 1 FROM user_prefs WHERE user = ?1 AND key = 'activity_all_posts' AND value = '0') ` + only + `) AS h
		JOIN messages AS m ON m.conversation = h.conversation AND m.ts = (SELECT l.ts FROM messages AS l INDEXED BY messages_channel
			WHERE l.conversation = h.conversation AND l.lane = 0 AND l.ts > h.joined_at * 1000000 AND l.deleted_at IS NULL AND l.user IS NOT ?1
				AND l.subtype IN ('', 'thread_broadcast', 'bot_message')
				AND NOT EXISTS (SELECT 1 FROM activity WHERE user = ?1 AND key = 'm:' || l.conversation || ':' || l.ts AND key != '')
				AND NOT EXISTS (SELECT 1 FROM user_prefs AS p, users AS u WHERE p.user = ?1 AND p.key = 'hidden_users' AND u.pk = l.user
					AND instr(',' || p.value || ',', ',' || u.id || ',') > 0)
			ORDER BY l.ts DESC LIMIT 1)
		LEFT JOIN activity AS r ON r.user = ?1 AND r.key = 'c:' || h.conversation AND r.key != '')`
}

// postsPage are a person's items of channels' posts, picked as ActivityPage
// picks the rest, the newest first.
func (store *Store) postsPage(ctx context.Context, user int64, query ActivityQuery, now time.Time, limit int) ([]Activity, error) {
	if len(query.Kinds) > 0 && !slices.Contains(query.Kinds, ActivityAllPosts) {
		return nil, nil
	}
	args := []any{user, now.Unix()}
	where := []string{"a.cleared = " + strconv.Itoa(btoi(query.Cleared))}
	if query.UnreadOnly {
		where = append(where, "NOT a.read")
	}
	where, args = query.picks(where, args)
	args = append(args, limit)
	rows, err := store.db.QueryContext(ctx, `SELECT a.id, a.key, a.kind, a.conversation, a.ts, a.thread_ts, ifnull(a.actor, 0), a.detail, a.created_at, a.read, a.cleared
		FROM `+newPosts(query.UnreadOnly)+` AS a WHERE `+strings.Join(where, " AND ")+` ORDER BY a.created_at DESC, a.id DESC LIMIT ?`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	return scanActivity(rows)
}

func scanActivity(rows *sql.Rows) ([]Activity, error) {
	defer rows.Close()
	page := []Activity{}
	for rows.Next() {
		item := Activity{}
		if err := rows.Scan(&item.ID, &item.Key, &item.Kind, &item.Conversation, &item.TS, &item.ThreadTS, &item.Actor,
			&item.Detail, &item.At, &item.Read, &item.Cleared); err != nil {
			return nil, err
		}
		page = append(page, item)
	}
	return page, rows.Err()
}

func btoi(yes bool) int {
	if yes {
		return 1
	}
	return 0
}

// UnreadPosts are the channels, by their IDs, whose new posts wait unread on a
// person's activity.
func (store *Store) UnreadPosts(ctx context.Context, user int64, now time.Time) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.id FROM `+newPosts(true)+` AS a JOIN conversations AS c ON c.pk = a.conversation
		WHERE NOT a.read AND NOT a.cleared`, user, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	channels := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		channels = append(channels, id)
	}
	return channels, rows.Err()
}

// markPosts notes what a person did with the items of channels' posts: those
// with these keys, or, with an item's place in the list, that one and every
// older one. It answers how many it was.
func (w *Writer) markPosts(user int64, keys []string, before int64, set func(read, cleared *any), at time.Time) (int64, error) {
	stmt, err := w.prepare(`SELECT key, conversation, ts, ifnull(actor, 0), read, cleared FROM ` + newPosts(false))
	if err != nil {
		return 0, err
	}
	rows, err := stmt.QueryContext(w.ctx, user, at.Unix())
	if err != nil {
		return 0, err
	}
	type post struct {
		key                     string
		conversation, ts, actor int64
		read, cleared           bool
	}
	posts := []post{}
	for rows.Next() {
		one := post{}
		if err := rows.Scan(&one.key, &one.conversation, &one.ts, &one.actor, &one.read, &one.cleared); err != nil {
			rows.Close()
			return 0, err
		}
		if slices.Contains(keys, one.key) || !one.cleared && one.ts <= before {
			posts = append(posts, one)
		}
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, one := range posts {
		var read, cleared, actor any
		if one.read {
			read = at.UnixMicro()
		}
		if one.cleared {
			cleared = at.UnixMicro()
		}
		if one.actor != 0 {
			actor = one.actor
		}
		set(&read, &cleared)
		if _, err := w.exec(`INSERT INTO activity (user, kind, conversation, ts, actor, detail, created_at, key, read_at, cleared_at) VALUES (?, ?, ?, ?, ?, '{}', ?, ?, ?, ?)
			ON CONFLICT (user, key) WHERE key != '' DO UPDATE SET ts = excluded.ts, actor = excluded.actor, created_at = excluded.created_at,
				read_at = excluded.read_at, cleared_at = excluded.cleared_at`,
			user, ActivityAllPosts, one.conversation, one.ts, actor, one.ts, one.key, read, cleared); err != nil {
			return 0, err
		}
	}
	return int64(len(posts)), nil
}

// ActivityMore is what the list says of an item beside it: how many messages of
// its conversation or its thread wait unread — 1 of an unread item about one
// message —, and what its person wrote there since, the first of it.
type ActivityMore struct {
	Unread     int
	AnsweredTS int64
	Answered   string
}

// ActivityMore reads an item's.
func (store *Store) ActivityMore(ctx context.Context, user int64, item Activity) (ActivityMore, error) {
	more := ActivityMore{}
	if !item.Read {
		more.Unread = 1
	}
	if item.Conversation == 0 || item.TS == 0 || item.Kind == ActivityReaction {
		return more, nil
	}
	place, args := "lane = 0", []any{item.Conversation, item.TS, user}
	if item.ThreadTS != 0 && item.ThreadTS != item.TS {
		place, args = "thread_ts = ?4 AND ts != thread_ts", append(args, item.ThreadTS)
	}
	err := store.db.QueryRowContext(ctx, `SELECT ts, substr(text, 1, 200) FROM messages INDEXED BY messages_writer
		WHERE user = ?3 AND conversation = ?1 AND ts > ?2 AND deleted_at IS NULL AND subtype IN ('', 'thread_broadcast') AND `+place+` ORDER BY ts LIMIT 1`, args...).
		Scan(&more.AnsweredTS, &more.Answered)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return more, err
	}
	if item.Read {
		return more, nil
	}
	count := ""
	switch item.Kind {
	case ActivityDM, ActivityAllPosts:
		count, args = `SELECT count(*) FROM messages INDEXED BY messages_channel WHERE conversation = ?1 AND lane = 0 AND deleted_at IS NULL AND user IS NOT ?2
			AND subtype IN ('', 'thread_broadcast', 'bot_message', 'huddle_thread')
			AND ts > ifnull((SELECT last_read FROM conversation_members WHERE conversation = ?1 AND user = ?2), 0)`, []any{item.Conversation, user}
	case ActivityThread:
		count, args = `SELECT count(*) FROM messages INDEXED BY messages_thread WHERE conversation = ?1 AND thread_ts = ?3 AND ts != thread_ts AND deleted_at IS NULL AND user IS NOT ?2
			AND ts > max(ifnull((SELECT last_read FROM thread_subscriptions WHERE user = ?2 AND conversation = ?1 AND thread_ts = ?3), 0),
				ifnull((SELECT max(ts) FROM messages INDEXED BY messages_writer WHERE user = ?2 AND conversation = ?1 AND thread_ts = ?3 AND ts < ?4), 0))`,
			[]any{item.Conversation, user, item.ThreadTS, item.TS}
	default:
		return more, nil
	}
	var waiting int
	if err := store.db.QueryRowContext(ctx, count, args...).Scan(&waiting); err != nil {
		return more, err
	}
	more.Unread = max(1, waiting)
	return more, nil
}
