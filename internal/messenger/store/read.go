package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// Stored is a message as the file has it.
type Stored struct {
	ID           int64
	Conversation int64
	TS           int64
	ThreadTS     int64
	User         int64
	Bot          string
	Subtype      string
	Text         string
	Blocks       string
	ClientMsgID  string
	ReplyCount   int
	ReplyUsers   []int64
	LatestReply  int64
	Broadcast    bool
	Marks        int
	EditedTS     int64
	// EditedBy is who edited it last, 0 where that isn't known.
	EditedBy int64
	// ParentUser is who wrote a reply's thread's parent, 0 for any other.
	ParentUser int64
	Deleted    bool
	Metadata   string
	// Attachments are its attachments as JSON — a forwarded message's original
	// — "" for none.
	Attachments string
	// Reactions are its reactions, each emoji's people in the order they
	// reacted, when the read gathers them.
	Reactions []Reaction
	// Files are the files on it, in the order they were shared, when the
	// read gathers them.
	Files []File
}

// Reaction is one emoji's reactions to a message.
type Reaction struct {
	Name  string
	Users []int64
}

const storedColumns = `m.id, m.conversation, m.ts, ifnull(m.thread_ts, 0), ifnull(m.user, 0), ifnull(m.bot, ''), m.subtype,
	m.text, ifnull(m.blocks, ''), ifnull(m.client_msg_id, ''), m.reply_count, ifnull(m.reply_users, ''),
	ifnull(m.latest_reply, 0), m.reply_broadcast, m.marks, ifnull(m.edited_ts, 0), ifnull(m.edited_by, 0),
	CASE WHEN m.thread_ts != m.ts THEN ifnull((SELECT parent.user FROM messages AS parent WHERE parent.conversation = m.conversation AND parent.ts = m.thread_ts), 0) ELSE 0 END,
	m.deleted_at IS NOT NULL, ifnull(m.metadata, ''), ifnull(m.attachments, '')`

// previewColumns are storedColumns as a line of a list of conversations
// reads a message: its first letters (as many as ?1 says), and none of its
// blocks, cards or the payloads its metadata carries — an app's event, a
// huddle's room, an assistant thread's context —, which could be any size,
// read for none of them to be shown.
const previewColumns = `m.id, m.conversation, m.ts, ifnull(m.thread_ts, 0), ifnull(m.user, 0), ifnull(m.bot, ''), m.subtype,
	substr(m.text, 1, ?1), '', ifnull(m.client_msg_id, ''), m.reply_count, ifnull(m.reply_users, ''),
	ifnull(m.latest_reply, 0), m.reply_broadcast, m.marks, ifnull(m.edited_ts, 0), ifnull(m.edited_by, 0),
	CASE WHEN m.thread_ts != m.ts THEN ifnull((SELECT parent.user FROM messages AS parent WHERE parent.conversation = m.conversation AND parent.ts = m.thread_ts), 0) ELSE 0 END,
	m.deleted_at IS NOT NULL,
	CASE WHEN json_valid(m.metadata) THEN json_remove(m.metadata, '$.event', '$.room', '$.assistant') ELSE '' END, ''`

// storedFields are where a row of storedColumns goes, in their order — one
// list for every read of messages, whatever it reads beside them; repliers
// takes the repliers' JSON for keepRepliers.
func storedFields(message *Stored, repliers *string) []any {
	return []any{&message.ID, &message.Conversation, &message.TS, &message.ThreadTS, &message.User, &message.Bot,
		&message.Subtype, &message.Text, &message.Blocks, &message.ClientMsgID, &message.ReplyCount, repliers,
		&message.LatestReply, &message.Broadcast, &message.Marks, &message.EditedTS, &message.EditedBy, &message.ParentUser,
		&message.Deleted, &message.Metadata, &message.Attachments}
}

// keepRepliers puts the repliers read beside a message on it.
func keepRepliers(message *Stored, repliers string) error {
	if repliers == "" {
		return nil
	}
	return json.Unmarshal([]byte(repliers), &message.ReplyUsers)
}

func scanStored(rows *sql.Rows) (Stored, error) {
	message := Stored{}
	var repliers string
	if err := rows.Scan(storedFields(&message, &repliers)...); err != nil {
		return message, err
	}
	return message, keepRepliers(&message, repliers)
}

// Range bounds a page of History: the messages after After and before
// Before (0 for no bound), each bound taking a message at it too when its
// In says so, and FromOldest reading the oldest of them first — Slack's
// conversations.history given oldest but not latest, which reads on from
// a message — rather than the newest.
type Range struct {
	After, Before     int64
	AfterIn, BeforeIn bool
	FromOldest        bool
}

