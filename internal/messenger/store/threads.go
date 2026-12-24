package store

import (
	"context"
	"encoding/json"
	"time"
)

// The threads a person follows: those they began or replied in, were named
// in, or chose to — one, or every one of a conversation —, less those they
// stopped following.

// What thread_subscriptions says of a person and a thread: they stopped
// following it, follow it, or have only read it.
const (
	threadLeft     = 0
	threadFollowed = 1
	threadOnlyRead = 2
)

// FollowThread has a person follow a thread, or stop; asked is whether they
// chose to — being named in a thread they stopped following doesn't have
// them follow it again.
func (w *Writer) FollowThread(user, conversation, thread int64, follow, asked bool, at time.Time) error {
	to := threadLeft
	if follow {
		to = threadFollowed
	}
	_, err := w.exec(`INSERT INTO thread_subscriptions (user, conversation, thread_ts, subscribed, updated_at) VALUES (?1, ?2, ?3, ?4, ?5)
		ON CONFLICT (user, conversation, thread_ts) DO UPDATE SET subscribed = ?4, updated_at = ?5 WHERE ?6 OR subscribed = ?7`,
		user, conversation, thread, to, at.Unix(), asked, threadOnlyRead)
	return err
}

// followEveryThread has whoever follows every thread of a conversation
// follow this one, as someone else replies in it; but for those who stopped
// following it.
func (w *Writer) followEveryThread(conversation, thread, sender int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO thread_subscriptions (user, conversation, thread_ts, subscribed, updated_at)
		SELECT cm.user, cm.conversation, ?2, ?5, ?4 FROM conversation_members AS cm INDEXED BY conversation_members_followers
		WHERE cm.conversation = ?1 AND cm.follow_threads = 1 AND cm.user != ?3
		ON CONFLICT (user, conversation, thread_ts) DO UPDATE SET subscribed = ?5, updated_at = ?4 WHERE subscribed = ?6`,
		conversation, thread, sender, at.Unix(), threadFollowed, threadOnlyRead)
	return err
}

// Follows says whether a person follows a thread: one they began, before its
// first reply too (its writer hears of it), or replied in, unless they said
// otherwise.
func (store *Store) Follows(ctx context.Context, user, conversation, thread int64) (bool, error) {
	follows, err := store.FollowsAll(ctx, user, conversation, []int64{thread})
	return follows[thread], err
}

// FollowsAll says, as Follows, whether a person follows each of a
// conversation's threads, by the thread's time.
func (store *Store) FollowsAll(ctx context.Context, user, conversation int64, threads []int64) (map[int64]bool, error) {
	follows := map[int64]bool{}
	if len(threads) == 0 {
		return follows, nil
	}
	listed, err := json.Marshal(threads)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT t.value, CASE ifnull(s.subscribed, 2)
		WHEN 0 THEN 0 WHEN 1 THEN 1 ELSE EXISTS (SELECT 1 FROM messages WHERE conversation = ?2 AND ts = t.value AND user = ?1)
			OR EXISTS (SELECT 1 FROM messages WHERE conversation = ?2 AND thread_ts = t.value AND user = ?1 AND deleted_at IS NULL) END
		FROM json_each(?3) AS t LEFT JOIN thread_subscriptions AS s ON s.user = ?1 AND s.conversation = ?2 AND s.thread_ts = t.value`,
		user, conversation, string(listed))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var thread int64
		var one bool
		if err := rows.Scan(&thread, &one); err != nil {
			return nil, err
		}
		follows[thread] = one
	}
	return follows, rows.Err()
}

// ThreadWaiting is how far a person has read a thread, and how many of its
// replies wait for them: none where nothing of it is unread among their
// activity.
type ThreadWaiting struct {
	Read   int64
	Unread int
}

