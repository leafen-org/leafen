package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// A file stands in a canvas or a list while its document or a cell names it
// (canvas_files, list_files): whoever may open the canvas or the list reads it
// there. An ID alone opens nothing, as anyone may write one: a file stands as
// far as the one who put it in could read it then. files_stood keeps what
// stood in each, so a file taken out and put back — an undo, an earlier
// version — stands again whoever puts it back. It is only kept for that: a
// file taken out is read by no one for having stood.
//
// The files another server keeps, met in its canvases and lists, are noted
// with each canvas and list they were met in (files_elsewhere): that server is
// asked, as one is opened, whether it still stands in one its reader opens.

// stepFilesStood begins with what stands now. A canvas made with files and
// never edited had none of them standing: those its maker put up themselves,
// before they made it, stand now. Its document writes a block's file as 119,
// the ID's length and the ID, as no words of it are written.
const stepFilesStood = `
CREATE TABLE files_stood (
	holder INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	PRIMARY KEY (holder, file)
) STRICT, WITHOUT ROWID;
CREATE INDEX files_stood_file ON files_stood(file);
INSERT INTO canvas_files (canvas, file)
	SELECT c.file, f.pk FROM canvases AS c JOIN files AS k ON k.pk = c.file JOIN files AS f ON f.user = k.user AND f.org = k.org
	WHERE c.edited_by = k.user AND k.deleted_at IS NULL AND f.deleted_at IS NULL AND f.filetype != 'quip' AND f.created_at <= k.created_at
		AND NOT EXISTS (SELECT 1 FROM canvas_versions WHERE canvas = c.file) AND NOT EXISTS (SELECT 1 FROM canvas_updates WHERE canvas = c.file)
		AND instr(c.state, CAST(char(119, length(f.id)) || f.id AS BLOB)) > 0
	ON CONFLICT DO NOTHING;
INSERT INTO files_stood (holder, file)
	SELECT canvas, file FROM canvas_files UNION SELECT i.list, h.file FROM list_files AS h JOIN list_items AS i ON i.pk = h.item;
CREATE TABLE files_elsewhere (
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	holder TEXT NOT NULL,
	PRIMARY KEY (file, holder)
) STRICT, WITHOUT ROWID;
INSERT INTO files_elsewhere (file, holder) SELECT file, canvas FROM comment_files_elsewhere;
DROP TABLE comment_files_elsewhere;
`

// canvasesHolding are the canvases a file stands in.
func (store *Store) canvasesHolding(ctx context.Context, file int64) ([]int64, error) {
	return store.numbers(ctx, `SELECT canvas FROM canvas_files WHERE file = ?`, file)
}

// StandingInCanvas are the files that stand in a canvas.
func (store *Store) StandingInCanvas(ctx context.Context, canvas int64) (map[int64]bool, error) {
	files, err := store.numbers(ctx, `SELECT file FROM canvas_files WHERE canvas = ?`, canvas)
	standing := make(map[int64]bool, len(files))
	for _, file := range files {
		standing[file] = true
	}
	return standing, err
}

// HoldInCanvas keeps which files stand in a canvas, by their numbers, with
// what its document is as it is settled (SettleCanvas).
func (w *Writer) HoldInCanvas(canvas int64, files []int64) error {
	if err := w.canvasThere(canvas); err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM canvas_files WHERE canvas = ?`, canvas); err != nil {
		return err
	}
	for _, file := range files {
		if _, err := w.exec(`INSERT INTO canvas_files (canvas, file) VALUES (?, ?) ON CONFLICT DO NOTHING`, canvas, file); err != nil {
			return err
		}
		if err := w.noteStood(canvas, file); err != nil {
			return err
		}
	}
	return nil
}

// noteStood notes that a file stood in a canvas or a list.
func (w *Writer) noteStood(holder, file int64) error {
	_, err := w.exec(`INSERT INTO files_stood (holder, file) VALUES (?, ?) ON CONFLICT DO NOTHING`, holder, file)
	return err
}

// StoodIn says whether a file stands, or once stood, in a canvas or a list.
func (store *Store) StoodIn(ctx context.Context, holder, file int64) (bool, error) {
	var stood bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files_stood WHERE holder = ? AND file = ?)`, holder, file).Scan(&stood)
	return stood, err
}

