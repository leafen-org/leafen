package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/reearth/ygo/crdt"
)

// stepCanvasDocuments makes a canvas a file of its own kind — its ID, title,
// owner, organization, deletion and who may open it are the file's (files,
// file_access) — with its shared document beside it: the state its screens
// merged last and the updates that came since, its words for search, who
// edited it last, and its earlier versions. Nothing had been kept in the
// tables before it.
//
// A file given to people and conversations this way — a canvas, a list — is
// its owner's, theirs to read or to write, what everyone in the
// organization with its link may do (everyone), and its channel's when it
// is the channel's own (home).
const stepCanvasDocuments = `
DROP TABLE canvas_versions;
DROP TABLE canvas_access;
DROP TABLE canvases;
ALTER TABLE files ADD COLUMN everyone TEXT NOT NULL DEFAULT '' CHECK (everyone IN ('', 'read', 'write'));
ALTER TABLE files ADD COLUMN home INTEGER REFERENCES conversations(pk);
CREATE UNIQUE INDEX files_home ON files(home, filetype) WHERE home IS NOT NULL AND deleted_at IS NULL;
CREATE TABLE file_access (
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	user INTEGER REFERENCES users(pk),
	conversation INTEGER REFERENCES conversations(pk),
	access TEXT NOT NULL CHECK (access IN ('read', 'write')),
	CHECK ((user IS NULL) != (conversation IS NULL))
) STRICT;
CREATE UNIQUE INDEX file_access_user ON file_access(file, user) WHERE user IS NOT NULL;
CREATE UNIQUE INDEX file_access_conversation ON file_access(file, conversation) WHERE conversation IS NOT NULL;
CREATE INDEX file_access_of_user ON file_access(user) WHERE user IS NOT NULL;
CREATE INDEX file_access_in ON file_access(conversation) WHERE conversation IS NOT NULL;

CREATE TABLE canvases (
	file INTEGER PRIMARY KEY REFERENCES files(pk) ON DELETE CASCADE,
	state BLOB NOT NULL,
	words TEXT NOT NULL DEFAULT '',
	template INTEGER NOT NULL DEFAULT 0,
	edited_by INTEGER REFERENCES users(pk),
	edited_at INTEGER NOT NULL
) STRICT;

CREATE TABLE canvas_updates (
	seq INTEGER PRIMARY KEY,
	canvas INTEGER NOT NULL REFERENCES canvases(file) ON DELETE CASCADE,
	data BLOB NOT NULL
) STRICT;
CREATE INDEX canvas_updates_canvas ON canvas_updates(canvas, seq);

CREATE TABLE canvas_versions (
	canvas INTEGER NOT NULL REFERENCES canvases(file) ON DELETE CASCADE,
	version INTEGER NOT NULL,
	state BLOB NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	edited_by INTEGER REFERENCES users(pk),
	began_at INTEGER NOT NULL,
	edited_at INTEGER NOT NULL,
	PRIMARY KEY (canvas, version)
) STRICT, WITHOUT ROWID;

CREATE TABLE canvas_files (
	canvas INTEGER NOT NULL REFERENCES canvases(file) ON DELETE CASCADE,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	PRIMARY KEY (canvas, file)
) STRICT, WITHOUT ROWID;
CREATE INDEX canvas_files_file ON canvas_files(file);

CREATE UNIQUE INDEX conversation_tabs_target ON conversation_tabs(conversation, kind, target) WHERE target IS NOT NULL;
`

// A canvas and a list among the files, as Slack names them.
const (
	CanvasMimetype = "application/vnd.slack-docs"
	CanvasFiletype = "quip"
	ListMimetype   = "application/vnd.slack-list"
	ListFiletype   = "list"
)

// Canvas is a canvas's record beside its file: its words, whether it is a
// template, and its last edit.
type Canvas struct {
	File     int64
	Words    string
	Template bool
	EditedBy int64
	EditedAt int64
}

// NewCanvas keeps a new canvas: its file, its document's first state and its
// words. conversation is the channel it is the canvas of, 0 for one of its
// own.
func (w *Writer) NewCanvas(id string, owner int64, org, title string, conversation int64, state []byte, words string, at time.Time) (File, error) {
	result, err := w.exec(`INSERT INTO files (id, user, org, name, title, mimetype, filetype, size, search_terms, home, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?, ?)`, id, owner, org, title, title, CanvasMimetype, CanvasFiletype, len(state),
		searchTerms(title), conversation, at.Unix(), at.Unix())
	if err != nil {
		return File{}, err
	}
	pk, err := result.LastInsertId()
	if err != nil {
		return File{}, err
	}
	if _, err := w.exec(`INSERT INTO canvases (file, state, words, edited_by, edited_at) VALUES (?, ?, ?, ?, ?)`, pk, state, words, owner, at.Unix()); err != nil {
		return File{}, err
	}
	if conversation != 0 {
		err = w.lookAtCanvas(pk)
	}
	return File{PK: pk, ID: id, User: owner, Org: org, Name: title, Title: title, Mimetype: CanvasMimetype, Filetype: CanvasFiletype,
		Size: int64(len(state)), CreatedAt: at.Unix()}, err
}