// History is a page of a conversation's view, newest first: the limit
// messages in the range nearest its newest end (or its oldest, reading
// from the oldest), with their reactions, and whether more are left
// beyond the page's far end. Opening a conversation reads its first page;
// scrolling up reads the next with the oldest time of the last; going to
// a message reads the messages up to it and those after it.
func (store *Store) History(ctx context.Context, conversation int64, bounds Range, limit int) ([]Stored, bool, error) {
	before, after := bounds.Before, bounds.After
	if before <= 0 {
		before = 1 << 62
	} else if bounds.BeforeIn {
		before++
	}
	if after > 0 && bounds.AfterIn {
		after--
	}
	order := "DESC"
	if bounds.FromOldest {
		order = "ASC"
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+` FROM messages AS m INDEXED BY messages_channel
		WHERE m.conversation = ? AND m.lane = 0 AND m.ts < ? AND m.ts > ? ORDER BY m.ts `+order+` LIMIT ?`,
		conversation, before, after, limit+1)
	if err != nil {
		return nil, false, err
	}
	page, more, err := collectPage(rows, limit)
	if err != nil {
		return nil, false, err
	}
	if bounds.FromOldest {
		slices.Reverse(page)
	}
	return page, more, store.gather(ctx, conversation, page)
}

// MessagesSaid is how many messages a conversation holds: those said in it,
// by people or apps, not their replies nor its lines of who came and went.
func (store *Store) MessagesSaid(ctx context.Context, conversation int64) (int, error) {
	var said int
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM messages AS m INDEXED BY messages_channel
		WHERE m.conversation = ? AND m.lane = 0 AND m.deleted_at IS NULL AND m.subtype IN ('', 'bot_message')`, conversation).Scan(&said)
	return said, err
}

// MessagesAt are a conversation's messages at some times, in no order,
// without what they carry beside their words.
func (store *Store) MessagesAt(ctx context.Context, conversation int64, times []int64) ([]Stored, error) {
	list, err := json.Marshal(times)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+` FROM messages AS m
		WHERE m.conversation = ? AND m.ts IN (SELECT value FROM json_each(?))`, conversation, string(list))
	if err != nil {
		return nil, err
	}
	return collect(rows)
}

// Around are what was said before and after a message, at most some of each,
// the oldest first: in its thread when thread isn't 0, else among its
// conversation's own messages.
func (store *Store) Around(ctx context.Context, conversation, thread, ts int64, most int) (before, after []Stored, err error) {
	from, args := `messages AS m INDEXED BY messages_channel WHERE m.conversation = ? AND m.lane = 0`, []any{conversation}
	if thread != 0 {
		from, args = `messages AS m INDEXED BY messages_thread WHERE m.conversation = ? AND m.thread_ts = ?`, []any{conversation, thread}
	}
	read := func(side, order string) ([]Stored, error) {
		rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+` FROM `+from+` AND m.ts `+side+` ? AND m.deleted_at IS NULL
			AND m.subtype IN ('', 'thread_broadcast', 'bot_message') ORDER BY m.ts `+order+` LIMIT ?`, append(slices.Clone(args), ts, most)...)
		if err != nil {
			return nil, err
		}
		return collect(rows)
	}
	if before, err = read("<", "DESC"); err != nil {
		return nil, nil, err
	}
	slices.Reverse(before)
	after, err = read(">", "ASC")
	return before, after, err
}

func collect(rows *sql.Rows) ([]Stored, error) {
	defer rows.Close()
	page := []Stored{}
	for rows.Next() {
		message, err := scanStored(rows)
		if err != nil {
			return nil, err
		}
		page = append(page, message)
	}
	return page, rows.Err()
}

// pageBytes is about how much the messages of one page say at most: their
// words, blocks, cards and metadata. A page of as many as may be asked for,
// each as large as one may be, would be most of a gigabyte.
const pageBytes = 4 << 20

// collectPage is a page of messages, at most limit of them and no more than
// pageBytes — but always one, however large —, and whether the rows held
// more: such a page is short of its limit with more after it, as the Web API's
// may be.
func collectPage(rows *sql.Rows, limit int) ([]Stored, bool, error) {
	defer rows.Close()
	page, size := []Stored{}, 0
	for rows.Next() {
		if len(page) == limit {
			return page, true, nil
		}
		message, err := scanStored(rows)
		if err != nil {
			return nil, false, err
		}
		size += len(message.Text) + len(message.Blocks) + len(message.Attachments) + len(message.Metadata)
		if size > pageBytes && len(page) > 0 {
			return page, true, nil
		}
		page = append(page, message)
	}
	return page, false, rows.Err()
}

// Gather reads what messages found across conversations carry — their
// reactions and files —, as a conversation's own page has them.
func (store *Store) Gather(ctx context.Context, found []Stored) error {
	of := map[int64][]int{}
	for at, message := range found {
		of[message.Conversation] = append(of[message.Conversation], at)
	}
	for conversation, places := range of {
		page := make([]Stored, 0, len(places))
		for _, at := range places {
			page = append(page, found[at])
		}
		if err := store.gather(ctx, conversation, page); err != nil {
			return err
		}
		for i, at := range places {
			found[at] = page[i]
		}
	}
	return nil
}

// gatherReactions reads the reactions of a page of one conversation's
// messages, for those its marks say have any.
func (store *Store) gatherReactions(ctx context.Context, conversation int64, page []Stored) error {
	at := map[int64]int{}
	for i, message := range page {
		if message.Marks&MarkReaction != 0 {
			at[message.TS] = i
		}
	}
	if len(at) == 0 {
		return nil
	}
	times := make([]int64, 0, len(at))
	for ts := range at {
		times = append(times, ts)
	}
	list, _ := json.Marshal(times)
	rows, err := store.db.QueryContext(ctx, `SELECT ts, name, user FROM reactions
		WHERE conversation = ? AND ts IN (SELECT value FROM json_each(?)) ORDER BY ts, created_at, name`,
		conversation, string(list))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ts, user int64
		var name string
		if err := rows.Scan(&ts, &name, &user); err != nil {
			return err
		}
		message := &page[at[ts]]
		found := false
		for i := range message.Reactions {
			if message.Reactions[i].Name == name {
				message.Reactions[i].Users = append(message.Reactions[i].Users, user)
				found = true
				break
			}
		}
		if !found {
			message.Reactions = append(message.Reactions, Reaction{Name: name, Users: []int64{user}})
		}
	}
	return rows.Err()
}

// Unread is a conversation with messages a person hasn't read.
type Unread struct {
	Conversation int64
	ID           string
	Kind         string
	LastRead     int64
	Latest       int64
	// Count is how many messages of its view came after what the person
	// read, up to UnreadCountLimit.
	Count int
}

// UnreadCountLimit is the most an unread count counts; a screen shows more
// as that many and more.
const UnreadCountLimit = 1000

// stepJoinLines finds a conversation's lines of who came and went by when,
// so counting what is unread leaves them out without reading a message.
const stepJoinLines = `
CREATE INDEX messages_join_lines ON messages(conversation, ts) WHERE subtype IN ('channel_join', 'channel_leave') AND deleted_at IS NULL;
`

// unreadSince counts a conversation's messages in its view after a time, up
// to UnreadCountLimit of them (?1), and the lines of who came and went among
// them, each from its index alone: what unreadLeft counts what is unread by.
func unreadSince(conversation, since string) string {
	return `(SELECT count(*) FROM (SELECT 1 FROM messages AS m INDEXED BY messages_channel
			WHERE m.conversation = ` + conversation + ` AND m.lane = 0 AND m.ts > ` + since + ` AND m.deleted_at IS NULL LIMIT ?1)),
		(SELECT count(*) FROM messages AS m INDEXED BY messages_join_lines
			WHERE m.conversation = ` + conversation + ` AND m.ts > ` + since + ` AND m.subtype IN ('channel_join', 'channel_leave') AND m.deleted_at IS NULL)`
}

// unreadLeft is how many of a conversation's messages after a time matter to
// its readers, as Slack's unread_count_display — not the lines of who came
// and went —, up to UnreadCountLimit: of those unreadSince counted (seen),
// the lines among them (lines) left out. Where the count stopped at its
// limit, it goes on as far as the lines it leaves out, so a conversation
// with that many and more says so however many of its lines are of who came
// and went.
func (store *Store) unreadLeft(ctx context.Context, conversation, since int64, seen, lines int) (int, error) {
	if seen < UnreadCountLimit || lines == 0 {
		return max(0, seen-lines), nil
	}
	var counted int
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM messages AS m INDEXED BY messages_channel
		WHERE m.conversation = ? AND m.lane = 0 AND m.ts > ? AND m.deleted_at IS NULL LIMIT ?)`, conversation, since, UnreadCountLimit+lines).Scan(&counted)
	return min(UnreadCountLimit, max(0, counted-lines)), err
}

