package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/richtext"
)

// Draft is what someone left unsent in a conversation or thread, kept for all
// their devices.
type Draft struct {
	ID           string
	Conversation int64
	ChannelID    string
	ThreadTS     int64
	Text         string
	Blocks       string
	// Files are the uploads waiting in its box, as JSON ([] for none).
	Files string
	// Forwards are the messages it is to forward (waiting_forwards.go).
	Forwards  []MessageAt
	UpdatedAt int64
}

// SaveDraft keeps a person's draft for a conversation (and thread): the one
// there already takes the new words and files ("" leaves those it has), else
// id is a new draft. It answers the draft's ID.
func (w *Writer) SaveDraft(id string, user, conversation, thread int64, text, blocks, files string, at time.Time) (string, error) {
	var found string
	err := w.row(`SELECT id FROM drafts WHERE user = ? AND conversation = ? AND ifnull(thread_ts, 0) = ? AND deleted_at IS NULL`,
		user, conversation, thread).Scan(&found)
	var threadTS, blocksValue any
	if thread != 0 {
		threadTS = thread
	}
	if blocks != "" {
		blocksValue = blocks
	}
	switch {
	case err == nil:
		_, err = w.exec(`UPDATE drafts SET text = ?, blocks = ?, files = coalesce(nullif(?, ''), files), updated_at = ? WHERE id = ?`,
			text, blocksValue, files, at.UnixMicro(), found)
		return found, err
	case !errors.Is(err, sql.ErrNoRows):
		return "", err
	}
	_, err = w.exec(`INSERT INTO drafts (id, user, conversation, thread_ts, text, blocks, files, updated_at) VALUES (?, ?, ?, ?, ?, ?, coalesce(nullif(?, ''), '[]'), ?)`,
		id, user, conversation, threadTS, text, blocksValue, files, at.UnixMicro())
	return id, err
}

// DraftUpdatedAt is when a person's draft for a conversation (and thread)
// last changed, 0 for none there.
func (w *Writer) DraftUpdatedAt(user, conversation, thread int64) (int64, error) {
	var at int64
	err := w.row(`SELECT updated_at FROM drafts WHERE user = ? AND conversation = ? AND ifnull(thread_ts, 0) = ? AND deleted_at IS NULL`,
		user, conversation, thread).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return at, err
}

// DraftUpdated is when one of a person's drafts last changed; ErrNotFound
// when it isn't theirs or is gone.
func (w *Writer) DraftUpdated(user int64, id string) (int64, error) {
	var at int64
	err := w.row(`SELECT updated_at FROM drafts WHERE id = ? AND user = ? AND deleted_at IS NULL`, id, user).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return at, err
}

// JoinDraft keeps words and files ("" for none) as a person's draft for a
// conversation (and thread) beside what they left there: after the draft there
// already, the words on lines of their own, else as a new draft (id). It
// answers the draft's ID.
func (w *Writer) JoinDraft(id string, user, conversation, thread int64, text, blocks, files string, at time.Time) (string, error) {
	var kept, keptBlocks, keptFiles string
	err := w.row(`SELECT text, ifnull(blocks, ''), files FROM drafts WHERE user = ? AND conversation = ? AND ifnull(thread_ts, 0) = ? AND deleted_at IS NULL`,
		user, conversation, thread).Scan(&kept, &keptBlocks, &keptFiles)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if strings.TrimSpace(text) == "" {
		text, blocks = kept, keptBlocks
	} else if strings.TrimSpace(kept) != "" {
		if keptBlocks != "" || blocks != "" {
			blocks = richtext.Joined(richtext.Elements(kept, keptBlocks), richtext.Elements(text, blocks))
		}
		text = kept + "\n" + text
	}
	if files, err = joinedFiles(keptFiles, files); err != nil {
		return "", err
	}
	return w.SaveDraft(id, user, conversation, thread, text, blocks, files, at)
}

// joinedFiles are a draft's waiting files with more after them, each once; ""
// where nothing is added.
func joinedFiles(kept, more string) (string, error) {
	all, added := []json.RawMessage{}, []json.RawMessage{}
	if more == "" {
		return "", nil
	}
	if kept != "" {
		if err := json.Unmarshal([]byte(kept), &all); err != nil {
			return "", err
		}
	}
	if err := json.Unmarshal([]byte(more), &added); err != nil {
		return "", err
	}
	named := func(raw json.RawMessage) string {
		var one struct{ ID string }
		_ = json.Unmarshal(raw, &one)
		return one.ID
	}
	here := map[string]bool{}
	for _, one := range all {
		here[named(one)] = true
	}
	for _, one := range added {
		if id := named(one); !here[id] {
			here[id], all = true, append(all, one)
		}
	}
	joined, err := json.Marshal(all)
	return string(joined), err
}

