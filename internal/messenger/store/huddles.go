package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepHuddles ties a huddle to the message that stands for it in its
// conversation, and finds those going on.
const stepHuddles = `
ALTER TABLE calls ADD COLUMN ts INTEGER;
CREATE UNIQUE INDEX calls_open ON calls(conversation) WHERE ended_at IS NULL AND kind = 'huddle';
CREATE INDEX call_participants_user ON call_participants(user, joined_at) WHERE user IS NOT NULL;
`

// stepHuddleThreads keeps the thread a huddle began in, whose reply stands
// for it there and in its conversation.
const stepHuddleThreads = `
ALTER TABLE calls ADD COLUMN thread_ts INTEGER;
`

// Huddle is a conversation's huddle: who started it and when, its topic, the
// message that stands for it, the thread it began in (0 for none: the
// conversation's own, its message the thread), and when it ended (0 while it
// goes on). Times are Unix seconds.
type Huddle struct {
	ID                 string
	Conversation, TS   int64
	Thread             int64
	CreatedBy          int64
	Topic              string
	StartedAt, EndedAt int64
}

// ThreadRoot is the thread its people write in: the one it began in, else
// its own message's.
func (one Huddle) ThreadRoot() int64 {
	if one.Thread != 0 {
		return one.Thread
	}
	return one.TS
}

const huddleColumns = `c.id, ifnull(c.conversation, 0), ifnull(c.ts, 0), ifnull(c.thread_ts, 0), ifnull(c.created_by, 0), c.title, c.started_at, ifnull(c.ended_at, 0)`

// huddleFields are where a row of huddleColumns goes.
func (one *Huddle) huddleFields() []any {
	return []any{&one.ID, &one.Conversation, &one.TS, &one.Thread, &one.CreatedBy, &one.Topic, &one.StartedAt, &one.EndedAt}
}

func scanHuddle(scan func(...any) error) (Huddle, error) {
	one := Huddle{}
	err := scan(one.huddleFields()...)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// StartHuddle begins a huddle in a conversation, or in a thread of it;
// ErrTaken when one goes on there.
func (w *Writer) StartHuddle(one Huddle) error {
	var thread any
	if one.Thread != 0 {
		thread = one.Thread
	}
	result, err := w.exec(`INSERT INTO calls (id, conversation, kind, created_by, title, started_at, ts, thread_ts) VALUES (?, ?, 'huddle', ?, ?, ?, ?, ?)
		ON CONFLICT (conversation) WHERE ended_at IS NULL AND kind = 'huddle' DO NOTHING`, one.ID, one.Conversation, one.CreatedBy, one.Topic, one.StartedAt, one.TS, thread)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrTaken
}

// ErrTaken is what another already has.
var ErrTaken = errors.New("messenger store: taken")

// JoinHuddle and LeaveHuddle note when someone came and went.
func (w *Writer) JoinHuddle(id string, user int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO call_participants (call, user, joined_at)
		SELECT ?1, ?2, ?3 WHERE NOT EXISTS (SELECT 1 FROM call_participants WHERE call = ?1 AND user = ?2 AND left_at IS NULL)`, id, user, at.Unix())
	return err
}

func (w *Writer) LeaveHuddle(id string, user int64, at time.Time) error {
	_, err := w.exec(`UPDATE call_participants SET left_at = ? WHERE call = ? AND user = ? AND left_at IS NULL`, at.Unix(), id, user)
	return err
}

// EndHuddle ends one, whoever was still in it out of it.
func (w *Writer) EndHuddle(id string, at time.Time) error {
	if _, err := w.exec(`UPDATE call_participants SET left_at = ? WHERE call = ? AND left_at IS NULL`, at.Unix(), id); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE calls SET ended_at = ? WHERE id = ? AND ended_at IS NULL`, at.Unix(), id)
	return err
}

// SetHuddleTopic says what a huddle is about.
func (w *Writer) SetHuddleTopic(id, topic string) error {
	_, err := w.exec(`UPDATE calls SET title = ? WHERE id = ?`, topic, id)
	return err
}

