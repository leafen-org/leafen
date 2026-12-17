package store

// Reading and marking a person's activity: what a deleted message or a
// read conversation or thread takes away, marks by key, reminders that came
// due, a page of the list and how many are unread.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// dropActivityAt settles the items a deleted message was on top of. An item
// about that message alone goes; one that stands for several — a thread, a
// direct message, a channel someone hears every post of — turns to the one
// before it, unread while that one is, and goes when none is left.
func (w *Writer) dropActivityAt(conversation, ts int64) error {
	type item struct {
		id, user, thread int64
		kind             string
		unread           bool
	}
	stmt, err := w.prepare(`SELECT id, user, kind, ifnull(thread_ts, 0), read_at IS NULL FROM activity WHERE conversation = ? AND ts = ?`)
	if err != nil {
		return err
	}
	rows, err := stmt.QueryContext(w.ctx, conversation, ts)
	if err != nil {
		return err
	}
	items := []item{}
	for rows.Next() {
		one := item{}
		if err := rows.Scan(&one.id, &one.user, &one.kind, &one.thread, &one.unread); err != nil {
			rows.Close()
			return err
		}
		items = append(items, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, one := range items {
		w.noticeTo(one.user)
		var before, author sql.NullInt64
		var seen int64
		switch one.kind {
		case ActivityThread:
			err = w.row(`SELECT ts, user FROM messages INDEXED BY messages_thread WHERE conversation = ? AND thread_ts = ? AND ts < ? AND ts != thread_ts
				AND deleted_at IS NULL AND user IS NOT ? ORDER BY ts DESC LIMIT 1`, conversation, one.thread, ts, one.user).Scan(&before, &author)
			if err == nil {
				err = w.row(`SELECT ifnull((SELECT last_read FROM thread_subscriptions WHERE user = ? AND conversation = ? AND thread_ts = ?), 0)`,
					one.user, conversation, one.thread).Scan(&seen)
			}
		case ActivityDM, ActivityAllPosts:
			err = w.row(`SELECT ts, user FROM messages INDEXED BY messages_channel WHERE conversation = ? AND lane = 0 AND ts < ? AND deleted_at IS NULL
				AND subtype IN ('', 'thread_broadcast', 'bot_message') AND user IS NOT ? ORDER BY ts DESC LIMIT 1`, conversation, ts, one.user).Scan(&before, &author)
			if err == nil {
				err = w.row(`SELECT ifnull((SELECT last_read FROM conversation_members WHERE conversation = ? AND user = ?), 0)`,
					conversation, one.user).Scan(&seen)
			}
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		err = nil
		if !before.Valid {
			if _, err := w.exec(`DELETE FROM activity WHERE id = ?`, one.id); err != nil {
				return err
			}
			continue
		}
		read := any(nil)
		if !one.unread || before.Int64 <= seen {
			read = time.Now().UnixMicro()
		}
		if _, err := w.exec(`UPDATE activity SET ts = ?, actor = ?, created_at = ?, read_at = ? WHERE id = ?`,
			before.Int64, author, before.Int64, read, one.id); err != nil {
			return err
		}
	}
	return nil
}

// readActivityUpTo marks read what reading a conversation up to a message
// has seen: the items about its messages up to it, not those in threads.
func (w *Writer) readActivityUpTo(user, conversation, ts int64) error {
	result, err := w.exec(`UPDATE activity INDEXED BY activity_place SET read_at = ? WHERE user = ? AND conversation = ? AND read_at IS NULL
		AND kind IN ('at_user', 'at_channel', 'at_everyone', 'keyword', 'dm', 'channel_post') AND thread_ts IS NULL AND ts <= ?`,
		time.Now().UnixMicro(), user, conversation, ts)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed > 0 {
		w.noticeTo(user)
	}
	return nil
}

// MarkThreadRead notes how far a person has read a thread and marks read
// its items up to there.
func (w *Writer) MarkThreadRead(user, conversation, thread, ts int64, at time.Time) error {
	if _, err := w.exec(`INSERT INTO thread_subscriptions (user, conversation, thread_ts, subscribed, last_read, updated_at) VALUES (?, ?, ?, 2, ?, ?)
		ON CONFLICT (user, conversation, thread_ts) DO UPDATE SET last_read = max(last_read, excluded.last_read), updated_at = excluded.updated_at`,
		user, conversation, thread, ts, at.Unix()); err != nil {
		return err
	}
	result, err := w.exec(`UPDATE activity INDEXED BY activity_place SET read_at = ? WHERE user = ? AND conversation = ? AND thread_ts = ?
		AND read_at IS NULL AND ts <= ?`,
		at.UnixMicro(), user, conversation, thread, ts)
	if err != nil {
		return err
	}
	if err := w.noteDay(user, conversation, use{viewed: true}); err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed > 0 {
		w.noticeTo(user)
	}
	return nil
}

// MarkActivity marks a person's items by their keys: "read", "unread", or
// "clear" (off the list, read too); through, when set, clears that item and
// every older one.
func (w *Writer) MarkActivity(user int64, keys []string, how string, through string, at time.Time) error {
	now := at.UnixMicro()
	set := ""
	switch how {
	case "read":
		set = `read_at = ifnull(read_at, ?1)`
	case "unread":
		set = `read_at = NULL, cleared_at = NULL`
	case "clear":
		set = `cleared_at = ?1, read_at = ifnull(read_at, ?1)`
	default:
		return fmt.Errorf("messenger store: no such activity mark %q", how)
	}
	changed := int64(0)
	for _, key := range keys {
		result, err := w.exec(`UPDATE activity SET `+set+` WHERE user = ?2 AND key = ?3 AND key != ''`, now, user, key)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		changed += n
	}
	if through != "" {
		result, err := w.exec(`UPDATE activity SET `+set+` WHERE user = ?2 AND cleared_at IS NULL AND (created_at, id) <=
			(SELECT created_at, id FROM activity WHERE user = ?2 AND key = ?3 AND key != '')`, now, user, through)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		changed += n
	}
	if changed > 0 {
		w.noticeTo(user)
	}
	return nil
}

// DueReminder is a to-do whose reminder time has come.
type DueReminder struct {
	Todo  string
	User  int64
	DueAt int64
}

// DueReminders are the open to-dos whose reminder time came and that nobody
// was reminded of for that time yet.
func (store *Store) DueReminders(ctx context.Context, now time.Time) ([]DueReminder, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT t.id, t.user, t.due_at FROM todos AS t
		WHERE t.status = 'open' AND t.due_at IS NOT NULL AND t.reminded_for IS NOT t.due_at AND t.due_at <= ?`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := []DueReminder{}
	for rows.Next() {
		one := DueReminder{}
		if err := rows.Scan(&one.Todo, &one.User, &one.DueAt); err != nil {
			return nil, err
		}
		due = append(due, one)
	}
	return due, rows.Err()
}

// Remind puts a due to-do's reminder on its person's activity, at its due
// time.
func (w *Writer) Remind(due DueReminder) error {
	detail, err := json.Marshal(map[string]any{"todo": due.Todo, "due": due.DueAt})
	if err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE todos SET reminded_for = ? WHERE id = ?`, due.DueAt, due.Todo); err != nil {
		return err
	}
	return w.putActivity(due.User, Activity{Key: "todo:" + due.Todo, Kind: ActivityReminder, Detail: string(detail),
		At: due.DueAt * 1_000_000})
}

// activityVisible keeps a person's items about conversations they are in
// (reminders stay with them wherever their message is), but not the kinds
// they chose not to see there: direct messages, channels set to every new
// post, to-dos' reminders (activity_dms, activity_all_posts, activity_todos
// "0").
const activityVisible = `(a.kind = 'reminder' OR a.conversation IS NULL OR EXISTS
	(SELECT 1 FROM conversation_members AS cm WHERE cm.conversation = a.conversation AND cm.user = a.user))
	AND NOT EXISTS (SELECT 1 FROM user_prefs AS up WHERE up.user = a.user AND up.value = '0' AND up.key =
		CASE a.kind WHEN 'dm' THEN 'activity_dms' WHEN 'channel_post' THEN 'activity_all_posts' WHEN 'reminder' THEN 'activity_todos' END)`

// ActivityPage is a page of a person's activity, newest first, and whether
// older ones follow.
func (store *Store) ActivityPage(ctx context.Context, user int64, query ActivityQuery) ([]Activity, bool, error) {
	where := []string{"a.user = ?", activityVisible}
	args := []any{user}
	if query.Cleared {
		where = append(where, "a.cleared_at IS NOT NULL")
	} else {
		where = append(where, "a.cleared_at IS NULL")
	}
	if query.UnreadOnly {
		where = append(where, "a.read_at IS NULL")
	}
	if len(query.Kinds) > 0 {
		where = append(where, "a.kind IN (?"+strings.Repeat(", ?", len(query.Kinds)-1)+")")
		for _, kind := range query.Kinds {
			args = append(args, kind)
		}
	}
	if query.BeforeAt != 0 {
		where = append(where, "(a.created_at < ? OR (a.created_at = ? AND a.id < ?))")
		args = append(args, query.BeforeAt, query.BeforeAt, query.BeforeID)
	}
	limit := query.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	args = append(args, limit+1)
	rows, err := store.db.QueryContext(ctx, `SELECT a.id, a.key, a.kind, ifnull(a.conversation, 0), ifnull(a.ts, 0),
		ifnull(a.thread_ts, 0), ifnull(a.actor, 0), a.detail, a.created_at, a.read_at IS NOT NULL, a.cleared_at IS NOT NULL
		FROM activity AS a WHERE `+strings.Join(where, " AND ")+` ORDER BY a.created_at DESC, a.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	page := []Activity{}
	for rows.Next() {
		item := Activity{}
		if err := rows.Scan(&item.ID, &item.Key, &item.Kind, &item.Conversation, &item.TS, &item.ThreadTS, &item.Actor,
			&item.Detail, &item.At, &item.Read, &item.Cleared); err != nil {
			return nil, false, err
		}
		page = append(page, item)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(page) > limit
	if more {
		page = page[:limit]
	}
	return page, more, nil
}

// UnreadActivity is how many of a person's items on their list are unread,
// as the badge counts them: reactions to their messages are on the list but
// never badge, as Slack's.
func (store *Store) UnreadActivity(ctx context.Context, user int64) (int, error) {
	var count int
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM activity AS a
		WHERE a.user = ? AND a.read_at IS NULL AND a.cleared_at IS NULL AND a.kind != '`+ActivityReaction+`' AND `+activityVisible, user).Scan(&count)
	return count, err
}

// AccountsOf are the accounts of people by their keys.
func (store *Store) AccountsOf(ctx context.Context, users []int64) (map[int64]string, error) {
	accounts := map[int64]string{}
	rows, err := store.db.QueryContext(ctx, `SELECT u.pk, u.account_id FROM json_each(?) AS wanted CROSS JOIN users AS u ON u.pk = wanted.value
		WHERE u.account_id IS NOT NULL`, numberList(users))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var user int64
		var account string
		if err := rows.Scan(&user, &account); err != nil {
			return nil, err
		}
		accounts[user] = account
	}
	return accounts, rows.Err()
}

// ActivityCursor writes a page's cursor: where the next page starts.
func ActivityCursor(item Activity) string {
	return strconv.FormatInt(item.At, 10) + "-" + strconv.FormatInt(item.ID, 10)
}

// ParseActivityCursor reads a cursor ActivityCursor wrote.
func ParseActivityCursor(cursor string) (int64, int64, bool) {
	at, id, found := strings.Cut(cursor, "-")
	if !found {
		return 0, 0, false
	}
	atValue, err1 := strconv.ParseInt(at, 10, 64)
	idValue, err2 := strconv.ParseInt(id, 10, 64)
	return atValue, idValue, err1 == nil && err2 == nil && atValue > 0 && idValue > 0
}
