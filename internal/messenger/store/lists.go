package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"leafen.org/leafen/internal/messenger/listdoc"
)

// stepListDocuments makes a list a file of its own kind, as a canvas is —
// its ID, title, owner, organization, deletion and who may open it are the
// file's (files, file_access) — with its columns, views and description
// beside it, its items a row each, whom they are assigned to, the files
// their cells hold, and its earlier versions. Nothing had been kept in the
// tables before it.
const stepListDocuments = `
DROP TABLE list_access;
DROP TABLE list_views;
DROP TABLE list_items;
DROP TABLE lists;
CREATE TABLE lists (
	file INTEGER PRIMARY KEY REFERENCES files(pk) ON DELETE CASCADE,
	columns TEXT NOT NULL,
	views TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	todo_mode INTEGER NOT NULL DEFAULT 0,
	template INTEGER NOT NULL DEFAULT 0,
	copied_from TEXT NOT NULL DEFAULT '',
	edited_by INTEGER REFERENCES users(pk),
	edited_at INTEGER NOT NULL
) STRICT;
CREATE INDEX lists_template ON lists(file) WHERE template = 1;

CREATE TABLE list_items (
	pk INTEGER PRIMARY KEY,
	id TEXT NOT NULL UNIQUE,
	list INTEGER NOT NULL REFERENCES lists(file) ON DELETE CASCADE,
	parent INTEGER REFERENCES list_items(pk) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	cells TEXT NOT NULL DEFAULT '{}',
	created_by INTEGER REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_by INTEGER REFERENCES users(pk),
	updated_at INTEGER NOT NULL,
	done INTEGER NOT NULL DEFAULT 0,
	archived_at INTEGER
) STRICT;
CREATE INDEX list_items_order ON list_items(list, position);
CREATE INDEX list_items_parent ON list_items(parent) WHERE parent IS NOT NULL;

CREATE TABLE list_assignees (
	item INTEGER NOT NULL REFERENCES list_items(pk) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	PRIMARY KEY (item, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX list_assignees_user ON list_assignees(user);

CREATE TABLE list_files (
	item INTEGER NOT NULL REFERENCES list_items(pk) ON DELETE CASCADE,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	PRIMARY KEY (item, file)
) STRICT, WITHOUT ROWID;
CREATE INDEX list_files_file ON list_files(file);

CREATE TABLE list_versions (
	list INTEGER NOT NULL REFERENCES lists(file) ON DELETE CASCADE,
	version INTEGER NOT NULL,
	state BLOB NOT NULL,
	title TEXT NOT NULL,
	edited_by INTEGER REFERENCES users(pk),
	began_at INTEGER NOT NULL,
	edited_at INTEGER NOT NULL,
	PRIMARY KEY (list, version)
) STRICT, WITHOUT ROWID;
`

// List is a list's record beside its file.
type List struct {
	File        int64
	Columns     []listdoc.Column
	Views       []listdoc.View
	Description string
	Tasks       bool
	Template    bool
	CopiedFrom  string
	EditedBy    int64
	EditedAt    int64
}

// ListItem is one of a list's rows as it is kept, its people by number.
type ListItem struct {
	PK        int64
	ID        string
	List      int64
	Parent    int64
	ParentID  string
	Position  int64
	Cells     map[string]json.RawMessage
	CreatedBy int64
	CreatedAt int64
	UpdatedBy int64
	UpdatedAt int64
	Archived  bool
	// Done says its task is marked complete.
	Done bool
}

