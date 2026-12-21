package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Todo is a person's to-do: a message they set a reminder on (or words of
// their own), when it is due, and whether it is done.
type Todo struct {
	ID    string
	Title string
	Done  bool
	DueAt int64
	// SnoozedUntil is when a to-do put off comes back, 0 for one that isn't.
	SnoozedUntil int64
	Conversation int64
	ChannelID    string
	TS           int64
	CreatedAt    int64
	CompletedAt  int64
	// Text is the message's words, for the to-do's row; MessageGone says
	// the message was deleted since; Writer is who wrote it (their ID), whom
	// the reader may have hidden.
	Text        string
	MessageGone bool
	Writer      string
	// File is the file a to-do is of (a canvas's or a list's ⋮), and its kind;
	// Record, the list's item it is of.
	File      string
	FileType  string
	FileTitle string
	Record    string
}

// AddTodo makes a person's to-do; a message they have one on already takes
// the new due time and is open again. It answers the to-do's ID.
func (w *Writer) AddTodo(id string, user int64, title string, due time.Time, conversation, ts int64, at time.Time) (string, error) {
	var dueAt any
	if !due.IsZero() {
		dueAt = due.Unix()
	}
	if conversation != 0 {
		var found string
		err := w.row(`SELECT id FROM todos WHERE user = ? AND conversation = ? AND ts = ?`, user, conversation, ts).Scan(&found)
		if err == nil {
			_, err = w.exec(`UPDATE todos SET due_at = ?, status = 'open', completed_at = NULL, updated_at = ? WHERE id = ?`, dueAt, at.Unix(), found)
			return found, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	var where, when any
	if conversation != 0 {
		where, when = conversation, ts
	}
	_, err := w.exec(`INSERT INTO todos (id, user, title, due_at, conversation, ts, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, user, title, dueAt, where, when, at.Unix(), at.Unix())
	return id, err
}

// stepTodoSnoozed keeps a to-do put off until a time, as Slack's
// todos.update with status snoozed.
const stepTodoSnoozed = `ALTER TABLE todos ADD COLUMN snoozed_until INTEGER;`

// CompleteTodo marks one of a person's to-dos done, or open again — no longer
// put off either way; ErrNotFound when it isn't theirs.
func (w *Writer) CompleteTodo(id string, user int64, done bool, at time.Time) error {
	status, completed := "open", any(nil)
	if done {
		status, completed = "completed", at.Unix()
	}
	result, err := w.exec(`UPDATE todos SET status = ?, completed_at = ?, snoozed_until = NULL, updated_at = ? WHERE id = ? AND user = ?`,
		status, completed, at.Unix(), id, user)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateTodo changes one of a person's to-dos: its due time when due is
// given (the zero time takes the reminder away), its words when title is;
// ErrNotFound when it isn't theirs.
func (w *Writer) UpdateTodo(id string, user int64, due *time.Time, title *string, at time.Time) error {
	sets, args := []string{"updated_at = ?"}, []any{at.Unix()}
	if due != nil {
		var dueAt any
		if !due.IsZero() {
			dueAt = due.Unix()
		}
		sets, args = append(sets, "due_at = ?"), append(args, dueAt)
	}
	if title != nil {
		sets, args = append(sets, "title = ?"), append(args, *title)
	}
	result, err := w.exec(`UPDATE todos SET `+strings.Join(sets, ", ")+` WHERE id = ? AND user = ?`, append(args, id, user)...)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return ErrNotFound
	}
	if due != nil && (due.IsZero() || due.After(at)) {
		return w.dropReminder(user, id)
	}
	return nil
}

// dropReminder takes a to-do's reminder off its person's activity, as what
// it reminded of is gone or moved.
func (w *Writer) dropReminder(user int64, id string) error {
	result, err := w.exec(`DELETE FROM activity WHERE user = ? AND key = ? AND key != ''`, user, "todo:"+id)
	if err != nil {
		return err
	}
	if gone, _ := result.RowsAffected(); gone > 0 {
		w.noticeTo(user)
	}
	return nil
}

// SnoozeTodo puts one of a person's to-dos off until a time, open; ErrNotFound
// when it isn't theirs.
func (w *Writer) SnoozeTodo(id string, user int64, until, at time.Time) error {
	result, err := w.exec(`UPDATE todos SET status = 'open', completed_at = NULL, snoozed_until = ?, updated_at = ? WHERE id = ? AND user = ?`,
		until.Unix(), at.Unix(), id, user)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return ErrNotFound
	}
	return nil
}

// TodoOn is the id of a person's to-do of a message, "" for none.
func (store *Store) TodoOn(ctx context.Context, user, conversation, ts int64) (string, error) {
	var id string
	err := store.db.QueryRowContext(ctx, `SELECT id FROM todos WHERE user = ? AND conversation = ? AND ts = ?`, user, conversation, ts).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// RemoveTodo lets one of a person's to-dos go, its reminder with it;
// ErrNotFound when it isn't theirs.
func (w *Writer) RemoveTodo(id string, user int64) error {
	result, err := w.exec(`DELETE FROM todos WHERE id = ? AND user = ?`, id, user)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return ErrNotFound
	}
	return w.dropReminder(user, id)
}

// Todos are a person's to-dos: the open ones by due time (those without one
// last), then the done ones, the latest done first.
func (store *Store) Todos(ctx context.Context, user int64) ([]Todo, error) {
	return store.todos(ctx, user, "")
}

// TodosIn are a person's to-dos of a status at a time (Unix seconds):
// "completed", "snoozed" (put off past it), "pending" (the rest) — read
// without the others, those done above all, which only grow.
func (store *Store) TodosIn(ctx context.Context, user int64, status string, at int64) ([]Todo, error) {
	which := map[string]string{
		"completed": ` AND t.status = 'completed'`,
		"snoozed":   ` AND t.status != 'completed' AND ifnull(t.snoozed_until, 0) > ?3`,
		"pending":   ` AND t.status != 'completed' AND ifnull(t.snoozed_until, 0) <= ?3`,
	}[status]
	return store.todosWhere(ctx, `t.user = ?1 AND ?2 = ?2 AND ?3 = ?3`+which, user, "", at)
}

// TodoOf is one of a person's to-dos, read alone.
func (store *Store) TodoOf(ctx context.Context, user int64, id string) (Todo, error) {
	if id == "" {
		return Todo{}, ErrNotFound
	}
	todos, err := store.todos(ctx, user, id)
	if err != nil || len(todos) == 0 {
		return Todo{}, errors.Join(err, ErrNotFound)
	}
	return todos[0], nil
}

// todos are a person's to-dos, or the one id names.
func (store *Store) todos(ctx context.Context, user int64, id string) ([]Todo, error) {
	which := `t.user = ?1 AND ?2 = ?2 AND ?3 = ?3`
	if id != "" {
		which = `t.id = ?2 AND t.user = ?1 AND ?3 = ?3`
	}
	return store.todosWhere(ctx, which, user, id, 0)
}

func (store *Store) todosWhere(ctx context.Context, which string, user int64, id string, at int64) ([]Todo, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT t.id, t.title, t.status = 'completed', ifnull(t.due_at, 0), ifnull(t.snoozed_until, 0), ifnull(t.conversation, 0),
		ifnull(c.id, ''), ifnull(t.ts, 0), t.created_at, ifnull(t.completed_at, 0), ifnull(m.text, ''),
		t.conversation IS NOT NULL AND (m.id IS NULL OR m.deleted_at IS NOT NULL), ifnull(t.file, ''), ifnull(f.filetype, ''), ifnull(f.title, ''), ifnull(t.record, ''),
		ifnull(u.id, '')
		FROM todos AS t LEFT JOIN conversations AS c ON c.pk = t.conversation
		LEFT JOIN messages AS m ON m.conversation = t.conversation AND m.ts = t.ts
		LEFT JOIN users AS u ON u.pk = m.user
		LEFT JOIN files AS f ON f.id = t.file
		WHERE `+which+`
		ORDER BY t.status = 'completed', t.completed_at DESC, t.due_at IS NULL, t.due_at, t.created_at`, user, id, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	todos := []Todo{}
	for rows.Next() {
		todo := Todo{}
		if err := rows.Scan(&todo.ID, &todo.Title, &todo.Done, &todo.DueAt, &todo.SnoozedUntil, &todo.Conversation, &todo.ChannelID, &todo.TS,
			&todo.CreatedAt, &todo.CompletedAt, &todo.Text, &todo.MessageGone, &todo.File, &todo.FileType, &todo.FileTitle, &todo.Record, &todo.Writer); err != nil {
			return nil, err
		}
		todos = append(todos, todo)
	}
	return todos, rows.Err()
}
