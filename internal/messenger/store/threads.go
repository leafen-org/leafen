package store

import (
	"context"
	"encoding/json"
	"time"
)

// The threads a person follows: those they began or replied in, were named
// in, or chose to, less those they stopped following.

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

// Follows says whether a person follows a thread: one they began, before its
// first reply too (they hear of it, as Slack's writer does), or replied in,
// unless they said otherwise.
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

// FollowedThread is one of them: where it is, how far its person read it.
type FollowedThread struct {
	Conversation, Thread int64
	Latest, Read         int64
}

// FollowedThreads are a person's, the one with the latest reply first, from
// before a time on; what is said with an app one talks with is had there
// alone.
func (store *Store) FollowedThreads(ctx context.Context, user, before int64, limit int) ([]FollowedThread, error) {
	rows, err := store.db.QueryContext(ctx, `WITH mine AS (
			SELECT DISTINCT conversation, thread_ts FROM messages INDEXED BY messages_sender WHERE user = ?1 AND thread_ts IS NOT NULL AND deleted_at IS NULL
			UNION SELECT conversation, thread_ts FROM thread_subscriptions WHERE user = ?1 AND subscribed = 1)
		SELECT m.conversation, m.ts, m.latest_reply, ifnull(s.last_read, 0)
		FROM mine JOIN messages AS m ON m.conversation = mine.conversation AND m.ts = mine.thread_ts
		JOIN conversation_members AS cm ON cm.conversation = m.conversation AND cm.user = ?1
		LEFT JOIN thread_subscriptions AS s ON s.user = ?1 AND s.conversation = m.conversation AND s.thread_ts = m.ts
		WHERE m.reply_count > 0 AND m.subtype != 'assistant_app_thread' AND m.latest_reply < ?2 AND ifnull(s.subscribed, 2) != 0
		ORDER BY m.latest_reply DESC LIMIT ?3`, user, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	threads := []FollowedThread{}
	for rows.Next() {
		one := FollowedThread{}
		if err := rows.Scan(&one.Conversation, &one.Thread, &one.Latest, &one.Read); err != nil {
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
