package store

import (
	"context"
	"time"
)

// stepCanvasReactions keeps the emoji people put on a canvas's sections, as
// on a message: each person one of a name at a section, with the words they
// put it on.
const stepCanvasReactions = `
CREATE TABLE canvas_reactions (
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	anchor TEXT NOT NULL,
	name TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	quote TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	PRIMARY KEY (file, anchor, name, user)
) STRICT, WITHOUT ROWID;
`

// CanvasReaction is one person's emoji on a canvas's section (Anchor), over
// the words it was put on (Quote).
type CanvasReaction struct {
	Anchor string
	Name   string
	User   int64
	Quote  string
}

// CanvasReactions are a canvas's reactions, the oldest first.
func (store *Store) CanvasReactions(ctx context.Context, file int64) ([]CanvasReaction, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT anchor, name, user, quote FROM canvas_reactions WHERE file = ? ORDER BY created_at, name, user`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []CanvasReaction{}
	for rows.Next() {
		one := CanvasReaction{}
		if err := rows.Scan(&one.Anchor, &one.Name, &one.User, &one.Quote); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// ReactInCanvas puts a person's emoji on a section where there is room for it
// (reaction_limits.go), or takes it off; false when it was so already.
func (w *Writer) ReactInCanvas(file int64, one CanvasReaction, add bool, at time.Time) (bool, error) {
	query, args := `DELETE FROM canvas_reactions WHERE file = ? AND anchor = ? AND name = ? AND user = ?`, []any{file, one.Anchor, one.Name, one.User}
	if add {
		there := false
		if err := w.row(`SELECT EXISTS (SELECT 1 FROM canvas_reactions WHERE file = ? AND anchor = ? AND name = ? AND user = ?)`, args...).Scan(&there); err != nil || there {
			return false, err
		}
		if err := w.RoomToReactInCanvas(file, one); err != nil {
			return false, err
		}
		query = `INSERT INTO canvas_reactions (file, anchor, name, user, quote, created_at) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`
		args = append(args, one.Quote, at.UnixMilli())
	}
	result, err := w.exec(query, args...)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed > 0, err
}