// UpdateDraft changes one of a person's drafts, its files where they are given
// ("" leaves those it has); ErrNotFound when it isn't theirs or is gone.
func (w *Writer) UpdateDraft(id string, user int64, text, blocks, files string, at time.Time) error {
	var blocksValue any
	if blocks != "" {
		blocksValue = blocks
	}
	result, err := w.exec(`UPDATE drafts SET text = ?, blocks = ?, files = coalesce(nullif(?, ''), files), updated_at = ? WHERE id = ? AND user = ? AND deleted_at IS NULL`,
		text, blocksValue, files, at.UnixMicro(), id, user)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteDraft lets one of a person's drafts go; ErrNotFound when it isn't
// theirs or is gone.
func (w *Writer) DeleteDraft(id string, user int64, at time.Time) error {
	result, err := w.exec(`UPDATE drafts SET deleted_at = ? WHERE id = ? AND user = ? AND deleted_at IS NULL`, at.UnixMicro(), id, user)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return ErrNotFound
	}
	return nil
}

// DropDraftAt lets a person's draft for a conversation (and thread) go, as
// a message sent there does; the ID it had, "" for none.
func (w *Writer) DropDraftAt(user, conversation, thread int64, at time.Time) (string, error) {
	var id string
	err := w.row(`SELECT id FROM drafts WHERE user = ? AND conversation = ? AND ifnull(thread_ts, 0) = ? AND deleted_at IS NULL`,
		user, conversation, thread).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	_, err = w.exec(`UPDATE drafts SET deleted_at = ? WHERE id = ?`, at.UnixMicro(), id)
	return id, err
}

