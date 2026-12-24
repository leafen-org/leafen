package store

// What a thread's first message says of its replies — how many there are,
// who wrote them, first to last, and the newest — as they come (countReply,
// post.go) and as one is deleted, whoever deletes it: its writer, an
// administrator, an app, the clean-up of what is past its time, an import
// taken back, the server a shared channel is kept by.

// uncountReply counts a deleted message no more on its thread's first
// message, where it was a reply: one fewer, the newest of those left, and its
// writer among those who replied only while another of theirs is left.
func (w *Writer) uncountReply(conversation, ts int64) error {
	_, err := w.exec(`UPDATE messages AS p SET reply_count = max(p.reply_count - 1, 0),
			latest_reply = iif(p.latest_reply = r.ts, (SELECT l.ts FROM messages AS l INDEXED BY messages_thread WHERE l.conversation = p.conversation AND l.thread_ts = p.ts
				AND l.ts != p.ts AND l.deleted_at IS NULL ORDER BY l.ts DESC LIMIT 1), p.latest_reply),
			reply_users = iif(r.user IS NULL OR p.reply_users IS NULL OR EXISTS (SELECT 1 FROM messages AS o INDEXED BY messages_thread WHERE o.conversation = p.conversation
				AND o.thread_ts = p.ts AND o.ts != p.ts AND o.user = r.user AND o.deleted_at IS NULL), p.reply_users,
				(SELECT json_group_array(value) FROM (SELECT value FROM json_each(p.reply_users) WHERE value != r.user ORDER BY key)))
		FROM messages AS r WHERE r.conversation = ?1 AND r.ts = ?2 AND r.thread_ts IS NOT NULL AND r.thread_ts != r.ts
			AND p.conversation = r.conversation AND p.ts = r.thread_ts`, conversation, ts)
	return err
}

// repliesLeft are a first message's replies that aren't deleted, r, by the
// index of threads.
const repliesLeft = `FROM messages AS r INDEXED BY messages_thread
		WHERE r.conversation = messages.conversation AND r.thread_ts = messages.ts AND r.ts != messages.ts AND r.deleted_at IS NULL`

// stepReplyCounts counts the replies again of each thread that says it has
// more than it does: until then one deleted was counted on.
const stepReplyCounts = `
UPDATE messages SET
	reply_count = (SELECT count(*) ` + repliesLeft + `),
	latest_reply = (SELECT max(r.ts) ` + repliesLeft + `),
	reply_users = (SELECT json_group_array(user) FROM (SELECT r.user ` + repliesLeft + ` AND r.user IS NOT NULL GROUP BY r.user ORDER BY min(r.ts)))
WHERE reply_count > 0 AND reply_count > (SELECT count(*) ` + repliesLeft + `);
`
