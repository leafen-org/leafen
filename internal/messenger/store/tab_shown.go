package store

import (
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
)

// stepTabShown keeps whether a conversation's built-in tab — its pins, its
// files and links, its workflows — is shown at its top whatever it holds
// (0), hidden (1), or (NULL) shown as soon as it holds something, as the tab
// manager sets them; a built-in tab's row is made the first time one is ordered
// or shown.
const stepTabShown = `
ALTER TABLE conversation_tabs ADD COLUMN hidden INTEGER;
`

// BuiltInTabs are the kinds of tab a conversation has of itself, in the
// order those not kept yet come after its other tabs.
var BuiltInTabs = []string{"pins", "workflows", "files"}

// tabHolds is what makes a built-in tab show while it isn't shown or hidden
// on purpose: a pin, a file, a workflow in either list.
var tabHolds = map[string]string{
	"pins":  `SELECT EXISTS (SELECT 1 FROM pins WHERE conversation = ?1)`,
	"files": `SELECT EXISTS (SELECT 1 FROM messages INDEXED BY messages_marked WHERE conversation = ?1 AND marks != 0 AND deleted_at IS NULL AND marks & ` + strconv.Itoa(MarkFile) + ` != 0)`,
	"workflows": `SELECT EXISTS (SELECT 1 FROM workflow_featured WHERE conversation = ?1) OR EXISTS (SELECT 1 FROM workflow_bookmarked WHERE conversation = ?1)
		OR EXISTS (SELECT 1 FROM featured_elsewhere WHERE conversation = ?1) OR EXISTS (SELECT 1 FROM bookmarked_elsewhere WHERE conversation = ?1)`,
}

// BuiltInTab is a conversation's tab of a built-in kind, kept from the first
// time it is asked for after the tabs there are then, by the ID given for
// its kind ("" or none for a new one), as tabs stand in the order they came.
// Those of the other kinds already showing — kept before rows were — are kept
// first in their order, so none passes another.
func (w *Writer) BuiltInTab(conversation int64, kind string, made map[string]string, at time.Time) (string, error) {
	for _, one := range append(slices.DeleteFunc(slices.Clone(BuiltInTabs), func(other string) bool { return other == kind }), kind) {
		var kept string
		err := w.row(`SELECT id FROM conversation_tabs WHERE conversation = ? AND kind = ?`, conversation, one).Scan(&kept)
		if err == nil {
			if one == kind {
				return kept, nil
			}
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if one != kind {
			var holds bool
			if err := w.row(tabHolds[one], conversation).Scan(&holds); err != nil {
				return "", err
			} else if !holds {
				continue
			}
		}
		id := made[one]
		if id == "" {
			if id, err = ids.Named("Ct", 12); err != nil {
				return "", err
			}
		}
		if _, err := w.exec(`INSERT INTO conversation_tabs (id, conversation, kind, position, created_at)
			SELECT ?, ?, ?, ifnull(max(position), 0) + 1, ? FROM conversation_tabs WHERE conversation = ?`, id, conversation, one, at.Unix(), conversation); err != nil {
			return "", err
		}
		if one == kind {
			return id, nil
		}
	}
	return "", nil
}

// keepShowing keeps where they stand now, in the order they show, the
// built-in tabs of a conversation that show — they hold something — with no
// row yet (kept before rows were), so a tab added next comes after them:
// the newest tab stands last.
func (w *Writer) keepShowing(conversation int64, at time.Time) error {
	for _, kind := range BuiltInTabs {
		var kept, holds bool
		if err := w.row(`SELECT EXISTS (SELECT 1 FROM conversation_tabs WHERE conversation = ? AND kind = ?)`, conversation, kind).Scan(&kept); err != nil {
			return err
		}
		if kept {
			continue
		}
		if err := w.row(tabHolds[kind], conversation).Scan(&holds); err != nil {
			return err
		}
		if !holds {
			continue
		}
		id, err := ids.Named("Ct", 12)
		if err != nil {
			return err
		}
		if _, err := w.exec(`INSERT INTO conversation_tabs (id, conversation, kind, position, created_at)
			SELECT ?, ?, ?, ifnull(max(position), 0) + 1, ? FROM conversation_tabs WHERE conversation = ?`, id, conversation, kind, at.Unix(), conversation); err != nil {
			return err
		}
	}
	return nil
}

// TabCame keeps a conversation's built-in tab where it stands now, the first
// time it holds something — a pin, a file, a workflow —: after its other tabs.
// It says whether the tab was kept just now.
func (w *Writer) TabCame(conversation int64, kind string, at time.Time) (bool, error) {
	var kept bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM conversation_tabs WHERE conversation = ? AND kind = ?)`, conversation, kind).Scan(&kept); err != nil || kept {
		return false, err
	}
	_, err := w.BuiltInTab(conversation, kind, nil, at)
	return err == nil, err
}

// ShowTab shows a conversation's built-in tab whatever it holds, where it
// stands, or hides it: hidden now, it goes after the others, so those hidden
// stand in the order they were hidden.
func (w *Writer) ShowTab(conversation int64, kind string, made map[string]string, shown bool, at time.Time) error {
	kept, err := w.BuiltInTab(conversation, kind, made, at)
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE conversation_tabs SET hidden = ?1,
		position = CASE WHEN ?1 THEN (SELECT max(position) + 1 FROM conversation_tabs WHERE conversation = ?3) ELSE position END
		WHERE id = ?2 AND hidden IS NOT ?1`, !shown, kept, conversation)
	return err
}
