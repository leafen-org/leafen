package store

import (
	"errors"
	"time"
)

// Everything read at once, and taken back.

// ReadBefore is how far a person had read a conversation, by its ID, as it was
// read to its end with the rest.
type ReadBefore struct {
	Conversation string `json:"channel"`
	TS           int64  `json:"ts"`
}

// ReadAll reads every conversation a person is in to its newest message, and
// all of their activity — of messages, of threads, of what else called on them
// — at one time, by which UnreadAll knows it again. It answers how far they
// had read each conversation that had something unread.
func (w *Writer) ReadAll(user int64, at time.Time) ([]ReadBefore, error) {
	stmt, err := w.prepare(`SELECT c.id, m.last_read FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation
		WHERE m.user = ? AND c.latest_ts > m.last_read`)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(w.ctx, user)
	if err != nil {
		return nil, err
	}
	before := []ReadBefore{}
	for rows.Next() {
		one := ReadBefore{}
		if err := rows.Scan(&one.Conversation, &one.TS); err != nil {
			rows.Close()
			return nil, err
		}
		before = append(before, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	if _, err := w.exec(`UPDATE conversation_members SET last_read = c.latest_ts FROM conversations AS c
		WHERE c.pk = conversation_members.conversation AND conversation_members.user = ? AND c.latest_ts > conversation_members.last_read`, user); err != nil {
		return nil, err
	}
	result, err := w.exec(`UPDATE activity INDEXED BY activity_place SET read_at = ? WHERE user = ? AND read_at IS NULL`, at.UnixMicro(), user)
	if err != nil {
		return nil, err
	}
	if changed, _ := result.RowsAffected(); changed > 0 {
		w.noticeTo(user)
	}
	return before, nil
}

// UnreadAll takes ReadAll back: each conversation read as far as it had been,
// never further than it is, and what was read at that time unread again.
func (w *Writer) UnreadAll(user int64, at time.Time, before []ReadBefore) error {
	for _, one := range before {
		if _, err := w.exec(`UPDATE conversation_members SET last_read = ? WHERE user = ? AND last_read > ?
			AND conversation = (SELECT pk FROM conversations WHERE id = ?)`, one.TS, user, one.TS, one.Conversation); err != nil {
			return err
		}
	}
	if _, err := w.exec(`UPDATE activity SET read_at = NULL WHERE user = ? AND read_at = ?`, user, at.UnixMicro()); err != nil {
		return err
	}
	w.noticeTo(user)
	return nil
}