const canvasColumns = `file, words, template, ifnull(edited_by, 0), edited_at`

func scanCanvas(row *sql.Row) (Canvas, error) {
	canvas := Canvas{}
	err := row.Scan(&canvas.File, &canvas.Words, &canvas.Template, &canvas.EditedBy, &canvas.EditedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return canvas, ErrNotFound
	}
	return canvas, err
}

// CanvasOf is a file's canvas, ErrNotFound for a file that is none.
func (store *Store) CanvasOf(ctx context.Context, file int64) (Canvas, error) {
	return scanCanvas(store.db.QueryRowContext(ctx, `SELECT `+canvasColumns+` FROM canvases WHERE file = ?`, file))
}

// ChannelCanvas is the ID of a conversation's own canvas, "" for none, and
// whether nothing is written in it.
func (store *Store) ChannelCanvas(ctx context.Context, conversation int64) (id string, empty bool, err error) {
	var words string
	err = store.db.QueryRowContext(ctx, `SELECT f.id, c.words FROM canvases AS c JOIN files AS f ON f.pk = c.file
		WHERE f.home = ? AND f.filetype = '`+CanvasFiletype+`' AND f.deleted_at IS NULL`, conversation).Scan(&id, &words)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, words == "", err
}

// CanvasState is a canvas's whole document: its state and the updates since,
// as one.
func (store *Store) CanvasState(ctx context.Context, file int64) ([]byte, error) {
	var state []byte
	if err := store.db.QueryRowContext(ctx, `SELECT state FROM canvases WHERE file = ?`, file).Scan(&state); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT data FROM canvas_updates WHERE canvas = ? ORDER BY seq`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	parts := [][]byte{state}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		parts = append(parts, data)
	}
	if err := rows.Err(); err != nil || len(parts) == 1 {
		return state, err
	}
	return crdt.MergeUpdatesV1(parts...)
}

// canvasThere is ErrNotFound for a canvas deleted since what is written of
// it was read.
func (w *Writer) canvasThere(file int64) error {
	var there bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM canvases AS c JOIN files AS f ON f.pk = c.file WHERE c.file = ? AND f.deleted_at IS NULL)`, file).Scan(&there)
	if err == nil && !there {
		err = ErrNotFound
	}
	return err
}

// keepUpdates is how many updates a canvas keeps apart before they are put
// into its state.
const keepUpdates = 200

// AddCanvasUpdates keeps what its screens changed in a canvas, and who;
// past keepUpdates they go into its state. A canvas deleted meanwhile takes
// nothing more: ErrNotFound.
func (w *Writer) AddCanvasUpdates(file int64, updates [][]byte, by int64, at time.Time) error {
	if err := w.canvasThere(file); err != nil {
		return err
	}
	for _, update := range updates {
		if _, err := w.exec(`INSERT INTO canvas_updates (canvas, data) VALUES (?, ?)`, file, update); err != nil {
			return err
		}
	}
	if _, err := w.exec(`UPDATE canvases SET edited_by = coalesce(nullif(?, 0), edited_by), edited_at = ? WHERE file = ?`, by, at.Unix(), file); err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE files SET updated_at = ? WHERE pk = ?`, at.Unix(), file); err != nil {
		return err
	}
	var kept int
	if err := w.row(`SELECT count(*) FROM canvas_updates WHERE canvas = ?`, file).Scan(&kept); err != nil || kept < keepUpdates {
		return err
	}
	var state []byte
	if err := w.row(`SELECT state FROM canvases WHERE file = ?`, file).Scan(&state); err != nil {
		return err
	}
	parts, err := w.blobs(`SELECT data FROM canvas_updates WHERE canvas = ? ORDER BY seq`, file)
	if err != nil {
		return err
	}
	merged, err := crdt.MergeUpdatesV1(append([][]byte{state}, parts...)...)
	if err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE canvases SET state = ? WHERE file = ?`, merged, file); err != nil {
		return err
	}
	_, err = w.exec(`DELETE FROM canvas_updates WHERE canvas = ?`, file)
	return err
}

func (w *Writer) blobs(query string, args ...any) ([][]byte, error) {
	stmt, err := w.prepare(query)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(w.ctx, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := [][]byte{}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		found = append(found, data)
	}
	return found, rows.Err()
}

// versionEvery is how long one version of a list takes in: it holds how the
// list stood at the end of that while.
const versionEvery = 10 * time.Minute