// NewList keeps a new list with its columns and views, its items coming
// after it (AddListItem).
func (w *Writer) NewList(id string, owner int64, org, title string, list List, at time.Time) (File, error) {
	result, err := w.exec(`INSERT INTO files (id, user, org, name, title, mimetype, filetype, size, search_terms, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`, id, owner, org, title, title, ListMimetype, ListFiletype, searchTerms(title), at.Unix(), at.Unix())
	if err != nil {
		return File{}, err
	}
	pk, err := result.LastInsertId()
	if err != nil {
		return File{}, err
	}
	columns, views, err := listJSON(list)
	if err != nil {
		return File{}, err
	}
	_, err = w.exec(`INSERT INTO lists (file, columns, views, description, todo_mode, template, copied_from, edited_by, edited_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		pk, columns, views, list.Description, list.Tasks, list.Template, list.CopiedFrom, owner, at.Unix())
	return File{PK: pk, ID: id, User: owner, Org: org, Name: title, Title: title, Mimetype: ListMimetype, Filetype: ListFiletype, CreatedAt: at.Unix()}, err
}

func listJSON(list List) (columns, views string, err error) {
	one, err := json.Marshal(list.Columns)
	if err != nil {
		return "", "", err
	}
	if list.Views == nil {
		list.Views = []listdoc.View{}
	}
	other, err := json.Marshal(list.Views)
	return string(one), string(other), err
}

const listQuery = `SELECT file, columns, views, description, todo_mode, template, copied_from, ifnull(edited_by, 0), edited_at FROM lists WHERE file = ?`

func scanList(row *sql.Row) (List, error) {
	list, columns, views := List{}, "", ""
	err := row.Scan(&list.File, &columns, &views, &list.Description, &list.Tasks, &list.Template, &list.CopiedFrom, &list.EditedBy, &list.EditedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return list, ErrNotFound
	}
	if err == nil {
		err = errors.Join(json.Unmarshal([]byte(columns), &list.Columns), json.Unmarshal([]byte(views), &list.Views))
	}
	return list, err
}

// ListOf is a file's list, ErrNotFound for a file that is none.
func (store *Store) ListOf(ctx context.Context, file int64) (List, error) {
	return scanList(store.db.QueryRowContext(ctx, listQuery, file))
}

// ListOf is a list as it stands in this write.
func (w *Writer) ListOf(file int64) (List, error) {
	return scanList(w.row(listQuery, file))
}

// SaveList keeps a list's columns, views, description and whether it tracks
// tasks, with its title, and who changed them.
func (w *Writer) SaveList(list List, title string, by int64, at time.Time) error {
	columns, views, err := listJSON(list)
	if err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE lists SET columns = ?, views = ?, description = ?, todo_mode = ?, template = ? WHERE file = ?`,
		columns, views, list.Description, list.Tasks, list.Template, list.File); err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE files SET name = ?1, title = ?1, search_terms = ?2 WHERE pk = ?3 AND title != ?1`, title, searchTerms(title), list.File); err != nil {
		return err
	}
	return w.ListEdited(list.File, by, at)
}

// ListEdited keeps that a list or its items changed, who did it and when —
// with its file too, as a canvas's does: a list is kept for as long after
// it last changed as the workspace keeps one (CanvasesDue).
func (w *Writer) ListEdited(file, by int64, at time.Time) error {
	if _, err := w.exec(`UPDATE lists SET edited_by = ?, edited_at = ? WHERE file = ?`, by, at.Unix(), file); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE files SET updated_at = ? WHERE pk = ?`, at.Unix(), file)
	return err
}

// stepListsChanged has lists made before say when they last changed, which
// only their own row and their items' kept.
const stepListsChanged = `
UPDATE files SET updated_at = max(files.updated_at, l.edited_at, ifnull((SELECT max(i.updated_at) FROM list_items AS i WHERE i.list = l.file), 0))
	FROM lists AS l WHERE l.file = files.pk AND files.deleted_at IS NULL;
`

const itemQuery = `SELECT i.pk, i.id, i.list, ifnull(i.parent, 0), ifnull(p.id, ''), i.position, i.cells, ifnull(i.created_by, 0), i.created_at,
	ifnull(i.updated_by, 0), i.updated_at, i.archived_at IS NOT NULL, i.done FROM list_items AS i LEFT JOIN list_items AS p ON p.pk = i.parent `

func scanItem(scan func(...any) error) (ListItem, error) {
	item, cells := ListItem{}, ""
	err := scan(&item.PK, &item.ID, &item.List, &item.Parent, &item.ParentID, &item.Position, &cells, &item.CreatedBy, &item.CreatedAt,
		&item.UpdatedBy, &item.UpdatedAt, &item.Archived, &item.Done)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal([]byte(cells), &item.Cells)
	}
	return item, err
}

