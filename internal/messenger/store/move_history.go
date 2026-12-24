package store

// MoveHistory moves a direct message's history from a time on into another
// conversation, as people are added with its history: each message whose thread
// began then or later — the whole thread — leaves from and stands in to, at its
// own time, with everything kept of it there (its edits, reactions, pins,
// saves, files shared in it, reminders, to-dos, subscriptions to its thread,
// drafts and scheduled replies in it, the drafts it is to be forwarded with,
// what the activity said of it, a past huddle's record) — but the line telling the one who invited someone that they
// came, theirs alone. A thread one of whose messages to already has a message
// at the same time stays where it is, whole. Who was in from and read it there
// has read it in to as well. How many messages moved, 0 for none.
func (w *Writer) MoveHistory(from, to, since int64) (int64, error) {
	// The rows that name a message move before the message itself.
	if _, err := w.exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
		return 0, err
	}
	if _, err := w.exec(`CREATE TEMP TABLE IF NOT EXISTS moving_messages (ts INTEGER PRIMARY KEY)`); err != nil {
		return 0, err
	}
	if _, err := w.exec(`DELETE FROM temp.moving_messages`); err != nil {
		return 0, err
	}
	picked, err := w.exec(`INSERT INTO temp.moving_messages (ts)
		SELECT m.ts FROM messages AS m WHERE m.conversation = ?1 AND ifnull(m.thread_ts, m.ts) >= ?3
		AND m.subtype != 'joiner_notification_for_inviter'
		AND ifnull(m.thread_ts, m.ts) NOT IN (SELECT ifnull(here.thread_ts, here.ts) FROM messages AS here
			JOIN messages AS there ON there.conversation = ?2 AND there.ts = here.ts WHERE here.conversation = ?1)`, from, to, since)
	if err != nil {
		return 0, err
	}
	moved, err := picked.RowsAffected()
	if err != nil || moved == 0 {
		return 0, err
	}
	const by = ` SET conversation = ?2 WHERE conversation = ?1 AND `
	const ts = `ts IN (SELECT ts FROM temp.moving_messages)`
	const thread = `thread_ts IN (SELECT ts FROM temp.moving_messages)`
	for _, statement := range []string{
		`UPDATE message_edits` + by + ts, `UPDATE reactions` + by + ts, `UPDATE pins` + by + ts, `UPDATE saved_items` + by + ts,
		`UPDATE link_unfurls` + by + ts, `UPDATE file_shares` + by + ts, `UPDATE message_shares` + by + ts, `UPDATE reminders` + by + ts,
		`UPDATE waiting_forwards` + by + ts,
		`UPDATE todos` + by + ts, `UPDATE notice_spreads` + by + ts, `UPDATE dlp_alerts` + by + ts, `UPDATE dlp_waiting` + by + ts,
		`UPDATE open_streams` + by + ts, `UPDATE stream_pieces` + by + ts, `UPDATE calls` + by + ts + ` AND ended_at IS NOT NULL`,
		`UPDATE activity` + by + `(` + ts + ` OR ` + thread + `)`, `UPDATE thread_subscriptions` + by + thread,
		`UPDATE drafts` + by + thread, `UPDATE scheduled_messages` + by + thread, `UPDATE messages` + by + ts,
	} {
		if _, err := w.exec(statement, from, to); err != nil {
			return 0, err
		}
	}
	// Each conversation stands at its newest message; each writer's "sent"
	// places in both are read again from what they hold now.
	for _, statement := range []string{
		`UPDATE conversations SET ts_high = max(ts_high, ifnull((SELECT max(ts) FROM messages WHERE conversation = conversations.pk), 0)),
			latest_ts = (SELECT max(ts) FROM messages WHERE conversation = conversations.pk AND lane = 0) WHERE pk IN (?1, ?2)`,
		`DELETE FROM sent_places WHERE conversation IN (?1, ?2)`,
		`INSERT INTO sent_places (user, conversation, thread_ts, latest_ts)
			SELECT user, conversation, CASE WHEN lane = 1 THEN thread_ts ELSE 0 END AS place, max(ts) FROM messages
			WHERE conversation IN (?1, ?2) AND user IS NOT NULL AND deleted_at IS NULL AND subtype IN ('', 'thread_broadcast')
			GROUP BY user, conversation, place`,
		`UPDATE conversation_members AS here SET last_read = max(here.last_read, min(ifnull((SELECT there.last_read FROM conversation_members AS there
			WHERE there.conversation = ?1 AND there.user = here.user), 0), (SELECT max(ts) FROM temp.moving_messages)))
			WHERE here.conversation = ?2`,
	} {
		if _, err := w.exec(statement, from, to); err != nil {
			return 0, err
		}
	}
	return moved, nil
}