// ThreadsWaiting are a person's of a conversation's threads, by the thread's time.
func (store *Store) ThreadsWaiting(ctx context.Context, user, conversation int64, threads []int64) (map[int64]ThreadWaiting, error) {
	waiting := map[int64]ThreadWaiting{}
	if len(threads) == 0 {
		return waiting, nil
	}
	listed, err := json.Marshal(threads)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT t.value, ifnull(s.last_read, 0), CASE WHEN EXISTS (SELECT 1 FROM activity INDEXED BY activity_place
				WHERE user = ?1 AND conversation = ?2 AND thread_ts = t.value AND read_at IS NULL AND cleared_at IS NULL AND kind IN ('thread_v2', 'at_user', 'at_channel', 'at_everyone', 'keyword'))
			THEN (SELECT count(*) FROM messages WHERE conversation = ?2 AND thread_ts = t.value AND ts != t.value AND ts > ifnull(s.last_read, 0) AND user != ?1 AND deleted_at IS NULL) ELSE 0 END
		FROM json_each(?3) AS t LEFT JOIN thread_subscriptions AS s ON s.user = ?1 AND s.conversation = ?2 AND s.thread_ts = t.value`,
		user, conversation, string(listed))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var thread int64
		one := ThreadWaiting{}
		if err := rows.Scan(&thread, &one.Read, &one.Unread); err != nil {
			return nil, err
		}
		waiting[thread] = one
	}
	return waiting, rows.Err()
}

// FollowedThread is one of them: where it is, how far its person read it, and
// whether something in it still waits for them, as their activity says.
type FollowedThread struct {
	Conversation, Thread int64
	Latest, Read         int64
	Unread               bool
}

// ThreadsBefore is where a page of someone's threads goes on from: after the
// one with this latest reply, among the unread ones or, those all given, the rest.
type ThreadsBefore struct {
	Unread bool
	Latest int64
}

// FollowedThreads are a person's, those with something unread before the rest,
// each lot by its latest reply, the newest first, from a place on; what is
// said with an app one talks with is had there alone.
func (store *Store) FollowedThreads(ctx context.Context, user int64, before ThreadsBefore, limit int) ([]FollowedThread, error) {
	rows, err := store.db.QueryContext(ctx, `WITH mine AS (
			SELECT DISTINCT conversation, thread_ts FROM messages INDEXED BY messages_sender WHERE user = ?1 AND thread_ts IS NOT NULL AND deleted_at IS NULL
			UNION SELECT conversation, thread_ts FROM thread_subscriptions WHERE user = ?1 AND subscribed = 1),
		waiting AS MATERIALIZED (SELECT DISTINCT conversation, thread_ts FROM activity WHERE user = ?1 AND read_at IS NULL AND cleared_at IS NULL
			AND thread_ts IS NOT NULL AND kind IN ('thread_v2', 'at_user', 'at_channel', 'at_everyone', 'keyword')),
		followed AS (SELECT m.conversation, m.ts, m.latest_reply, ifnull(s.last_read, 0) AS last_read,
				EXISTS (SELECT 1 FROM waiting AS a WHERE a.conversation = m.conversation AND a.thread_ts = m.ts) AS unread
			FROM mine JOIN messages AS m ON m.conversation = mine.conversation AND m.ts = mine.thread_ts
			JOIN conversation_members AS cm ON cm.conversation = m.conversation AND cm.user = ?1
			LEFT JOIN thread_subscriptions AS s ON s.user = ?1 AND s.conversation = m.conversation AND s.thread_ts = m.ts
			WHERE m.reply_count > 0 AND m.subtype != 'assistant_app_thread' AND ifnull(s.subscribed, 2) != 0)
		SELECT conversation, ts, latest_reply, last_read, unread FROM followed
		WHERE unread < ?2 OR unread = ?2 AND latest_reply < ?3
		ORDER BY unread DESC, latest_reply DESC LIMIT ?4`, user, before.Unread, before.Latest, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	threads := []FollowedThread{}
	for rows.Next() {
		one := FollowedThread{}
		if err := rows.Scan(&one.Conversation, &one.Thread, &one.Latest, &one.Read, &one.Unread); err != nil {
			return nil, err
		}
		threads = append(threads, one)
	}
	return threads, rows.Err()
}

// LastReplies are the latest of a thread's replies, the oldest of them
// first.
func (store *Store) LastReplies(ctx context.Context, conversation, thread int64, limit int) ([]Stored, error) {
	page, err := store.pageOf(ctx, conversation, `m.conversation = ? AND m.thread_ts = ? AND m.ts != m.thread_ts AND m.deleted_at IS NULL ORDER BY m.ts DESC LIMIT ?`, conversation, thread, limit)
	for i, j := 0, len(page)-1; i < j; i, j = i+1, j-1 {
		page[i], page[j] = page[j], page[i]
	}
	return page, err
}

// UnreadThreads says whether a thread a person follows has what they haven't
// read: an item of theirs of one that is unread.
func (store *Store) UnreadThreads(ctx context.Context, user int64) (bool, error) {
	var waits bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM activity AS a WHERE a.user = ? AND a.read_at IS NULL AND a.cleared_at IS NULL AND a.thread_ts IS NOT NULL
		AND a.kind IN ('thread_v2', 'at_user') AND `+activityVisible+`)`, user).Scan(&waits)
	return waits, err
}
