package store

import "errors"

// How many emoji one thing people react to — a message, a canvas's section —
// takes, as Slack's: the most different ones on it, and the most one person
// puts there. Without them whoever may react could write without end.
const (
	MostEmoji     = 50
	MostReactions = 23
	// mostGoneReacted is how many sections no longer in a canvas keep their
	// emoji, for one brought back by undoing to have them again.
	mostGoneReacted = 100
)

// ErrTooManyEmoji and ErrTooManyReactions are why one more isn't put on.
var (
	ErrTooManyEmoji     = errors.New("messenger: no room for another emoji there")
	ErrTooManyReactions = errors.New("messenger: a person has put all the emoji there they may")
)

// roomFor is whether a person may put an emoji on one thing: the rows of it
// are those of the table the condition leaves.
func (w *Writer) roomFor(name string, user int64, table, condition string, args ...any) error {
	kinds, theirs, there := 0, 0, false
	if err := w.row(`SELECT COUNT(DISTINCT name), COALESCE(SUM(user = ?), 0), COALESCE(MAX(name = ?), 0) FROM `+table+` WHERE `+condition,
		append([]any{user, name}, args...)...).Scan(&kinds, &theirs, &there); err != nil {
		return err
	}
	if theirs >= MostReactions {
		return ErrTooManyReactions
	}
	if !there && kinds >= MostEmoji {
		return ErrTooManyEmoji
	}
	return nil
}

// RoomToReact is whether a person may put an emoji they haven't on a message.
func (w *Writer) RoomToReact(conversation, ts int64, name string, user int64) error {
	return w.roomFor(name, user, "reactions", `conversation = ? AND ts = ?`, conversation, ts)
}

// RoomToReactInCanvas is the same of a canvas's section.
func (w *Writer) RoomToReactInCanvas(file int64, one CanvasReaction) error {
	return w.roomFor(one.Name, one.User, "canvas_reactions", `file = ? AND anchor = ?`, file, one.Anchor)
}

// DropGoneReactions lets go of the emoji on sections a canvas no longer has
// — standing are those it has —, but for the ones last reacted to.
func (w *Writer) DropGoneReactions(file int64, standing map[string]bool) error {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT anchor FROM canvas_reactions WHERE file = ? GROUP BY anchor ORDER BY MAX(created_at) DESC`, file)
	if err != nil {
		return err
	}
	gone := []string{}
	for rows.Next() {
		anchor := ""
		if err := rows.Scan(&anchor); err != nil {
			rows.Close()
			return err
		}
		if !standing[anchor] {
			gone = append(gone, anchor)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, anchor := range gone[min(mostGoneReacted, len(gone)):] {
		if _, err := w.exec(`DELETE FROM canvas_reactions WHERE file = ? AND anchor = ?`, file, anchor); err != nil {
			return err
		}
	}
	return nil
}
