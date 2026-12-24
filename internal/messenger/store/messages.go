package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"
)

// Replies are a thread's messages in order, its parent first: the limit
// messages after the time after (0 from the start), and whether more are
// left. A thread's parent has its own time as its thread time once it has a
// reply (countReply), so one index read finds them all.
func (store *Store) Replies(ctx context.Context, conversation, thread, after int64, limit int) ([]Stored, bool, error) {
	return store.RepliesIn(ctx, conversation, thread, after, Range{}, limit)
}

// RepliesIn is Replies within a range of times (its After and Before, each
// taking a message at it only with its In; zero bounds nothing).
func (store *Store) RepliesIn(ctx context.Context, conversation, thread, after int64, bounds Range, limit int) ([]Stored, bool, error) {
	newest := int64(math.MaxInt64)
	if bounds.Before > 0 {
		newest = bounds.Before
		if !bounds.BeforeIn {
			newest--
		}
	}
	if bounds.After > 0 {
		from := bounds.After
		if bounds.AfterIn {
			from--
		}
		after = max(after, from)
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+storedColumns+` FROM messages AS m INDEXED BY messages_thread
		WHERE m.conversation = ? AND m.thread_ts = ? AND m.ts > ? AND m.ts <= ? ORDER BY m.ts LIMIT ?`,
		conversation, thread, after, newest, limit+1)
	if err != nil {
		return nil, false, err
	}
	page, more, err := collectPage(rows, limit)
	if err != nil {
		return nil, false, err
	}
	return page, more, store.gather(ctx, conversation, page)
}

// Unreact takes a person's reaction off a message.
func (w *Writer) Unreact(conversation, ts int64, name string, user int64) (bool, error) {
	result, err := w.exec(`DELETE FROM reactions WHERE conversation = ? AND ts = ? AND name = ? AND user = ?`,
		conversation, ts, name, user)
	if err != nil {
		return false, err
	}
	removed, err := result.RowsAffected()
	if err != nil || removed == 0 {
		return false, err
	}
	if _, err = w.exec(`UPDATE messages SET marks = marks & ~? WHERE conversation = ? AND ts = ?
		AND NOT EXISTS (SELECT 1 FROM reactions WHERE conversation = ? AND ts = ?)`,
		MarkReaction, conversation, ts, conversation, ts); err != nil {
		return true, err
	}
	return true, w.noteReaction(conversation, ts, name, user, false)
}

