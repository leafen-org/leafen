package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"leafen.org/leafen/internal/delivery"
)

// stepOutboxes keeps what the messenger sends people away from its screens
// — a push to their browsers and phones, a mail — until the server's
// delivery sends it (internal/delivery's tables).
var stepOutboxes = delivery.MailOutboxTable("messenger_mail_outbox") + delivery.PushOutboxTable("messenger_push_outbox")

// DB is the file's connection, for the server's delivery to keep the
// messenger's outboxes in.
func (store *Store) DB() *sql.DB {
	return store.db
}

// stepSpreads keeps what each posted message may notify people of with the
// message itself, one row to a message, until it is spread into the
// outboxes, so a server that stops between the two loses nobody's notice.
// What hears of every post goes by an outbox of its own: however many wait
// there, someone called on doesn't wait behind them. And it marks, on a
// conversation's members, who has keywords of their own, so a message reads
// those people alone.
var stepSpreads = `
CREATE TABLE notice_spreads (
	seq INTEGER PRIMARY KEY,
	conversation INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	author INTEGER NOT NULL DEFAULT 0,
	called TEXT NOT NULL DEFAULT '[]',
	everyone INTEGER NOT NULL DEFAULT 0
) STRICT;
ALTER TABLE conversation_members ADD COLUMN words INTEGER NOT NULL DEFAULT 0;
UPDATE conversation_members SET words = 1 WHERE user IN (SELECT user FROM user_prefs WHERE key = 'highlight_words' AND value != '');
CREATE INDEX conversation_members_words ON conversation_members(conversation, user) WHERE words = 1;
CREATE INDEX conversation_members_all ON conversation_members(conversation, user) WHERE notify = 'all';
CREATE TRIGGER members_words_join AFTER INSERT ON conversation_members
	WHEN EXISTS (SELECT 1 FROM user_prefs WHERE user = new.user AND key = 'highlight_words' AND value != '') BEGIN
	UPDATE conversation_members SET words = 1 WHERE conversation = new.conversation AND user = new.user;
END;
CREATE TRIGGER members_words_set AFTER INSERT ON user_prefs WHEN new.key = 'highlight_words' BEGIN
	UPDATE conversation_members SET words = (new.value != '') WHERE user = new.user;
END;
CREATE TRIGGER members_words_change AFTER UPDATE OF value ON user_prefs WHEN new.key = 'highlight_words' BEGIN
	UPDATE conversation_members SET words = (new.value != '') WHERE user = new.user;
END;
CREATE TRIGGER members_words_drop AFTER DELETE ON user_prefs WHEN old.key = 'highlight_words' BEGIN
	UPDATE conversation_members SET words = 0 WHERE user = old.user;
END;
` + delivery.PushOutboxTable("messenger_post_outbox")

// PushCandidate is someone a posted message may notify away from the
// screens: User, when it called on them — a mention, a keyword, a direct
// message, a reply in their thread — or (0) whoever hears of every post in
// the conversation.
type PushCandidate struct {
	User, Conversation, TS, Author int64
}

// Spread is what one message may notify people of, kept with it: whom it
// called on, and whether those who hear of every post there hear of it.
type Spread struct {
	Seq, Conversation, TS, Author int64
	Called                        []int64
	Everyone                      bool
}

// OnPush sets who hears that a kept write left something to spread
// (Spreads). Set it before the store serves; it must not wait.
func (store *Store) OnPush(listen func()) {
	store.onPush = listen
}

func (w *Writer) pushTo(candidate PushCandidate) {
	w.pushes = append(w.pushes, candidate)
}

// keepSpreads writes down what the write's messages may notify people of.
func (w *Writer) keepSpreads() error {
	type message struct{ conversation, ts int64 }
	spreads, order := map[message]*Spread{}, []message{}
	for _, one := range w.pushes {
		at := message{one.Conversation, one.TS}
		spread := spreads[at]
		if spread == nil {
			spread = &Spread{Conversation: one.Conversation, TS: one.TS, Author: one.Author}
			spreads[at], order = spread, append(order, at)
		}
		if one.User == 0 {
			spread.Everyone = true
		} else {
			spread.Called = append(spread.Called, one.User)
		}
	}
	for _, at := range order {
		spread := spreads[at]
		called, err := json.Marshal(spread.Called)
		if err != nil {
			return err
		}
		if spread.Called == nil {
			called = []byte("[]")
		}
		if _, err := w.exec(`INSERT INTO notice_spreads (conversation, ts, author, called, everyone) VALUES (?, ?, ?, ?, ?)`,
			spread.Conversation, spread.TS, spread.Author, string(called), spread.Everyone); err != nil {
			return err
		}
	}
	return nil
}

