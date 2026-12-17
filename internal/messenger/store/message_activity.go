package store

// What became of a conversation's messages, as Slack's
// admin.analytics.messages.activity counts it: who shared each elsewhere
// (kept as they share it), who reacted, and who read up to it.

import (
	"context"
	"time"
)

// stepMessageShares keeps who shared a message elsewhere.
const stepMessageShares = `
CREATE TABLE message_shares (
	conversation INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	shared_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, ts, user),
	FOREIGN KEY (conversation, ts) REFERENCES messages(conversation, ts) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
`

// NoteShare keeps that someone shared a message elsewhere.
func (w *Writer) NoteShare(conversation, ts, user int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO message_shares (conversation, ts, user, shared_at) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		conversation, ts, user, at.Unix())
	return err
}

// stepLatestClients finds the day each person last came, and from what.
const stepLatestClients = `
CREATE INDEX daily_clients_user ON daily_clients(user, day, clients);
`

// MessageActivity is what became of one message: how many reacted to it and
// shared it, and how many of its conversation, besides its writer, read up
// to it — of them, those who last came from a computer's app and from a
// phone's.
type MessageActivity struct {
	TS                     int64
	Reactors, Sharers      int
	Views, Desktop, Mobile int
}

// MessagesActivity are a conversation's messages written from one time to
// another (microseconds, both counted) and before a message (0 for none),
// the newest first, as many as asked: what people write, not the lines a
// conversation says of itself.
func (store *Store) MessagesActivity(ctx context.Context, conversation, from, to, before int64, limit int) ([]MessageActivity, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT m.ts, ifnull(m.user, 0),
		(SELECT count(DISTINCT r.user) FROM reactions AS r WHERE r.conversation = m.conversation AND r.ts = m.ts),
		(SELECT count(*) FROM message_shares AS s WHERE s.conversation = m.conversation AND s.ts = m.ts)
		FROM messages AS m WHERE m.conversation = ?1 AND m.ts BETWEEN ?2 AND ?3 AND (?4 = 0 OR m.ts < ?4) AND m.deleted_at IS NULL
		AND m.subtype IN ('', 'thread_broadcast', 'bot_message', 'me_message', 'file_share')
		ORDER BY m.ts DESC LIMIT ?5`, conversation, from, to, before, limit)
	if err != nil {
		return nil, err
	}
	found, writers := []MessageActivity{}, []int64{}
	for rows.Next() {
		one, writer := MessageActivity{}, int64(0)
		if err := rows.Scan(&one.TS, &writer, &one.Reactors, &one.Sharers); err != nil {
			rows.Close()
			return nil, err
		}
		found, writers = append(found, one), append(writers, writer)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return found, nil
	}
	// The conversation's people are read once, from who read furthest on, and
	// counted as the messages go back: each message's are those before it and
	// the ones who read up to it alone.
	readers, err := store.db.QueryContext(ctx, `SELECT cm.user, cm.last_read,
		ifnull((SELECT d.clients FROM daily_clients AS d WHERE d.user = cm.user ORDER BY d.day DESC LIMIT 1), 0)
		FROM conversation_members AS cm WHERE cm.conversation = ? AND cm.last_read >= ? ORDER BY cm.last_read DESC`, conversation, found[len(found)-1].TS)
	if err != nil {
		return nil, err
	}
	defer readers.Close()
	count := func(one *MessageActivity, clients, by int) {
		one.Views += by
		switch {
		case clients&ClientDesktop != 0:
			one.Desktop += by
		case clients&(ClientAndroid|ClientIOS) != 0:
			one.Mobile += by
		}
	}
	read, wrote, at := MessageActivity{}, map[int64]int{}, 0
	until := func(ts int64) {
		for ; at < len(found) && found[at].TS > ts; at++ {
			found[at].Views, found[at].Desktop, found[at].Mobile = read.Views, read.Desktop, read.Mobile
			if clients, reads := wrote[writers[at]]; reads {
				count(&found[at], clients, -1)
			}
		}
	}
	for readers.Next() {
		var user, last int64
		var clients int
		if err := readers.Scan(&user, &last, &clients); err != nil {
			return nil, err
		}
		until(last)
		count(&read, clients, 1)
		wrote[user] = clients
	}
	until(-1)
	return found, readers.Err()
}
