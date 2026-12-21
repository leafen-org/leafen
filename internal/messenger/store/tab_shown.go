package store

import (
	"database/sql"
	"errors"
	"time"
)

// stepTabShown keeps whether a conversation's built-in tab — its pins, its
// files and links, its workflows — is shown at its top whatever it holds
// (0), hidden (1), or (NULL) shown as soon as it holds something, as
// Slack's tab manager sets them; a built-in tab's row is made the first
// time one is ordered or shown.
const stepTabShown = `
ALTER TABLE conversation_tabs ADD COLUMN hidden INTEGER;
`

// BuiltInTabs are the kinds of tab a conversation has of itself, in the
// order they come after its other tabs until they are moved.
var BuiltInTabs = []string{"pins", "workflows", "files"}

// BuiltInTab is a conversation's tab of a built-in kind; the first time one
// is asked for, all three are kept after its other tabs in their order, by
// the IDs given for each kind, so none moves past another.
func (w *Writer) BuiltInTab(conversation int64, kind string, ids map[string]string, at time.Time) (string, error) {
	for _, one := range BuiltInTabs {
		var kept string
		err := w.row(`SELECT id FROM conversation_tabs WHERE conversation = ? AND kind = ?`, conversation, one).Scan(&kept)
		if err == nil {
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if _, err := w.exec(`INSERT INTO conversation_tabs (id, conversation, kind, position, created_at)
			SELECT ?, ?, ?, ifnull(max(position), 0) + 1, ? FROM conversation_tabs WHERE conversation = ?`, ids[one], conversation, one, at.Unix(), conversation); err != nil {
			return "", err
		}
	}
	var id string
	err := w.row(`SELECT id FROM conversation_tabs WHERE conversation = ? AND kind = ?`, conversation, kind).Scan(&id)
	return id, err
}

// ShowTab shows a conversation's built-in tab whatever it holds, where it
// stands, or hides it: hidden now, it goes after the others, so those hidden
// stand in the order they were hidden.
func (w *Writer) ShowTab(conversation int64, kind string, ids map[string]string, shown bool, at time.Time) error {
	kept, err := w.BuiltInTab(conversation, kind, ids, at)
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE conversation_tabs SET hidden = ?1,
		position = CASE WHEN ?1 THEN (SELECT max(position) + 1 FROM conversation_tabs WHERE conversation = ?3) ELSE position END
		WHERE id = ?2 AND hidden IS NOT ?1`, !shown, kept, conversation)
	return err
}