// Spreads are the oldest messages whose notices wait to be spread, at most
// limit of them.
func (store *Store) Spreads(ctx context.Context, limit int) ([]Spread, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT seq, conversation, ts, author, called, everyone FROM notice_spreads ORDER BY seq LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	spreads := []Spread{}
	for rows.Next() {
		spread, called := Spread{}, ""
		if err := rows.Scan(&spread.Seq, &spread.Conversation, &spread.TS, &spread.Author, &called, &spread.Everyone); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(called), &spread.Called); err != nil {
			return nil, err
		}
		spreads = append(spreads, spread)
	}
	return spreads, rows.Err()
}

// EveryPostListeners are a conversation's people who hear of every post in
// it: set so — for their phones alone too —, or left at a default of every
// post; not muted at now; not its author.
func (store *Store) EveryPostListeners(ctx context.Context, conversation, author, now int64) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT cm.user FROM conversation_members AS cm JOIN users AS u ON u.pk = cm.user
		WHERE cm.conversation = ? AND cm.user != ? AND u.kind = 'person' AND u.deactivated_at IS NULL AND NOT `+mutedNow+`
			AND (cm.notify = 'all' OR cm.mobile_level = 'all' OR (cm.notify = 'default' AND (NOT EXISTS (SELECT 1 FROM user_prefs AS up
				WHERE up.user = cm.user AND up.key = 'notify_default' AND up.value IN ('mentions', 'nothing'))
				OR `+phoneHearsAll+`)))`,
		conversation, author, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []int64{}
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

// phoneHearsAll is a member whose phones hear of every post by a level of
// their own (환경설정 › 알림 › 모바일 재정의), whatever their computers do.
const phoneHearsAll = `(EXISTS (SELECT 1 FROM user_prefs WHERE user = cm.user AND key = 'mobile_override' AND value = 'true')
	AND EXISTS (SELECT 1 FROM user_prefs WHERE user = cm.user AND key = 'notify_mobile_level' AND value = 'all'))`

// NoticeState is where a person stands with a conversation as a notice of
// one of its messages falls due: in it or not, how far they read it (and
// the message's thread), how they hear of it, what of that is set for it
// apart from their own settings, and their default.
type NoticeState struct {
	Member bool
	// Paused is whether their access to the organization is paused now.
	Paused     bool
	LastRead   int64
	ThreadRead int64
	Notify     string
	MutedUntil int64
	Default    string
	NotifyApart
}

// Notice reads a person's NoticeState for a conversation and a thread (0
// for none).
func (store *Store) Notice(ctx context.Context, user, conversation, thread int64) (NoticeState, error) {
	state := NoticeState{}
	err := store.db.QueryRowContext(ctx, `SELECT cm.last_read, cm.notify, cm.muted, `+notifyApart+` FROM conversation_members AS cm
		WHERE cm.conversation = ? AND cm.user = ?`, conversation, user).
		Scan(append([]any{&state.LastRead, &state.Notify, &state.MutedUntil}, state.scan()...)...)
	if err == sql.ErrNoRows {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	// Taken out of every workspace, they hear of nothing: of a direct message,
	// which they are still in, neither.
	if away, err := store.TurnedAway(ctx, user); err != nil || away {
		return NoticeState{}, err
	}
	state.Member = true
	if err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversations AS c JOIN org_members AS om ON om.org = c.org AND om.user = ?
		JOIN organizations AS o ON o.id = om.org WHERE c.pk = ? AND om.paused_at IS NOT NULL AND json_extract(o.settings, '$.frontline_access') = 1)`,
		user, conversation).Scan(&state.Paused); err != nil {
		return state, err
	}
	if err := store.db.QueryRowContext(ctx, `SELECT ifnull((SELECT value FROM user_prefs WHERE user = ? AND key = 'notify_default'), '')`,
		user).Scan(&state.Default); err != nil {
		return state, err
	}
	if thread != 0 {
		err := store.db.QueryRowContext(ctx, `SELECT last_read FROM thread_subscriptions WHERE user = ? AND conversation = ? AND thread_ts = ?`,
			user, conversation, thread).Scan(&state.ThreadRead)
		if err != nil && err != sql.ErrNoRows {
			return state, err
		}
	}
	return state, nil
}

// ConversationMemberPKs are a conversation's people by their keys.
func (store *Store) ConversationMemberPKs(ctx context.Context, conversation int64) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT user FROM conversation_members WHERE conversation = ?`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []int64{}
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}