// UnreadAfter is how many of a conversation's messages in its view come
// after ts, up to UnreadCountLimit, as Unreads counts them.
func (store *Store) UnreadAfter(ctx context.Context, conversation, ts int64) (int, error) {
	var seen, lines int
	if err := store.db.QueryRowContext(ctx, `SELECT `+unreadSince("?2", "?3"), UnreadCountLimit, conversation, ts).Scan(&seen, &lines); err != nil {
		return 0, err
	}
	return store.unreadLeft(ctx, conversation, ts, seen, lines)
}

// Unreads are the conversations a person is in that have messages after
// what they read, with how many — what their sidebar and badges show.
func (store *Store) Unreads(ctx context.Context, user int64) ([]Unread, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, c.id, c.kind, cm.last_read, c.latest_ts, `+unreadSince("c.pk", "cm.last_read")+`
		FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ?2 AND c.latest_ts > cm.last_read AND c.archived_at IS NULL`, UnreadCountLimit, user)
	if err != nil {
		return nil, err
	}
	found, lines := []Unread{}, []int{}
	for rows.Next() {
		unread, line := Unread{}, 0
		if err := rows.Scan(&unread.Conversation, &unread.ID, &unread.Kind, &unread.LastRead, &unread.Latest, &unread.Count, &line); err != nil {
			rows.Close()
			return nil, err
		}
		found, lines = append(found, unread), append(lines, line)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	unreads := []Unread{}
	for at, unread := range found {
		if unread.Count, err = store.unreadLeft(ctx, unread.Conversation, unread.LastRead, unread.Count, lines[at]); err != nil {
			return nil, err
		}
		if unread.Count > 0 {
			unreads = append(unreads, unread)
		}
	}
	return unreads, nil
}
