package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// stepCanvasSaid keeps what a canvas's update lines have told of it — the
// blocks worth a line it had when one was last looked for — and which of a
// conversation's canvas tabs say nothing of their updates there.
const stepCanvasSaid = `
CREATE TABLE canvas_said (
	canvas INTEGER PRIMARY KEY REFERENCES files(pk) ON DELETE CASCADE,
	noted TEXT NOT NULL
) STRICT;
ALTER TABLE conversation_tabs ADD COLUMN no_updates INTEGER NOT NULL DEFAULT 0;
`

// CanvasNoted are the blocks a canvas's update lines last saw; known is
// false while none was ever looked for.
func (store *Store) CanvasNoted(ctx context.Context, canvas int64) (noted []string, known bool, err error) {
	var kept string
	err = store.db.QueryRowContext(ctx, `SELECT noted FROM canvas_said WHERE canvas = ?`, canvas).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return noted, true, json.Unmarshal([]byte(kept), &noted)
}

// NoteCanvas keeps the blocks a canvas's update lines have seen now.
func (w *Writer) NoteCanvas(canvas int64, noted []string) error {
	kept, err := json.Marshal(noted)
	if err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO canvas_said (canvas, noted) VALUES (?, ?) ON CONFLICT (canvas) DO UPDATE SET noted = excluded.noted`, canvas, string(kept))
	return err
}

// CanvasTab is a conversation a canvas is a tab of, and whether that tab
// says its updates there.
type CanvasTab struct {
	Conversation int64
	ID           string
	Quiet        bool
}

// CanvasTabs are the tabs a canvas is, of conversations not archived.
func (store *Store) CanvasTabs(ctx context.Context, file string) ([]CanvasTab, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT t.conversation, t.id, t.no_updates FROM conversation_tabs AS t
		JOIN conversations AS c ON c.pk = t.conversation AND c.archived_at IS NULL
		WHERE t.kind = 'canvas' AND t.target = ?`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tabs := []CanvasTab{}
	for rows.Next() {
		tab := CanvasTab{}
		if err := rows.Scan(&tab.Conversation, &tab.ID, &tab.Quiet); err != nil {
			return nil, err
		}
		tabs = append(tabs, tab)
	}
	return tabs, rows.Err()
}

// SetTabUpdates says whether a canvas tab tells its conversation of the
// canvas's updates.
func (w *Writer) SetTabUpdates(conversation int64, id string, said bool) error {
	result, err := w.exec(`UPDATE conversation_tabs SET no_updates = ? WHERE conversation = ? AND id = ? AND kind = 'canvas'`, !said, conversation, id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// LatestMessage is a conversation's newest message (not a reply), ErrNotFound
// for none.
func (store *Store) LatestMessage(ctx context.Context, conversation int64) (Stored, error) {
	var ts int64
	err := store.db.QueryRowContext(ctx, `SELECT ts FROM messages WHERE conversation = ? AND lane = 0 AND deleted_at IS NULL
		ORDER BY ts DESC LIMIT 1`, conversation).Scan(&ts)
	if errors.Is(err, sql.ErrNoRows) {
		return Stored{}, ErrNotFound
	}
	if err != nil {
		return Stored{}, err
	}
	return store.Message(ctx, conversation, ts)
}