// Reacted says whether a person has reacted to a message with an emoji.
func (w *Writer) Reacted(conversation, ts int64, name string, user int64) (bool, error) {
	var found int
	err := w.row(`SELECT 1 FROM reactions WHERE conversation = ? AND ts = ? AND name = ? AND user = ?`,
		conversation, ts, name, user).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// Edit changes a message's text, keeping what it said before in its
// history of edits; it answers the edit's time.
func (w *Writer) Edit(conversation, ts int64, text string, by int64, at time.Time) (int64, error) {
	return w.EditBlocks(conversation, ts, text, nil, by, at)
}

// EditBlocks is Edit with the message's blocks: nil keeps them, as Slack's
// chat.update does when it is given none; "" removes them.
func (w *Writer) EditBlocks(conversation, ts int64, text string, newBlocks *string, by int64, at time.Time) (int64, error) {
	var old string
	var blocks sql.NullString
	if err := w.row(`SELECT text, blocks FROM messages WHERE conversation = ? AND ts = ? AND deleted_at IS NULL`,
		conversation, ts).Scan(&old, &blocks); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	edited := at.UnixMicro()
	if _, err := w.exec(`INSERT INTO message_edits (conversation, ts, text, blocks, edited_ts, edited_by)
		VALUES (?, ?, ?, ?, ?, ?)`, conversation, ts, old, blocks, edited, by); err != nil {
		return 0, err
	}
	kept := any(nil)
	if newBlocks == nil && blocks.Valid {
		kept = blocks.String
	} else if newBlocks != nil && *newBlocks != "" {
		kept = *newBlocks
	}
	_, err := w.exec(`UPDATE messages SET text = ?, search_terms = ?, blocks = ?, edited_ts = ?, edited_by = ?, marks = (marks & ~?) | ?
		WHERE conversation = ? AND ts = ?`, text, searchTerms(text), kept, edited, by, writtenMarks, textMarks(text), conversation, ts)
	return edited, err
}

// Delete deletes a message: its words go, and it leaves the conversation's
// view; a thread's parent with replies stays as a tombstone the replies hang
// from, and a reply is counted there no more (uncountReply).
func (w *Writer) Delete(conversation, ts int64, at time.Time) error {
	if err := w.keepOrDrop(conversation, ts, at); err != nil {
		return err
	}
	result, err := w.exec(`UPDATE messages SET deleted_at = ?, text = '', search_terms = '', blocks = NULL, attachments = NULL, metadata = NULL
		WHERE conversation = ? AND ts = ? AND deleted_at IS NULL`, seconds(at), conversation, ts)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	if err := w.dropSentMessage(conversation, ts); err != nil {
		return err
	}
	if err := w.dropActivityAt(conversation, ts); err != nil {
		return err
	}
	if err := w.uncountReply(conversation, ts); err != nil {
		return err
	}
	_, err = w.exec(`DELETE FROM reactions WHERE conversation = ? AND ts = ?`, conversation, ts)
	return err
}

// SetSaid puts other words, blocks and metadata on a message as the messenger
// itself does — one an app is still writing, or a thread's title — without
// it counting as edited.
func (w *Writer) SetSaid(conversation, ts int64, text, blocks, metadata string) error {
	_, err := w.exec(`UPDATE messages SET text = ?, search_terms = ?, blocks = nullif(?, ''), metadata = nullif(?, ''), marks = (marks & ~?) | ?
		WHERE conversation = ? AND ts = ? AND deleted_at IS NULL`, text, searchTerms(text), blocks, metadata, writtenMarks, textMarks(text), conversation, ts)
	return err
}

// SetMetadata puts what a message tells beside its words ("" for nothing).
func (w *Writer) SetMetadata(conversation, ts int64, metadata string) error {
	_, err := w.exec(`UPDATE messages SET metadata = nullif(?, '') WHERE conversation = ? AND ts = ? AND deleted_at IS NULL`, metadata, conversation, ts)
	return err
}

// ByLatestActivity are a conversation's messages that stand in no thread
// but their own, by when their thread last moved (the latest first), before
// a time and a message (0s for the latest).
func (store *Store) ByLatestActivity(ctx context.Context, conversation, before, beforeTS int64, limit int) ([]Stored, error) {
	if before == 0 {
		before = 1 << 62
	}
	return store.pageOf(ctx, conversation, `m.conversation = ? AND (m.thread_ts IS NULL OR m.thread_ts = m.ts) AND m.deleted_at IS NULL
		AND (max(m.ts, ifnull(m.latest_reply, 0)), m.ts) < (?, ?) ORDER BY max(m.ts, ifnull(m.latest_reply, 0)) DESC, m.ts DESC LIMIT ?`, conversation, before, beforeTS, limit)
}

// Started are a conversation's latest messages that stand in no thread but
// their own.
func (store *Store) Started(ctx context.Context, conversation int64, limit int) ([]Stored, error) {
	return store.pageOf(ctx, conversation, `m.conversation = ? AND (m.thread_ts IS NULL OR m.thread_ts = m.ts) AND m.deleted_at IS NULL ORDER BY m.ts DESC LIMIT ?`, conversation, limit)
}

// SetBlocks puts other blocks on a message as the messenger itself does —
// the buttons of a workflow's message giving way to who pressed one —
// without it counting as edited.
func (w *Writer) SetBlocks(conversation, ts int64, blocks string) error {
	_, err := w.exec(`UPDATE messages SET blocks = ? WHERE conversation = ? AND ts = ? AND deleted_at IS NULL`, blocks, conversation, ts)
	return err
}

// SetBroadcast puts a reply in its channel beside its thread, or takes it out
// of it again: its kind is the channel's broadcast or a reply's own.
func (w *Writer) SetBroadcast(conversation, ts int64, on bool) error {
	subtype, flag := "", 0
	if on {
		subtype, flag = "thread_broadcast", 1
	}
	_, err := w.exec(`UPDATE messages SET reply_broadcast = ?, subtype = ? WHERE conversation = ? AND ts = ? AND thread_ts IS NOT NULL
		AND thread_ts != ts AND subtype IN ('', 'thread_broadcast') AND deleted_at IS NULL`, flag, subtype, conversation, ts)
	return err
}
