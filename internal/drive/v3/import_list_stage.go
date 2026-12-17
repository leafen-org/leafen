package v3

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
)

// A list is read as it comes and kept a window at a time, so that the
// server holds a window of it however long it is: each item goes into a
// stage of its own — a SQLite file in the system's temporary folder, gone
// once the list is kept, so the drive's own file doesn't grow by it — with
// what finds its path: its own, or its folder's by ID, which may come after
// it. Then every item is given its path there, numbered where two have one,
// and the list is kept as the import's own, a window at a time again.

// stageWindow is how many listed items one write of the stage takes.
const stageWindow = 1000

// listStage is a list being kept.
type listStage struct {
	db    *sql.DB
	file  string
	count int
}

// stagedItem is what finds a listed item's path.
type stagedItem struct {
	seq                int
	sourceID, parentID string
	name, ownPath      string
	folder, bare       bool
	placed             sql.NullString
}

func openStage(ctx context.Context) (*listStage, error) {
	made, err := os.CreateTemp("", "leafen-drive-list-*.db")
	if err != nil {
		return nil, err
	}
	name := made.Name()
	made.Close()
	db, err := sql.Open("sqlite", "file:"+name+"?_pragma=journal_mode(OFF)&_pragma=synchronous(OFF)")
	if err != nil {
		os.Remove(name)
		return nil, err
	}
	db.SetMaxOpenConns(1)
	stage := &listStage{db: db, file: name}
	if _, err := db.ExecContext(ctx, `CREATE TABLE staged (
		seq       INTEGER PRIMARY KEY,
		source_id TEXT NOT NULL,
		parent_id TEXT NOT NULL,
		name      TEXT NOT NULL,
		own_path  TEXT NOT NULL,
		folder    INTEGER NOT NULL,
		bare      INTEGER NOT NULL,
		placed    TEXT,
		named_as  TEXT NOT NULL DEFAULT '',
		item      BLOB NOT NULL
	);
	CREATE INDEX staged_source ON staged(source_id, seq) WHERE source_id <> '';
	CREATE INDEX staged_placed ON staged(placed) WHERE placed IS NOT NULL;
	-- Of a path several items have: the number the next of them is tried with, and the path an ID got by one.
	CREATE TABLE numbered (path TEXT NOT NULL, folder INTEGER NOT NULL, next INTEGER NOT NULL, PRIMARY KEY (path, folder)) WITHOUT ROWID;
	CREATE TABLE told_apart (source_id TEXT NOT NULL, path TEXT NOT NULL, folder INTEGER NOT NULL, placed TEXT NOT NULL,
		PRIMARY KEY (source_id, path, folder)) WITHOUT ROWID;`); err != nil {
		stage.close()
		return nil, err
	}
	return stage, nil
}

func (stage *listStage) close() {
	stage.db.Close()
	os.Remove(stage.file)
}

// stagedName is an item's name as a path holds it: no slashes, and one of
// Google's own files with the ending of the format it comes in.
func stagedName(item *listedItem) string {
	name := strings.NewReplacer("/", "_", "\x00", "").Replace(strings.TrimSpace(item.Name))
	if ending := googleEndings[item.MimeType]; ending != "" && !strings.EqualFold(path.Ext(name), ending) {
		name += ending
	}
	if name == "" || name == "." || name == ".." {
		name = "_"
	}
	return name
}