func scanItems(rows *sql.Rows, err error) ([]ListItem, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ListItem{}
	for rows.Next() {
		item, err := scanItem(rows.Scan)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// ListItems are a list's items in its order, those put away (archived) or
// those not, after a position, at most limit (0 for all).
func (store *Store) ListItems(ctx context.Context, list int64, archived bool, after int64, limit int) ([]ListItem, error) {
	if limit <= 0 {
		limit = -1
	}
	return scanItems(store.db.QueryContext(ctx, itemQuery+`WHERE i.list = ? AND (i.archived_at IS NOT NULL) = ? AND i.position > ?
		ORDER BY i.position LIMIT ?`, list, archived, after, limit))
}

// ItemOf is one of a list's items; ErrNotFound for another list's.
func (store *Store) ItemOf(ctx context.Context, list int64, id string) (ListItem, error) {
	return scanItem(store.db.QueryRowContext(ctx, itemQuery+`WHERE i.list = ? AND i.id = ?`, list, id).Scan)
}

// Subtasks are an item's own items, in their order.
func (store *Store) Subtasks(ctx context.Context, item int64) ([]ListItem, error) {
	return scanItems(store.db.QueryContext(ctx, itemQuery+`WHERE i.parent = ? AND i.archived_at IS NULL ORDER BY i.position`, item))
}

// ListCounts are how many items a list has, and how many it has put away.
func (store *Store) ListCounts(ctx context.Context, list int64) (items, archived int, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT count(*) - count(archived_at), count(archived_at) FROM list_items WHERE list = ?`, list).Scan(&items, &archived)
	return items, archived, err
}

// ItemOf is one of a list's items as it stands in this write.
func (w *Writer) ItemOf(list int64, id string) (ListItem, error) {
	return scanItem(w.row(itemQuery+`WHERE i.list = ? AND i.id = ?`, list, id).Scan)
}

// Subtasks are an item's own items as they stand in this write, in their
// order.
func (w *Writer) Subtasks(item int64) ([]ListItem, error) {
	return scanItems(w.tx.QueryContext(w.ctx, itemQuery+`WHERE i.parent = ? AND i.archived_at IS NULL ORDER BY i.position`, item))
}

// ListRows is how many items a list has, put away or not.
func (w *Writer) ListRows(list int64) (int, error) {
	count := 0
	err := w.row(`SELECT count(*) FROM list_items WHERE list = ?`, list).Scan(&count)
	return count, err
}

// between is how far apart items are put, so one goes between two without
// moving the others; used up, the list's are put apart anew.
const between = 1 << 20

// PlaceAfter is the position of an item put right after another, or last
// (after 0), or first (after -1).
func (w *Writer) PlaceAfter(list, after int64) (int64, error) {
	for range 2 {
		var low, high int64
		var err error
		switch after {
		case 0:
			err = w.row(`SELECT ifnull(max(position), 0) FROM list_items WHERE list = ?`, list).Scan(&low)
			return low + between, err
		case -1:
			err = w.row(`SELECT 0, ifnull(min(position), ?) FROM list_items WHERE list = ?`, 2*between, list).Scan(&low, &high)
		default:
			err = w.row(`SELECT position, ifnull((SELECT min(n.position) FROM list_items AS n WHERE n.list = i.list AND n.position > i.position), position + ?)
				FROM list_items AS i WHERE pk = ?`, 2*between, after).Scan(&low, &high)
		}
		if err != nil {
			return 0, err
		}
		if high-low > 1 {
			return low + (high-low)/2, nil
		}
		if _, err := w.exec(`UPDATE list_items SET position = n.at * ? FROM (SELECT pk, row_number() OVER (ORDER BY position) AS at
			FROM list_items WHERE list = ?) AS n WHERE n.pk = list_items.pk`, between, list); err != nil {
			return 0, err
		}
	}
	return 0, errors.New("store: no room between a list's items")
}

// AddListItem keeps a new item, its position set.
func (w *Writer) AddListItem(item ListItem) (ListItem, error) {
	cells, err := json.Marshal(cellsOf(item.Cells))
	if err != nil {
		return item, err
	}
	result, err := w.exec(`INSERT INTO list_items (id, list, parent, position, cells, created_by, created_at, updated_by, updated_at, done)
		VALUES (?, ?, nullif(?, 0), ?, ?, nullif(?, 0), ?, nullif(?, 0), ?, ?)`, item.ID, item.List, item.Parent, item.Position, string(cells),
		item.CreatedBy, item.CreatedAt, item.UpdatedBy, item.UpdatedAt, item.Done)
	if err != nil {
		return item, err
	}
	item.PK, err = result.LastInsertId()
	return item, err
}

func cellsOf(cells map[string]json.RawMessage) map[string]json.RawMessage {
	if cells == nil {
		return map[string]json.RawMessage{}
	}
	return cells
}

// SaveListItem keeps an item's cells, place and parent, and who changed it.
func (w *Writer) SaveListItem(item ListItem) error {
	cells, err := json.Marshal(cellsOf(item.Cells))
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE list_items SET cells = ?, position = ?, parent = nullif(?, 0), updated_by = nullif(?, 0), updated_at = ?, done = ? WHERE pk = ?`,
		string(cells), item.Position, item.Parent, item.UpdatedBy, item.UpdatedAt, item.Done, item.PK)
	return err
}

// ArchiveListItem puts an item and its subtasks away, or back.
func (w *Writer) ArchiveListItem(item int64, away bool, at time.Time) error {
	_, err := w.exec(`UPDATE list_items SET archived_at = iif(?, ?, NULL) WHERE pk = ? OR parent = ?`, away, at.Unix(), item, item)
	return err
}

// Assign keeps whom an item is assigned to, by their IDs.
func (w *Writer) Assign(item int64, users []string) error {
	if _, err := w.exec(`DELETE FROM list_assignees WHERE item = ?`, item); err != nil {
		return err
	}
	for _, user := range users {
		if _, err := w.exec(`INSERT INTO list_assignees (item, user) SELECT ?, pk FROM users WHERE id = ? ON CONFLICT DO NOTHING`, item, user); err != nil {
			return err
		}
	}
	return nil
}

// FillColumn puts a value in a new column's cell of every item of a list.
func (w *Writer) FillColumn(list int64, column string, value json.RawMessage) error {
	_, err := w.exec(`UPDATE list_items SET cells = json_set(cells, '$."'||?||'"', json(?)) WHERE list = ?`, column, string(value), list)
	return err
}

// DropColumn takes a column's cells out of every item of a list.
func (w *Writer) DropColumn(list int64, column string) error {
	_, err := w.exec(`UPDATE list_items SET cells = json_remove(cells, '$."'||?||'"') WHERE list = ?`, column, list)
	return err
}

// HoldInItem keeps which files an item's cells hold, by their IDs, so
// whoever reads the list sees them.
func (w *Writer) HoldInItem(list, item int64, files []string) error {
	if _, err := w.exec(`DELETE FROM list_files WHERE item = ?`, item); err != nil {
		return err
	}
	for _, file := range files {
		if _, err := w.exec(`INSERT INTO list_files (item, file) SELECT ?, pk FROM files WHERE id = ? ON CONFLICT DO NOTHING`, item, file); err != nil {
			return err
		}
		if _, err := w.exec(`INSERT INTO files_stood (holder, file) SELECT ?, pk FROM files WHERE id = ? ON CONFLICT DO NOTHING`, list, file); err != nil {
			return err
		}
	}
	return nil
}

// listsHolding are the lists a file stands in.
func (store *Store) listsHolding(ctx context.Context, file int64) ([]int64, error) {
	return store.numbers(ctx, `SELECT DISTINCT i.list FROM list_files AS h JOIN list_items AS i ON i.pk = h.item WHERE h.file = ?`, file)
}

// Assigned is an item assigned to someone, with its list's ID.
type Assigned struct {
	ListItem
	ListID string
}

// AssignedTo are the items assigned to a person in an organization's lists
// they may open, the newest first; done says whether those completed too.
func (store *Store) AssignedTo(ctx context.Context, user int64, org string, done bool, before int64, limit int) ([]Assigned, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT i.pk, f.id FROM list_assignees AS a CROSS JOIN list_items AS i ON i.pk = a.item
		CROSS JOIN files AS f ON f.pk = i.list WHERE a.user = ?1 AND a.item < ?3 AND (?5 OR i.done = 0) AND i.archived_at IS NULL AND f.org = ?2 AND f.deleted_at IS NULL
		AND `+store.fileReadable("?1")+` ORDER BY a.item DESC LIMIT ?4`, user, org, before, limit, done)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Assigned{}
	for rows.Next() {
		one := Assigned{}
		if err := rows.Scan(&one.PK, &one.ListID); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for i := range found {
		if found[i].ListItem, err = scanItem(store.db.QueryRowContext(ctx, itemQuery+`WHERE i.pk = ?`, found[i].PK).Scan); err != nil {
			return nil, err
		}
	}
	return found, nil
}