// PutInCanvasBy is who first put a file in a canvas, by its earlier
// versions, and whether one of them has it: each keeps what the canvas gained
// since the one before (canvas_version_parts.go), so the first that has the
// file's name as a block writes it is the one it came in with.
func (store *Store) PutInCanvasBy(ctx context.Context, canvas int64, id string) (int64, bool, error) {
	var by int64
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(edited_by, 0) FROM canvas_versions
		WHERE canvas = ?1 AND instr(state, CAST(char(119, length(?2)) || ?2 AS BLOB)) > 0 ORDER BY version LIMIT 1`, canvas, id).Scan(&by)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return by, err == nil, err
}

// StandsOn says whether a file stands in a canvas or a list kept here, or is
// in a comment on it, both by their IDs.
func (store *Store) StandsOn(ctx context.Context, file, holder string) (bool, error) {
	var stands bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files AS f, files AS k WHERE f.id = ? AND k.id = ? AND f.deleted_at IS NULL AND k.deleted_at IS NULL
		AND (EXISTS (SELECT 1 FROM canvas_files WHERE canvas = k.pk AND file = f.pk)
			OR EXISTS (SELECT 1 FROM list_files AS h JOIN list_items AS i ON i.pk = h.item WHERE h.file = f.pk AND i.list = k.pk)
			OR EXISTS (SELECT 1 FROM comment_files AS h JOIN file_comments AS c ON c.id = h.comment WHERE h.file = f.pk AND c.file = k.pk)))`, file, holder).Scan(&stands)
	return stands, err
}

// StandsFor says whether a file stands in, or is in a comment on, a canvas or
// a list at the top of a channel shared with a server: one kept here or one
// passed on.
func (store *Store) StandsFor(ctx context.Context, file int64, server string) (bool, error) {
	ids := []string{}
	for _, holding := range store.holdings() {
		holders, err := holding(ctx, file)
		if err != nil {
			return false, err
		}
		for _, pk := range holders {
			holder, err := store.FileByPK(ctx, pk)
			if err != nil {
				return false, err
			}
			if !holder.Deleted && !holder.Hidden {
				ids = append(ids, holder.ID)
			}
		}
	}
	there, err := store.MetElsewhere(ctx, file)
	if err != nil {
		return false, err
	}
	for _, id := range append(ids, there...) {
		servers, err := store.TabServers(ctx, id)
		if err != nil {
			return false, err
		}
		for _, one := range servers {
			if one == server {
				return true, nil
			}
		}
	}
	return false, nil
}

// holdings are the ways a file stands where whoever opens that reads it: in a
// canvas, in a list, or in what is said of either.
func (store *Store) holdings() []func(context.Context, int64) ([]int64, error) {
	return []func(context.Context, int64) ([]int64, error){store.canvasesHolding, store.listsHolding, store.saidOn}
}

// KeepMetElsewhere keeps a file met in a canvas or a list another server
// keeps, or in a comment on it, by its ID there, marked as that server's (its
// address), for those here it was answered to; holder is "" for one only put
// up yet. One here by that ID as
// another's stays as it is, and ErrAnothers says so.
func (w *Writer) KeepMetElsewhere(file OldFile, holder string, at time.Time) (int64, error) {
	if !RemoteIDOK(file.ID) || holder != "" && !RemoteIDOK(holder) {
		return 0, ErrWords
	}
	var pk int64
	var address string
	err := w.row(`SELECT pk, ifnull(external_url, '') FROM files WHERE id = ?`, file.ID).Scan(&pk, &address)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if pk, err = w.addOldFile(file); err != nil {
			return 0, err
		}
		if err := w.loosen(pk, at); err != nil {
			return 0, err
		}
	case err != nil:
		return 0, err
	case address != file.URL:
		return 0, ErrAnothers
	}
	if holder != "" {
		_, err = w.exec(`INSERT INTO files_elsewhere (file, holder) VALUES (?, ?) ON CONFLICT DO NOTHING`, pk, holder)
	}
	return pk, err
}

// MetElsewhere are the canvases and lists another server keeps that a file
// was met in.
func (store *Store) MetElsewhere(ctx context.Context, file int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT holder FROM files_elsewhere WHERE file = ?`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	holders := []string{}
	for rows.Next() {
		var holder string
		if err := rows.Scan(&holder); err != nil {
			return nil, err
		}
		holders = append(holders, holder)
	}
	return holders, rows.Err()
}
