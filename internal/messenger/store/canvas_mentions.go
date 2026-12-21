package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// stepCanvasMentions keeps who a canvas's sections name and were told of it,
// so each is told once, when first named there (Slack's document_mention).
const stepCanvasMentions = `
CREATE TABLE canvas_mentions (
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	user TEXT NOT NULL,
	section TEXT NOT NULL,
	PRIMARY KEY (file, user, section)
) STRICT, WITHOUT ROWID;
`

// CanvasMentionsTold are the people a canvas named and told of it, as
// user and section.
func (store *Store) CanvasMentionsTold(ctx context.Context, file int64) (map[[2]string]bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT user, section FROM canvas_mentions WHERE file = ?`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	told := map[[2]string]bool{}
	for rows.Next() {
		var user, section string
		if err := rows.Scan(&user, &section); err != nil {
			return nil, err
		}
		told[[2]string{user, section}] = true
	}
	return told, rows.Err()
}

// ChangeCanvasMentions keeps who a canvas names as it changed: those newly
// named, and those no longer — one named again after being taken out is
// told again.
func (w *Writer) ChangeCanvasMentions(file int64, added, gone [][2]string) error {
	for _, one := range gone {
		if _, err := w.exec(`DELETE FROM canvas_mentions WHERE file = ? AND user = ? AND section = ?`, file, one[0], one[1]); err != nil {
			return err
		}
	}
	for _, one := range added {
		if _, err := w.exec(`INSERT INTO canvas_mentions (file, user, section) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, file, one[0], one[1]); err != nil {
			return err
		}
	}
	return nil
}

// CanvasMention is what an activity item of someone named in a canvas keeps:
// the canvas's ID, the section they are named in and its words then.
type CanvasMention struct {
	File    string `json:"file"`
	Section string `json:"section"`
	Line    string `json:"line"`
}

// NoteCanvasMention puts on someone's activity that a person named them in a
// section of a canvas: one item a canvas, the latest section in it.
func (w *Writer) NoteCanvasMention(user, file, editor int64, one CanvasMention, at time.Time) error {
	detail, err := json.Marshal(one)
	if err != nil {
		return err
	}
	return w.putActivity(user, Activity{Key: fmt.Sprintf("v:%d", file), Kind: ActivityCanvas, Actor: editor, Detail: string(detail), At: at.UnixMicro()})
}
