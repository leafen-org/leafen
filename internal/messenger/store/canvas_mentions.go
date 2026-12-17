package store

import "context"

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

// SetCanvasMentions keeps who a canvas names now: one named again after
// being taken out is told again.
func (w *Writer) SetCanvasMentions(file int64, now [][2]string) error {
	if _, err := w.exec(`DELETE FROM canvas_mentions WHERE file = ?`, file); err != nil {
		return err
	}
	for _, one := range now {
		if _, err := w.exec(`INSERT INTO canvas_mentions (file, user, section) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, file, one[0], one[1]); err != nil {
			return err
		}
	}
	return nil
}
