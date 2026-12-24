package store

// Reading and marking a person's activity: what a deleted message or a
// read conversation or thread takes away, marks by key, reminders that came
// due, a page of the list and how many are unread.

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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

// MarkActivity marks a person's items by their keys: "read", "unread",
// "clear" (off the list, read too) or "restore" (on it again, read); through,
// when set, clears that item and every older one.
func (w *Writer) MarkActivity(user int64, keys []string, how string, through string, at time.Time) error {
	now := at.UnixMicro()
	set := ""
	var posts func(read, cleared *any)
	seen := func(read *any) {
		if *read == nil {
			*read = now
		}
	}
	switch how {
	case "read":
		set = `read_at = ifnull(read_at, ?1)`
		posts = func(read, _ *any) { seen(read) }
	case "unread":
		set = `read_at = NULL, cleared_at = NULL`
		posts = func(read, cleared *any) { *read, *cleared = nil, nil }
	case "clear":
		set = `cleared_at = ?1, read_at = ifnull(read_at, ?1)`
		posts = func(read, cleared *any) { seen(read); *cleared = now }
	case "restore":
		set = `cleared_at = NULL, read_at = ifnull(read_at, ?1)`
		posts = func(read, cleared *any) { seen(read); *cleared = nil }
	default:
		return fmt.Errorf("messenger store: no such activity mark %q", how)
	}
	changed, before := int64(0), int64(0)
	ofPosts := []string{}
	for _, key := range keys {
		if strings.HasPrefix(key, postsPrefix) {
			ofPosts = append(ofPosts, key)
			continue
		}
		result, err := w.exec(`UPDATE activity SET `+set+` WHERE user = ?2 AND key = ?3 AND key != ''`, now, user, key)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		changed += n
	}
	if through != "" {
		var err error
		if before, err = w.placeOf(user, through, at); err != nil {
			return err
		}
		result, err := w.exec(`UPDATE activity SET `+set+` WHERE user = ?2 AND cleared_at IS NULL AND kind != 'channel_post' AND created_at <= ?3`, now, user, before)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		changed += n
	}
	if len(ofPosts) > 0 || before > 0 {
		n, err := w.markPosts(user, ofPosts, before, posts, at)
		if err != nil {
			return err
		}
		changed += n
	}
	if changed > 0 {
		w.noticeTo(user)
	}
	return nil
}

