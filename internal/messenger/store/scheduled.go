package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"
)

// Scheduled is a message someone scheduled to send later.
type Scheduled struct {
	ID           string
	Conversation int64
	ChannelID    string
	User         int64
	PostAt       int64
	Text         string
	// Blocks and Attachments are its blocks and attachments as JSON (rich text;
	// a forward's original), "" for none.
	Blocks      string
	Attachments string
	ThreadTS    int64
	Broadcast   bool
	CreatedAt   int64
	// Files are those it is to go with (scheduled_files.go).
	Files []File
	// Forwards are where the messages it forwards stand, in the order its
	// attachments have them (waiting_forwards.go).
	Forwards []MessageAt
}

// Schedule keeps a message to send at postAt (Unix seconds).
func (w *Writer) Schedule(message Scheduled, at time.Time) error {
	var thread any
	if message.ThreadTS != 0 {
		thread = message.ThreadTS
	}
	_, err := w.exec(`INSERT INTO scheduled_messages
		(id, conversation, user, post_at, text, blocks, attachments, thread_ts, reply_broadcast, created_at)
		VALUES (?, ?, ?, ?, ?, nullif(?, ''), nullif(?, ''), ?, ?, ?)`, message.ID, message.Conversation, message.User, message.PostAt,
		message.Text, message.Blocks, message.Attachments, thread, message.Broadcast, seconds(at))
	if err != nil {
		return err
	}
	if err := w.keepForwards("scheduled", message.ID, message.Forwards, false); err != nil {
		return err
	}
	return w.holdScheduled(message.ID, message.Files)
}

// Unschedule deletes a scheduled message of a person's that hasn't gone yet.
func (w *Writer) Unschedule(id string, user int64, at time.Time) error {
	result, err := w.exec(`UPDATE scheduled_messages SET deleted_at = ?
		WHERE id = ? AND user = ? AND sent_ts IS NULL AND deleted_at IS NULL`, seconds(at), id, user)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Sent marks a scheduled message as gone, at the time it was posted.
func (w *Writer) Sent(id string, ts int64) error {
	_, err := w.exec(`UPDATE scheduled_messages SET sent_ts = ? WHERE id = ?`, ts, id)
	return err
}

const scheduledColumns = `s.id, s.conversation, c.id, s.user, s.post_at, s.text, ifnull(s.blocks, ''), ifnull(s.attachments, ''),
	ifnull(s.thread_ts, 0), s.reply_broadcast, s.created_at`

// scheduled are the scheduled messages a condition picks, with their files
// and where what they forward stands, soonest first: at most so many (-1 for all).
func (store *Store) scheduled(ctx context.Context, most int, query string, args ...any) ([]Scheduled, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+scheduledColumns+` FROM scheduled_messages AS s JOIN conversations AS c ON c.pk = s.conversation
		WHERE `+query+` ORDER BY s.post_at, s.id LIMIT `+strconv.Itoa(most), args...)
	if err != nil {
		return nil, err
	}
	list, err := scanScheduled(rows)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(list))
	for at, item := range list {
		ids[at] = item.ID
	}
	forwards, err := store.forwardsOf(ctx, "scheduled", ids)
	if err != nil {
		return nil, err
	}
	for at := range list {
		list[at].Forwards = forwards[list[at].ID]
	}
	return list, store.gatherScheduled(ctx, list)
}

func scanScheduled(rows *sql.Rows) ([]Scheduled, error) {
	defer rows.Close()
	list := []Scheduled{}
	for rows.Next() {
		item := Scheduled{}
		if err := rows.Scan(&item.ID, &item.Conversation, &item.ChannelID, &item.User, &item.PostAt, &item.Text, &item.Blocks,
			&item.Attachments, &item.ThreadTS, &item.Broadcast, &item.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// ScheduledBy are a person's messages waiting to go, soonest first; in one
// conversation when conversation is not 0.
func (store *Store) ScheduledBy(ctx context.Context, user, conversation int64) ([]Scheduled, error) {
	return store.scheduled(ctx, -1, `s.user = ? AND s.sent_ts IS NULL AND s.deleted_at IS NULL AND (? = 0 OR s.conversation = ?)`, user, conversation, conversation)
}

// Due are the scheduled messages whose time has come, but for those not to
// be tried now (later): on their way, or waiting to be tried again — so
// those that can't go keep none behind them waiting.
func (store *Store) Due(ctx context.Context, now time.Time, later []string) ([]Scheduled, error) {
	skipped, err := json.Marshal(append([]string{}, later...))
	if err != nil {
		return nil, err
	}
	return store.scheduled(ctx, 200, `s.post_at <= ? AND s.sent_ts IS NULL AND s.deleted_at IS NULL AND s.id NOT IN (SELECT value FROM json_each(?))`, now.Unix(), string(skipped))
}

// Waiting says whether a scheduled message is still to go; within a write it
// claims it, since writes take the file one at a time.
func (w *Writer) Waiting(id string) (bool, error) {
	var found int
	err := w.row(`SELECT 1 FROM scheduled_messages WHERE id = ? AND sent_ts IS NULL AND deleted_at IS NULL`, id).Scan(&found)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}
