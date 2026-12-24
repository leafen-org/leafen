package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// stepListItemNotes keeps, for a list's items, what each person asked to
// hear of one (all of it, its comments, its fields' changes or none of it),
// each change made to an item's fields — who, when and the fields as they
// were set — and the item a to-do of a list is about.
const stepListItemNotes = `
CREATE TABLE list_item_follows (
	item INTEGER NOT NULL REFERENCES list_items(pk) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	level TEXT NOT NULL CHECK (level IN ('all', 'comments', 'fields', 'none')),
	PRIMARY KEY (item, user)
) STRICT, WITHOUT ROWID;
CREATE TABLE list_item_changes (
	pk INTEGER PRIMARY KEY,
	item INTEGER NOT NULL REFERENCES list_items(pk) ON DELETE CASCADE,
	user INTEGER REFERENCES users(pk),
	at INTEGER NOT NULL,
	cells TEXT NOT NULL
) STRICT;
CREATE INDEX list_item_changes_item ON list_item_changes(item, at);
ALTER TABLE todos ADD COLUMN record TEXT;
`

// What a person hears of a list's item.
const (
	FollowAll      = "all"
	FollowComments = "comments"
	FollowFields   = "fields"
	FollowNone     = "none"
)

// ActivityListUpdate is an item whose fields someone changed, on the
// activity of those who asked to hear of it.
const ActivityListUpdate = "list_record_updated"

// FollowsOfItem is what each person asked to hear of an item, by their
// number; those who asked nothing aren't in it.
func (w *Writer) FollowsOfItem(item int64) (map[int64]string, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT user, level FROM list_item_follows WHERE item = ?`, item)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	follows := map[int64]string{}
	for rows.Next() {
		var user int64
		var level string
		if err := rows.Scan(&user, &level); err != nil {
			return nil, err
		}
		follows[user] = level
	}
	return follows, rows.Err()
}

// ItemFollow is what a person asked to hear of an item, "" when nothing.
func (store *Store) ItemFollow(ctx context.Context, item, user int64) (string, error) {
	level := ""
	err := store.db.QueryRowContext(ctx, `SELECT level FROM list_item_follows WHERE item = ? AND user = ?`, item, user).Scan(&level)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return level, err
}

// FollowItem keeps what a person asks to hear of an item.
func (w *Writer) FollowItem(item, user int64, level string) error {
	_, err := w.exec(`INSERT INTO list_item_follows (item, user, level) VALUES (?, ?, ?) ON CONFLICT (item, user) DO UPDATE SET level = excluded.level`,
		item, user, level)
	return err
}

// ItemChange is one change to an item's fields: who made it, when (in
// seconds) and the cells it set, by their column (a null for one emptied).
type ItemChange struct {
	User  int64
	At    int64
	Cells map[string]json.RawMessage
}

// NoteItemChange keeps a change to an item's fields.
func (w *Writer) NoteItemChange(item, user int64, at time.Time, cells map[string]json.RawMessage) error {
	text, err := json.Marshal(cells)
	if err != nil {
		return err
	}
	var by any
	if user != 0 {
		by = user
	}
	_, err = w.exec(`INSERT INTO list_item_changes (item, user, at, cells) VALUES (?, ?, ?, ?)`, item, by, at.Unix(), string(text))
	return err
}

// StoodInCell says whether an item's cell once held an ID, by the changes made
// to it.
func (store *Store) StoodInCell(ctx context.Context, item int64, column, id string) (bool, error) {
	var stood bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM list_item_changes AS c, json_each(c.cells, '$."'||?2||'"') AS held
		WHERE c.item = ?1 AND held.value = ?3)`, item, column, id).Scan(&stood)
	return stood, err
}

// ItemChanges are the changes made to an item's fields, the newest first,
// those older than before (a change's number; 0 for the newest), at most
// limit; and the number of the last one given.
func (store *Store) ItemChanges(ctx context.Context, item, before int64, limit int) ([]ItemChange, int64, error) {
	if before <= 0 {
		before = 1 << 62
	}
	rows, err := store.db.QueryContext(ctx, `SELECT pk, ifnull(user, 0), at, cells FROM list_item_changes WHERE item = ? AND pk < ? ORDER BY pk DESC LIMIT ?`,
		item, before, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	changes, last := []ItemChange{}, int64(0)
	for rows.Next() {
		change, cells := ItemChange{}, ""
		if err := rows.Scan(&last, &change.User, &change.At, &cells); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal([]byte(cells), &change.Cells); err != nil {
			return nil, 0, err
		}
		changes = append(changes, change)
	}
	return changes, last, rows.Err()
}

// NoteItemUpdated puts an item whose fields someone changed on the activity
// of one who asked to hear of it: one item for it, the newest change.
func (w *Writer) NoteItemUpdated(user, actor int64, list, item string, columns []string, at time.Time) error {
	detail, err := json.Marshal(map[string]any{"list": list, "item": item, "columns": columns})
	if err != nil {
		return err
	}
	return w.putActivity(user, Activity{Key: updatedKey + item, Kind: ActivityListUpdate, Actor: actor, Detail: string(detail), At: at.UnixMicro()})
}

// AddItemTodo makes a person's to-do of a list's item, due when given;
// one they have on it already takes the new due time and is open again.
func (w *Writer) AddItemTodo(id string, user int64, title, list, record string, due time.Time, at time.Time) (string, error) {
	var dueAt any
	if !due.IsZero() {
		dueAt = due.Unix()
	}
	var found string
	err := w.row(`SELECT id FROM todos WHERE user = ? AND file = ? AND record = ?`, user, list, record).Scan(&found)
	if err == nil {
		_, err = w.exec(`UPDATE todos SET due_at = ?, status = 'open', completed_at = NULL, snoozed_until = NULL, updated_at = ? WHERE id = ?`,
			dueAt, at.Unix(), found)
		return found, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	_, err = w.exec(`INSERT INTO todos (id, user, title, due_at, file, record, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, user, title, dueAt, list, record, at.Unix(), at.Unix())
	return id, err
}

// ItemTodo is a person's open to-do of a list's item, if they have one.
func (store *Store) ItemTodo(ctx context.Context, user int64, list, record string) (Todo, bool, error) {
	todos, err := store.todosWhere(ctx, `t.user = ?1 AND t.file || ' ' || t.record = ?2 AND t.status = 'open' AND ?3 = ?3`, user, list+" "+record, 0)
	if err != nil || len(todos) == 0 {
		return Todo{}, false, err
	}
	return todos[0], true, nil
}

// WroteOnItem is whether a person wrote in a thread on a list's item.
func (store *Store) WroteOnItem(ctx context.Context, file int64, item string, user int64) (bool, error) {
	wrote := false
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_comments WHERE file = ? AND anchor = ? AND user = ?)`, file, item, user).Scan(&wrote)
	return wrote, err
}

// WroteOnItem are who wrote in the threads on a list's item.
func (w *Writer) WroteOnItem(file int64, item string) ([]int64, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT DISTINCT user FROM file_comments WHERE file = ? AND anchor = ?`, file, item)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []int64{}
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		people = append(people, user)
	}
	return people, rows.Err()
}