// HuddleByID is a huddle by its ID, ErrNotFound when there is none.
func (store *Store) HuddleByID(ctx context.Context, id string) (Huddle, error) {
	return scanHuddle(store.db.QueryRowContext(ctx, `SELECT `+huddleColumns+` FROM calls AS c WHERE c.id = ? AND c.kind = 'huddle'`, id).Scan)
}

// OpenHuddle is the one going on in a conversation, ErrNotFound for none.
func (store *Store) OpenHuddle(ctx context.Context, conversation int64) (Huddle, error) {
	return scanHuddle(store.db.QueryRowContext(ctx, `SELECT `+huddleColumns+` FROM calls AS c WHERE c.conversation = ? AND c.ended_at IS NULL AND c.kind = 'huddle'`, conversation).Scan)
}

// OpenHuddles are all those going on.
func (store *Store) OpenHuddles(ctx context.Context) ([]Huddle, error) {
	return store.huddles(ctx, `WHERE c.ended_at IS NULL AND c.kind = 'huddle'`)
}

// HuddlesOf are the huddles in the conversations a person is in: those going
// on, then those of late they took part in, from before a time on.
func (store *Store) HuddlesOf(ctx context.Context, user, before int64, limit int) (open, past []Huddle, err error) {
	open, err = store.OpenHuddlesOf(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	past, err = store.huddles(ctx, `JOIN conversation_members AS cm ON cm.conversation = c.conversation AND cm.user = ?1
		WHERE c.kind = 'huddle' AND c.ended_at IS NOT NULL AND c.started_at < ?2 AND c.id IN (SELECT call FROM call_participants WHERE user = ?1) ORDER BY c.started_at DESC LIMIT ?3`, user, before, limit)
	return open, past, err
}

// OpenHuddlesOf are the huddles going on in the conversations a person is
// in, the latest first.
func (store *Store) OpenHuddlesOf(ctx context.Context, user int64) ([]Huddle, error) {
	return store.huddles(ctx, `JOIN conversation_members AS cm ON cm.conversation = c.conversation AND cm.user = ? WHERE c.ended_at IS NULL AND c.kind = 'huddle' ORDER BY c.started_at DESC`, user)
}

func (store *Store) huddles(ctx context.Context, where string, args ...any) ([]Huddle, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+huddleColumns+` FROM calls AS c `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Huddle{}
	for rows.Next() {
		one, err := scanHuddle(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// HuddlePeople are those who took part in a huddle, as they came, and those
// in it now.
func (store *Store) HuddlePeople(ctx context.Context, id string) (all, now []int64, err error) {
	rows, err := store.db.QueryContext(ctx, `SELECT user, max(left_at IS NULL) FROM call_participants WHERE call = ? AND user IS NOT NULL GROUP BY user ORDER BY min(id)`, id)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var user int64
		var here bool
		if err := rows.Scan(&user, &here); err != nil {
			return nil, nil, err
		}
		all = append(all, user)
		if here {
			now = append(now, user)
		}
	}
	return all, now, rows.Err()
}

// InOrg is a person's profile in one organization.
type InOrg struct {
	User int64
	Org  string
}

// StatusesOutHuddles are the profiles whose status is still the one a huddle
// puts on (its canonical words) though no huddle going on has them in it.
func (store *Store) StatusesOutHuddles(ctx context.Context, canonical string) ([]InOrg, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT p.user, p.org FROM profiles AS p WHERE p.status_canonical = ?
		AND NOT EXISTS (SELECT 1 FROM call_participants AS cp JOIN calls AS c ON c.id = cp.call
			WHERE cp.user = p.user AND cp.left_at IS NULL AND c.ended_at IS NULL AND c.kind = 'huddle')`, canonical)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []InOrg{}
	for rows.Next() {
		var one InOrg
		if err := rows.Scan(&one.User, &one.Org); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}
