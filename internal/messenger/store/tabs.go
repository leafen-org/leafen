package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Tab is something a conversation keeps at its top beside its messages: a
// canvas or a list, by its file's ID (Target), under its own name there
// (Label, "" for the file's title).
type Tab struct {
	ID     string
	Kind   string
	Target string
	Label  string
	// Title is the file's, and Empty says nothing is written in a canvas.
	Title string
	Empty bool
	// Quiet says a canvas tab tells its conversation nothing of its updates.
	Quiet bool
	// Hidden is a built-in tab's: shown whatever it holds (false), hidden
	// (true), or nil, shown once it holds something.
	Hidden *bool
}

// stepTabFiles finds the conversations a canvas or a list is a tab of: asked
// as it changes, and as it goes.
const stepTabFiles = `
CREATE INDEX conversation_tabs_file ON conversation_tabs(target) WHERE target IS NOT NULL;
`

// Tabs are a conversation's tabs in their order.
func (store *Store) Tabs(ctx context.Context, conversation int64) ([]Tab, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT t.id, t.kind, ifnull(t.target, ''), t.label, ifnull(f.title, ifnull(b.title, '')),
			ifnull(f.filetype = '`+CanvasFiletype+`' AND c.file IS NOT NULL AND ifnull(c.words, '') = '', 0), t.no_updates, t.hidden
		FROM conversation_tabs AS t
		LEFT JOIN files AS f ON f.id = t.target AND f.deleted_at IS NULL LEFT JOIN canvases AS c ON c.file = f.pk
		LEFT JOIN bookmarks AS b ON t.kind = 'bookmarks' AND b.id = t.target
		WHERE t.conversation = ? AND (t.kind IN ('pins', 'files', 'workflows') OR f.id IS NOT NULL OR b.id IS NOT NULL) ORDER BY t.position, t.created_at`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tabs := []Tab{}
	for rows.Next() {
		tab := Tab{}
		var hidden sql.NullBool
		if err := rows.Scan(&tab.ID, &tab.Kind, &tab.Target, &tab.Label, &tab.Title, &tab.Empty, &tab.Quiet, &hidden); err != nil {
			return nil, err
		}
		if hidden.Valid {
			tab.Hidden = &hidden.Bool
		}
		tabs = append(tabs, tab)
	}
	return tabs, rows.Err()
}

// AddTab puts a file at a conversation's top, after the tabs it has; one
// already there stays where it is, and its ID is answered.
func (w *Writer) AddTab(id string, conversation int64, kind, target, label string, by int64, at time.Time) (string, error) {
	var kept string
	err := w.row(`SELECT id FROM conversation_tabs WHERE conversation = ? AND kind = ? AND target = ?`, conversation, kind, target).Scan(&kept)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return kept, err
	}
	if err := w.keepShowing(conversation, at); err != nil {
		return "", err
	}
	_, err = w.exec(`INSERT INTO conversation_tabs (id, conversation, kind, target, label, position, created_by, created_at)
		SELECT ?, ?, ?, ?, ?, ifnull(max(position), 0) + 1, ?, ? FROM conversation_tabs WHERE conversation = ?`,
		id, conversation, kind, target, label, by, at.Unix(), conversation)
	return id, err
}

// RemoveTab takes a tab off a conversation's top; the file stays, a folder
// goes with what it holds.
func (w *Writer) RemoveTab(conversation int64, id string) error {
	var folder string
	if err := w.row(`SELECT target FROM conversation_tabs WHERE conversation = ? AND id = ? AND kind = 'bookmarks'`, conversation, id).Scan(&folder); err == nil {
		return w.RemoveFolder(conversation, folder)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	result, err := w.exec(`DELETE FROM conversation_tabs WHERE conversation = ? AND id = ?`, conversation, id)
	if err != nil {
		return err
	}
	if gone, err := result.RowsAffected(); err != nil || gone == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// RenameTab gives a tab a name of its own there, "" for the file's title.
func (w *Writer) RenameTab(conversation int64, id, label string) error {
	result, err := w.exec(`UPDATE conversation_tabs SET label = ? WHERE conversation = ? AND id = ?`, label, conversation, id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// TabsOrdered says whether a conversation's people put its tabs in an order
// of their own.
func (store *Store) TabsOrdered(ctx context.Context, conversation int64) (bool, error) {
	var ordered bool
	err := store.db.QueryRowContext(ctx, `SELECT tabs_ordered FROM conversations WHERE pk = ?`, conversation).Scan(&ordered)
	return ordered, err
}

// OrderTabs puts a conversation's tabs in the order of the IDs given, those
// not named after them as they were, and keeps that its people ordered them.
func (w *Writer) OrderTabs(conversation int64, ids []string) error {
	if _, err := w.exec(`UPDATE conversations SET tabs_ordered = 1 WHERE pk = ?`, conversation); err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE conversation_tabs SET position = position + ? WHERE conversation = ?`, len(ids), conversation); err != nil {
		return err
	}
	for i, id := range ids {
		if _, err := w.exec(`UPDATE conversation_tabs SET position = ? WHERE conversation = ? AND id = ?`, i, conversation, id); err != nil {
			return err
		}
	}
	return nil
}
