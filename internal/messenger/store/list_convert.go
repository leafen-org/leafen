package store

import (
	"encoding/json"
	"strings"
	"time"
)

// KeepStanding keeps how a list stands in this write as a version of its own,
// which no later edit goes into: before a change that empties cells. It answers
// which, and the list's items, those put away with them.
func (w *Writer) KeepStanding(file File, list List, at time.Time) (int64, []ListItem, error) {
	items, err := scanItems(w.tx.QueryContext(w.ctx, itemQuery+`WHERE i.list = ? ORDER BY i.archived_at IS NOT NULL, i.position`, file.PK))
	if err != nil {
		return 0, nil, err
	}
	version, err := w.keepVersion(file, ListState{Title: file.Title, List: list, Items: items}, at)
	if err != nil {
		return 0, nil, err
	}
	_, err = w.exec(`UPDATE list_versions SET began_at = 0 WHERE list = ? AND version = ?`, file.PK, version)
	return version, items, err
}

// SetColumn gives a column's cells their values as another type holds them, by
// item; one with none is emptied. What was changed in them while they were of
// the type before goes aside under its name, so an item's history doesn't show
// it as what it no longer is, and what was changed as the new one comes back;
// so does what an item deleted a moment ago held, for when it is put back.
func (w *Writer) SetColumn(list int64, column string, cells map[int64]json.RawMessage, before, now string) error {
	if err := w.DropColumn(list, column); err != nil {
		return err
	}
	for item, value := range cells {
		if len(value) == 0 {
			continue
		}
		if _, err := w.exec(`UPDATE list_items SET cells = json_set(cells, '$."'||?||'"', json(?)) WHERE pk = ?`, column, string(value), item); err != nil {
			return err
		}
	}
	if before == now {
		return nil
	}
	moves := [][2]string{{column, asideOf(column, before)}, {asideOf(column, now), column}}
	for _, move := range moves {
		if _, err := w.exec(`UPDATE list_item_changes SET cells = json_remove(json_set(cells, '$."'||?2||'"', json(cells -> ('$."'||?1||'"'))), '$."'||?1||'"')
			WHERE item IN (SELECT pk FROM list_items WHERE list = ?3) AND cells -> ('$."'||?1||'"') IS NOT NULL`, move[0], move[1], list); err != nil {
			return err
		}
	}
	return w.moveInGone(list, moves)
}

// asideOf names what a column's cells were set to while it was of a type it is
// no longer: no column's ID, so nothing shows it.
func asideOf(column, kind string) string { return column + "~" + kind }

// IsAside says whether a cell's name is one kept aside, not a column's.
func IsAside(name string) bool { return strings.Contains(name, "~") }

// moveInGone gives cells of the items deleted from a list, kept to be put back,
// their other names.
func (w *Writer) moveInGone(list int64, moves [][2]string) error {
	kept, err := w.goneRows(list)
	if err != nil {
		return err
	}
	for id, text := range kept {
		rows := []goneItem{}
		if err := json.Unmarshal([]byte(text), &rows); err != nil {
			return err
		}
		for i := range rows {
			renamed(rows[i].Cells, moves)
			for _, change := range rows[i].Changes {
				renamed(change.Cells, moves)
			}
		}
		left, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		if _, err := w.exec(`UPDATE list_items_gone SET rows = ? WHERE id = ?`, string(left), id); err != nil {
			return err
		}
	}
	return nil
}

func renamed(cells map[string]json.RawMessage, moves [][2]string) {
	for _, move := range moves {
		if value, ok := cells[move[0]]; ok {
			delete(cells, move[0])
			cells[move[1]] = value
		}
	}
}

func (w *Writer) goneRows(list int64) (map[string]string, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT id, rows FROM list_items_gone WHERE list = ?`, list)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	kept := map[string]string{}
	for rows.Next() {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			return nil, err
		}
		kept[id] = text
	}
	return kept, rows.Err()
}