// SettleCanvas keeps what a canvas's document now says of itself — its title
// and its words — and its state as its newest version, a new one each minute
// of the clock it is edited in, as Slack's history lists them ("오후 3:31",
// "오후 3:32"): edits in the same minute are one. The one before a new one
// keeps only what it gained (canvas_version_parts.go). It says whether the
// title changed.
func (w *Writer) SettleCanvas(file int64, title, words string, state []byte, at time.Time) (bool, error) {
	var before string
	if err := w.row(`SELECT title FROM files WHERE pk = ? AND deleted_at IS NULL`, file).Scan(&before); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, err
	}
	if _, err := w.exec(`UPDATE canvases SET words = ? WHERE file = ?`, words, file); err != nil {
		return false, err
	}
	if _, err := w.exec(`UPDATE files SET name = ?, title = ?, size = ?, search_terms = ? WHERE pk = ?`, title, title, len(state),
		searchTerms(title+" "+words), file); err != nil {
		return false, err
	}
	var last, began int64
	if err := w.row(`SELECT ifnull(max(version), 0), ifnull(max(began_at), 0) FROM canvas_versions WHERE canvas = ?`, file).Scan(&last, &began); err != nil {
		return false, err
	}
	if at.Unix()/60 != began/60 {
		if last > 0 {
			if err := w.keepPart(file, last); err != nil {
				return false, err
			}
		}
		last, began = last+1, at.Unix()
	}
	_, err := w.exec(`INSERT INTO canvas_versions (canvas, version, state, title, edited_by, began_at, edited_at)
		SELECT file, ?, ?, ?, edited_by, ?, ? FROM canvases WHERE file = ?
		ON CONFLICT (canvas, version) DO UPDATE SET state = excluded.state, title = excluded.title, edited_by = excluded.edited_by, edited_at = excluded.edited_at`,
		last, state, title, began, at.Unix(), file)
	return before != title, err
}

// CanvasVersion is an earlier state of a canvas, or of a list.
type CanvasVersion struct {
	Version  int64
	Title    string
	EditedBy int64
	EditedAt int64
}

// CanvasVersions are a canvas's kept versions, the newest first.
func (store *Store) CanvasVersions(ctx context.Context, file int64, before int64, limit int) ([]CanvasVersion, error) {
	if before == 0 {
		before = 1 << 60
	}
	return scanVersions(store.db.QueryContext(ctx, `SELECT version, title, ifnull(edited_by, 0), edited_at FROM canvas_versions
		WHERE canvas = ? AND version < ? ORDER BY version DESC LIMIT ?`, file, before, limit))
}

func scanVersions(rows *sql.Rows, err error) ([]CanvasVersion, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := []CanvasVersion{}
	for rows.Next() {
		version := CanvasVersion{}
		if err := rows.Scan(&version.Version, &version.Title, &version.EditedBy, &version.EditedAt); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	return versions, rows.Err()
}

// SetTemplate makes a canvas a template, or no longer one.
func (w *Writer) SetTemplate(file int64, template bool) error {
	_, err := w.exec(`UPDATE canvases SET template = ? WHERE file = ?`, template, file)
	return err
}

// canvasesHolding are the canvases a file stands in.
func (store *Store) canvasesHolding(ctx context.Context, file int64) ([]int64, error) {
	return store.numbers(ctx, `SELECT canvas FROM canvas_files WHERE file = ?`, file)
}

func (store *Store) numbers(ctx context.Context, query string, args ...any) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []int64{}
	for rows.Next() {
		var number int64
		if err := rows.Scan(&number); err != nil {
			return nil, err
		}
		found = append(found, number)
	}
	return found, rows.Err()
}

// HoldInCanvas keeps which files stand in a canvas, so whoever may open it
// sees them: of the files its document names (ids), those it held already
// and those the one who edited it last may read themselves.
func (store *Store) HoldInCanvas(ctx context.Context, canvas int64, org string, editor int64, ids []string) error {
	held, err := store.numbers(ctx, `SELECT file FROM canvas_files WHERE canvas = ?`, canvas)
	if err != nil {
		return err
	}
	keep := []int64{}
	for _, id := range ids {
		file, err := store.FileByID(ctx, id)
		if errors.Is(err, ErrNotFound) || (err == nil && (file.Deleted || file.Org != org || file.Filetype == CanvasFiletype)) {
			continue
		} else if err != nil {
			return err
		}
		if !slices.Contains(held, file.PK) {
			if may, err := store.MayReadFile(ctx, editor, file); err != nil {
				return err
			} else if !may {
				continue
			}
		}
		if !slices.Contains(keep, file.PK) {
			keep = append(keep, file.PK)
		}
	}
	slices.Sort(keep)
	slices.Sort(held)
	if slices.Equal(keep, held) {
		return nil
	}
	return store.Write(ctx, func(w *Writer) error {
		if err := w.canvasThere(canvas); err != nil {
			return err
		}
		if _, err := w.exec(`DELETE FROM canvas_files WHERE canvas = ?`, canvas); err != nil {
			return err
		}
		for _, file := range keep {
			if _, err := w.exec(`INSERT INTO canvas_files (canvas, file) VALUES (?, ?)`, canvas, file); err != nil {
				return err
			}
		}
		return nil
	})
}