// placeOf is an item's place in its person's list, 0 for one that isn't there.
func (w *Writer) placeOf(user int64, key string, now time.Time) (int64, error) {
	from, args := `activity WHERE user = ?1 AND key = ?2 AND key != ''`, []any{user, key}
	if strings.HasPrefix(key, postsPrefix) {
		from, args = newPosts(false)+` WHERE key = ?3`, []any{user, now.Unix(), key}
	}
	var at int64
	err := w.row(`SELECT created_at FROM `+from, args...).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return at, err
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
// they chose not to see there: direct messages, to-dos' reminders
// (activity_dms, activity_todos "0"). Channels' posts are newPosts' to say.
const activityVisible = `a.kind != 'channel_post' AND (a.kind = 'reminder' OR a.conversation IS NULL OR EXISTS
	(SELECT 1 FROM conversation_members AS cm WHERE cm.conversation = a.conversation AND cm.user = a.user))
	AND NOT EXISTS (SELECT 1 FROM user_prefs AS up WHERE up.user = a.user AND up.value = '0' AND up.key =
		CASE a.kind WHEN 'dm' THEN 'activity_dms' WHEN 'reminder' THEN 'activity_todos' END)`

// picks adds what a query asks of an item's kind, its writer and its place to
// a statement's conditions, for a table of items named a.
func (query ActivityQuery) picks(where []string, args []any) ([]string, []any) {
	arg := func(value any) string {
		args = append(args, value)
		return "?" + strconv.Itoa(len(args))
	}
	const byApp = `EXISTS (SELECT 1 FROM users AS w WHERE w.pk = a.actor AND w.kind = 'bot')`
	if len(query.Kinds) > 0 {
		kinds := []string{}
		for _, kind := range query.Kinds {
			switch kind {
			case ActivityDM:
				kinds = append(kinds, "a.kind = 'dm' AND NOT "+byApp)
			case ActivityApp:
				kinds = append(kinds, "a.kind = 'dm' AND "+byApp)
			default:
				kinds = append(kinds, "a.kind = "+arg(kind))
			}
		}
		where = append(where, "("+strings.Join(kinds, " OR ")+")")
	}
	switch query.From {
	case "people":
		where = append(where, "NOT "+byApp)
	case "apps":
		where = append(where, byApp)
	}
	if query.VIPs {
		where = append(where, `EXISTS (SELECT 1 FROM user_prefs AS p, users AS w WHERE p.user = ?1 AND p.key = 'vip_users' AND w.pk = a.actor
			AND instr(',' || p.value || ',', ',' || w.id || ',') > 0)`)
	}
	if len(query.Channels) > 0 {
		where = append(where, "a.conversation IN (SELECT c.pk FROM conversations AS c WHERE instr(','||"+arg(strings.Join(query.Channels, ","))+"||',', ',' || c.id || ',') > 0)")
	}
	if query.BeforeAt != 0 {
		at := arg(query.BeforeAt)
		where = append(where, "(a.created_at < "+at+" OR (a.created_at = "+at+" AND a.id < "+arg(query.BeforeID)+"))")
	}
	return where, args
}

// ActivityPage is a page of a person's activity, newest first, and whether
// older ones follow.
func (store *Store) ActivityPage(ctx context.Context, user int64, query ActivityQuery, now time.Time) ([]Activity, bool, error) {
	where, args := query.picks([]string{"a.user = ?1", store.activityShown(), "a.cleared_at IS " + map[bool]string{true: "NOT NULL", false: "NULL"}[query.Cleared]}, []any{user})
	if query.UnreadOnly {
		where = append(where, "a.read_at IS NULL")
	}
	limit := query.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	args = append(args, limit+1)
	rows, err := store.db.QueryContext(ctx, `SELECT a.id, a.key, a.kind, ifnull(a.conversation, 0), ifnull(a.ts, 0),
		ifnull(a.thread_ts, 0), ifnull(a.actor, 0), a.detail, a.created_at, a.read_at IS NOT NULL, a.cleared_at IS NOT NULL
		FROM activity AS a WHERE `+strings.Join(where, " AND ")+` ORDER BY a.created_at DESC, a.id DESC LIMIT ?`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, false, err
	}
	page, err := scanActivity(rows)
	if err != nil {
		return nil, false, err
	}
	posts, err := store.postsPage(ctx, user, query, now, limit+1)
	if err != nil {
		return nil, false, err
	}
	if page = append(page, posts...); len(posts) > 0 {
		slices.SortFunc(page, func(a, b Activity) int { return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(b.ID, a.ID)) })
	}
	more := len(page) > limit
	if more {
		page = page[:limit]
	}
	return page, more, nil
}

// UnreadCalls is how many of a person's items on their list are unread, the
// posts of channels they hear every post of left out: reactions to their
// messages are on the list but never badge.
func (store *Store) UnreadCalls(ctx context.Context, user int64) (int, error) {
	var count int
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM activity AS a
		WHERE a.user = ? AND a.read_at IS NULL AND a.cleared_at IS NULL AND a.kind != '`+ActivityReaction+`' AND `+store.activityShown(), user).Scan(&count)
	return count, err
}

// UnreadActivity is how many of a person's items are unread, as the badge
// counts them: what calls on them, and each channel with new posts they hear of.
func (store *Store) UnreadActivity(ctx context.Context, user int64, now time.Time) (int, error) {
	count, err := store.UnreadCalls(ctx, user)
	if err != nil {
		return 0, err
	}
	posts, err := store.UnreadPosts(ctx, user, now)
	return count + len(posts), err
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
	return atValue, idValue, err1 == nil && err2 == nil && atValue > 0 && idValue != 0
}