// Drafts are a person's drafts, the latest first.
func (store *Store) Drafts(ctx context.Context, user int64) ([]Draft, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT d.id, d.conversation, c.id, ifnull(d.thread_ts, 0), d.text, ifnull(d.blocks, ''), d.files, d.updated_at
		FROM drafts AS d JOIN conversations AS c ON c.pk = d.conversation
		WHERE d.user = ? AND d.deleted_at IS NULL ORDER BY d.updated_at DESC`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	drafts := []Draft{}
	for rows.Next() {
		draft := Draft{}
		if err := rows.Scan(&draft.ID, &draft.Conversation, &draft.ChannelID, &draft.ThreadTS, &draft.Text, &draft.Blocks, &draft.Files, &draft.UpdatedAt); err != nil {
			return nil, err
		}
		drafts = append(drafts, draft)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]string, len(drafts))
	for at, draft := range drafts {
		ids[at] = draft.ID
	}
	forwards, err := store.forwardsOf(ctx, "draft", ids)
	if err != nil {
		return nil, err
	}
	for at := range drafts {
		drafts[at].Forwards = forwards[drafts[at].ID]
	}
	return drafts, nil
}

// Draft is one of a person's drafts; ErrNotFound when it isn't theirs.
func (store *Store) Draft(ctx context.Context, user int64, id string) (Draft, error) {
	draft := Draft{}
	err := store.db.QueryRowContext(ctx, `SELECT d.id, d.conversation, c.id, ifnull(d.thread_ts, 0), d.text, ifnull(d.blocks, ''), d.files, d.updated_at
		FROM drafts AS d JOIN conversations AS c ON c.pk = d.conversation
		WHERE d.id = ? AND d.user = ? AND d.deleted_at IS NULL`, id, user).
		Scan(&draft.ID, &draft.Conversation, &draft.ChannelID, &draft.ThreadTS, &draft.Text, &draft.Blocks, &draft.Files, &draft.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return draft, ErrNotFound
	}
	if err != nil {
		return draft, err
	}
	forwards, err := store.forwardsOf(ctx, "draft", []string{id})
	draft.Forwards = forwards[id]
	return draft, err
}

// stepSentPlaces keeps, for each place a person has written (a
// conversation, or a thread in it where the reply stayed in the thread —
// thread_ts 0 for the conversation itself), their newest message's
// timestamp, so the "sent" list reads one row a place, newest first, however
// much they wrote. The places already written are filled in as it comes.
const stepSentPlaces = `
CREATE TABLE sent_places (
	user INTEGER NOT NULL REFERENCES users(pk),
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	thread_ts INTEGER NOT NULL,
	latest_ts INTEGER NOT NULL,
	PRIMARY KEY (user, conversation, thread_ts)
) STRICT, WITHOUT ROWID;
CREATE INDEX sent_places_newest ON sent_places(user, latest_ts, conversation, thread_ts);
INSERT INTO sent_places (user, conversation, thread_ts, latest_ts)
	SELECT user, conversation, CASE WHEN lane = 1 THEN thread_ts ELSE 0 END AS place, max(ts)
	FROM messages
	WHERE user IS NOT NULL AND deleted_at IS NULL AND subtype IN ('', 'thread_broadcast')
	GROUP BY user, conversation, place;
`

// sentKind says whether a message counts in its writer's "sent" list.
func sentKind(subtype string) bool {
	return subtype == "" || subtype == "thread_broadcast"
}

// keepSentPlace notes a person's new message as their newest at its place.
func (w *Writer) keepSentPlace(user, conversation, place, ts int64) error {
	_, err := w.exec(`INSERT INTO sent_places (user, conversation, thread_ts, latest_ts) VALUES (?, ?, ?, ?)
		ON CONFLICT (user, conversation, thread_ts) DO UPDATE SET latest_ts = max(latest_ts, excluded.latest_ts)`,
		user, conversation, place, ts)
	return err
}

const (
	sentBefore = `SELECT (SELECT ts FROM messages INDEXED BY messages_writer WHERE user = ? AND conversation = ? AND ts < ? AND lane = 0
		AND deleted_at IS NULL AND subtype IN ('', 'thread_broadcast') ORDER BY ts DESC LIMIT 1)`
	sentBeforeInThread = `SELECT (SELECT ts FROM messages INDEXED BY messages_thread WHERE conversation = ? AND thread_ts = ? AND ts < ? AND user = ?
		AND lane = 1 AND deleted_at IS NULL AND subtype = '' ORDER BY ts DESC LIMIT 1)`
)

// dropSentMessage takes a deleted message out of its writer's places: the
// place's newest becomes the one before it, and a place with none left goes.
func (w *Writer) dropSentMessage(conversation, ts int64) error {
	var user, place int64
	var subtype string
	err := w.row(`SELECT ifnull(user, 0), CASE WHEN lane = 1 THEN thread_ts ELSE 0 END, subtype FROM messages WHERE conversation = ? AND ts = ?`,
		conversation, ts).Scan(&user, &place, &subtype)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err != nil || user == 0 || !sentKind(subtype) {
		return nil
	}
	// Only a place's newest has another take its place.
	var newest int64
	err = w.row(`SELECT latest_ts FROM sent_places WHERE user = ? AND conversation = ? AND thread_ts = ?`, user, conversation, place).Scan(&newest)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && newest != ts) {
		return nil
	} else if err != nil {
		return err
	}
	// The one before it: among the thread's replies, or among what its
	// writer wrote in the conversation.
	query, args := sentBefore, []any{user, conversation, ts}
	if place != 0 {
		query, args = sentBeforeInThread, []any{conversation, place, ts, user}
	}
	var before sql.NullInt64
	if err := w.row(query, args...).Scan(&before); err != nil {
		return err
	}
	if !before.Valid {
		_, err = w.exec(`DELETE FROM sent_places WHERE user = ? AND conversation = ? AND thread_ts = ?`, user, conversation, place)
		return err
	}
	_, err = w.exec(`UPDATE sent_places SET latest_ts = ? WHERE user = ? AND conversation = ? AND thread_ts = ?`, before.Int64, user, conversation, place)
	return err
}

// SentCursor is where a page of the "sent" list starts: after the place
// whose newest message is at TS (ties in order of conversation and thread);
// the zero cursor starts at the newest.
type SentCursor struct {
	TS, Conversation, Thread int64
}

// Sent are a person's newest messages, one a place (a conversation, or a
// thread in it), newest first from after a cursor, up to places of them —
// what the "sent" list shows — and where the next page starts (zero when this
// one reached the end).
func (store *Store) Sent(ctx context.Context, user int64, after SentCursor, places int) ([]Stored, SentCursor, error) {
	start := after
	if start.TS == 0 {
		start = SentCursor{TS: 1 << 62}
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+`, p.thread_ts
		FROM sent_places AS p INDEXED BY sent_places_newest
		JOIN messages AS m ON m.conversation = p.conversation AND m.ts = p.latest_ts
		WHERE p.user = ?1 AND (p.latest_ts, p.conversation, p.thread_ts) < (?2, ?3, ?4)
		ORDER BY p.latest_ts DESC, p.conversation DESC, p.thread_ts DESC LIMIT ?5`,
		user, start.TS, start.Conversation, start.Thread, places+1)
	if err != nil {
		return nil, SentCursor{}, err
	}
	defer rows.Close()
	sent := []Stored{}
	var last SentCursor
	more := false
	for rows.Next() {
		if len(sent) == places {
			more = true
			break
		}
		message := Stored{}
		var repliers string
		var place int64
		if err := rows.Scan(append(storedFields(&message, &repliers), &place)...); err != nil {
			return nil, SentCursor{}, err
		}
		if err := keepRepliers(&message, repliers); err != nil {
			return nil, SentCursor{}, err
		}
		sent = append(sent, message)
		last = SentCursor{TS: message.TS, Conversation: message.Conversation, Thread: place}
	}
	if err := rows.Err(); err != nil {
		return nil, SentCursor{}, err
	}
	if !more {
		last = SentCursor{}
	}
	return sent, last, nil
}