// read reads a list into the stage: a JSON array, {"items": […]} or
// Google's {"files": […]} (pages of it one after another too), or one item
// a line. No more than a window of it is held at once.
func (stage *listStage) read(ctx context.Context, body io.Reader) error {
	window := make([]json.RawMessage, 0, stageWindow)
	flush := func() error {
		if len(window) == 0 {
			return nil
		}
		err := inTransaction(ctx, stage.db, func(q querier) error {
			for _, raw := range window {
				var item listedItem
				if err := json.Unmarshal(raw, &item); err != nil {
					return invalid(fmt.Sprintf("Item %d of the list doesn't read: %v", stage.count+1, err))
				}
				parent := item.ParentID
				if parent == "" && len(item.Parents) > 0 {
					parent = item.Parents[0]
				}
				own := ""
				if item.Path != "" {
					own = strings.TrimPrefix(path.Clean("/"+item.Path), "/")
				}
				stage.count++
				if _, err := q.ExecContext(ctx, `INSERT INTO staged (seq, source_id, parent_id, name, own_path, folder, bare, item)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, stage.count, item.ID, parent, stagedName(&item), own, boolInt(item.folder()),
					boolInt(item.Name == ""), []byte(raw)); err != nil {
					return err
				}
			}
			return nil
		})
		window = window[:0]
		return err
	}
	err := eachListed(body, func(raw json.RawMessage) error {
		if stage.count+len(window) >= listMost {
			return invalid(fmt.Sprintf("A list names at most %d items at once; send the rest in another.", listMost))
		}
		if window = append(window, raw); len(window) == stageWindow {
			return flush()
		}
		return nil
	})
	if err == nil {
		err = flush()
	}
	if err == nil && stage.count == 0 {
		err = invalid("The list is empty.")
	}
	return err
}

// eachListed hands on each item of a list as it reads it.
func eachListed(body io.Reader, each func(json.RawMessage) error) error {
	reader := bufio.NewReaderSize(body, 1<<16)
	first, err := reader.Peek(1)
	for err == nil && len(bytes.TrimSpace(first)) == 0 {
		_, _ = reader.Discard(1)
		first, err = reader.Peek(1)
	}
	if err != nil {
		return invalid("The list is empty.")
	}
	decoder := json.NewDecoder(reader)
	decoder.UseNumber()
	seen := 0
	unread := func(err error) error {
		var tooLong *http.MaxBytesError
		if errors.As(err, &tooLong) {
			return err
		}
		return invalid(fmt.Sprintf("Item %d of the list doesn't read: %v", seen+1, err))
	}
	give := func(raw json.RawMessage) error {
		seen++
		return each(raw)
	}
	// array reads the elements of an array whose '[' was read.
	array := func() error {
		for decoder.More() {
			var raw json.RawMessage
			if err := decoder.Decode(&raw); err != nil {
				return unread(err)
			}
			if err := give(raw); err != nil {
				return err
			}
		}
		_, err := decoder.Token()
		return err
	}
	if first[0] == '[' {
		if _, err := decoder.Token(); err != nil {
			return invalid("The list isn't JSON.")
		}
		return array()
	}
	for {
		start, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return unread(err)
		}
		if start != json.Delim('{') {
			return invalid(fmt.Sprintf("Item %d of the list isn't an object.", seen+1))
		}
		// An object is a page of items where it holds them (items or files),
		// else an item, whose fields are kept as they come.
		fields, many := map[string]json.RawMessage{}, false
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return unread(err)
			}
			name, _ := key.(string)
			if strings.EqualFold(name, "items") || strings.EqualFold(name, "files") {
				opened, err := decoder.Token()
				if err != nil {
					return unread(err)
				}
				if opened == json.Delim('[') {
					before := seen
					if err := array(); err != nil {
						return err
					}
					many = many || seen > before
					continue
				}
				if opened != nil {
					return invalid(fmt.Sprintf("Item %d of the list doesn't read: %s isn't a list.", seen+1, name))
				}
				continue
			}
			var value json.RawMessage
			if err := decoder.Decode(&value); err != nil {
				return unread(err)
			}
			fields[name] = value
		}
		if _, err := decoder.Token(); err != nil {
			return unread(err)
		}
		if many {
			continue
		}
		raw, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		if err := give(raw); err != nil {
			return err
		}
	}
}

// place gives every staged item its path in the import's folder: its own,
// or its folder's and its name. Two items of one path — Google lets a folder
// hold them — are told apart by a number, and get their own name back once
// here. A folder that comes after what is in it is placed first.
func (stage *listStage) place(ctx context.Context, run *importRun) error {
	above := map[string]string{} // folders' paths by their IDs, a window's worth
	for start := 1; start <= stage.count; start += stageWindow {
		if err := inTransaction(ctx, stage.db, func(q querier) error {
			items, err := stagedItems(ctx, q, `WHERE seq >= ? AND seq < ? AND placed IS NULL ORDER BY seq`, start, start+stageWindow)
			if err != nil {
				return err
			}
			for at := range items {
				if _, err := stage.placeOne(ctx, run, q, &items[at], above, 0); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		clear(above)
	}
	return nil
}

func stagedItems(ctx context.Context, q querier, where string, args ...any) ([]stagedItem, error) {
	rows, err := q.QueryContext(ctx, `SELECT seq, source_id, parent_id, name, own_path, folder, bare, placed FROM staged `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []stagedItem
	for rows.Next() {
		var one stagedItem
		if err := rows.Scan(&one.seq, &one.sourceID, &one.parentID, &one.name, &one.ownPath, &one.folder, &one.bare, &one.placed); err != nil {
			return nil, err
		}
		items = append(items, one)
	}
	return items, rows.Err()
}

func (stage *listStage) placeOne(ctx context.Context, run *importRun, q querier, item *stagedItem, above map[string]string, depth int) (string, error) {
	if item.placed.Valid {
		return item.placed.String, nil
	}
	found := item.ownPath
	if found == "" {
		folder := ""
		if item.parentID != "" && depth < maxDepth {
			known, met := above[item.parentID]
			if !met {
				parents, err := stagedItems(ctx, q, `WHERE source_id = ? AND source_id <> '' ORDER BY seq LIMIT 1`, item.parentID)
				if err != nil {
					return "", err
				}
				if len(parents) > 0 {
					if known, err = stage.placeOne(ctx, run, q, &parents[0], above, depth+1); err != nil {
						return "", err
					}
				} else {
					// A folder an earlier part of the list named.
					found, err := idsOf(ctx, run.api.store.DB(), `SELECT target FROM import_listed INDEXED BY import_listed_source
						WHERE place = ? AND source_id = ? AND source_id <> '' AND folder = 1`,
						run.place, item.parentID)
					if err != nil {
						return "", err
					}
					if len(found) > 0 {
						known = strings.TrimSuffix(found[0], "/")
					}
				}
				above[item.parentID] = known
			}
			folder = known
		}
		found = path.Join(folder, item.name)
	}
	key, err := stage.apart(ctx, q, item, found)
	if err != nil {
		return "", err
	}
	named := ""
	if key != found && item.bare {
		named = path.Base(found)
	}
	if _, err := q.ExecContext(ctx, `UPDATE staged SET placed = ?, named_as = ? WHERE seq = ?`, key, named, item.seq); err != nil {
		return "", err
	}
	item.placed = sql.NullString{String: key, Valid: true}
	if item.sourceID != "" {
		above[item.sourceID] = key
	}
	return key, nil
}

// apart is the path an item has among those of one path: the path itself,
// which the first of them and any listed again under its ID have, or the first
// free one with a number. The numbers tried are kept, so that a folder of many
// items of one name has each tried once.
func (stage *listStage) apart(ctx context.Context, q querier, item *stagedItem, found string) (string, error) {
	// free says whether a path is no one's, or this item's own from before.
	free := func(at string) (bool, error) {
		var held string
		err := q.QueryRowContext(ctx, `SELECT source_id FROM staged WHERE placed = ? LIMIT 1`, at).Scan(&held)
		if errors.Is(err, sql.ErrNoRows) {
			return true, nil
		}
		return err == nil && held != "" && held == item.sourceID, err
	}
	if its, err := free(found); err != nil || its {
		return found, err
	}
	if item.sourceID != "" {
		var before string
		err := q.QueryRowContext(ctx, `SELECT placed FROM told_apart WHERE source_id = ? AND path = ? AND folder = ?`, item.sourceID, found, boolInt(item.folder)).Scan(&before)
		if !errors.Is(err, sql.ErrNoRows) {
			return before, err
		}
	}
	number := 2
	if err := q.QueryRowContext(ctx, `SELECT next FROM numbered WHERE path = ? AND folder = ?`, found, boolInt(item.folder)).Scan(&number); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	extension := path.Ext(found)
	if item.folder {
		extension = ""
	}
	for ; ; number++ {
		key := fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(found, extension), number, extension)
		its, err := free(key)
		if err != nil {
			return "", err
		}
		if !its {
			continue
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO numbered (path, folder, next) VALUES (?, ?, ?) ON CONFLICT (path, folder) DO UPDATE SET next = excluded.next`,
			found, boolInt(item.folder), number+1); err != nil {
			return "", err
		}
		if item.sourceID != "" {
			_, err = q.ExecContext(ctx, `INSERT OR IGNORE INTO told_apart (source_id, path, folder, placed) VALUES (?, ?, ?, ?)`, item.sourceID, found, boolInt(item.folder), key)
		}
		return key, err
	}
}

// window reads a window of the staged items as the list gave them, with
// their paths.
func (stage *listStage) window(ctx context.Context, start, end int) ([]listedItem, []string, error) {
	rows, err := stage.db.QueryContext(ctx, `SELECT item, placed, named_as FROM staged WHERE seq >= ? AND seq < ? ORDER BY seq`, start, end)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var items []listedItem
	var placed []string
	for rows.Next() {
		var raw []byte
		var at sql.NullString
		var named string
		if err := rows.Scan(&raw, &at, &named); err != nil {
			return nil, nil, err
		}
		var item listedItem
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, nil, err
		}
		if item.ParentID == "" && len(item.Parents) > 0 {
			item.ParentID = item.Parents[0]
		}
		if named != "" {
			item.Name = named
		}
		items, placed = append(items, item), append(placed, at.String)
	}
	return items, placed, rows.Err()
}
