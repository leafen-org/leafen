package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Files and canvases the rules on what must not leak are to look over: each
// is written down in the write that shares it, so none is passed over as
// the server stops, and looked over after it, outside any write — reading a
// large one takes a while.

// stepFilesLookedOver keeps which files wait to be looked over, and which a
// rule hid. What was there before waits for nothing: it is looked over as
// it is shared or changed again.
const stepFilesLookedOver = `
ALTER TABLE files ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0;
CREATE TABLE dlp_waiting (
	seq INTEGER PRIMARY KEY,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	conversation INTEGER REFERENCES conversations(pk) ON DELETE CASCADE,
	ts INTEGER,
	user INTEGER REFERENCES users(pk),
	tries INTEGER NOT NULL DEFAULT 0,
	due INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX dlp_waiting_next ON dlp_waiting(due, seq);
CREATE INDEX dlp_waiting_file ON dlp_waiting(file);
CREATE INDEX dlp_alerts_file ON dlp_alerts(file) WHERE file IS NOT NULL;
`

// Look is a file that waits to be looked over: where it was shared, on what
// message and by whom — none of them for a canvas, who alone for a file in a
// comment —, and how often reading it failed.
type Look struct {
	Seq                          int64
	File, Conversation, TS, User int64
	Tries                        int
}

// OnLook sets who hears that a kept write left a file to look over
// (NextLook). Set it before the store serves; it must not wait.
func (store *Store) OnLook(listen func()) {
	store.onLook = listen
}

// looksNoted says a write left some, where it did.
func (w *Writer) looksNoted(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	w.looks = w.looks || count > 0
	return err
}

// ruled says an organization, f's, has a rule that looks.
const ruled = `EXISTS (SELECT 1 FROM dlp_rules WHERE org = f.org AND enabled = 1)`

// lookAtFile writes down a file just shared on a message, where rules look.
// One kept elsewhere has nothing here to look at.
func (w *Writer) lookAtFile(file, conversation, ts, by int64) error {
	return w.looksNoted(w.exec(`INSERT INTO dlp_waiting (file, conversation, ts, user)
		SELECT f.pk, ?, ?, nullif(?, 0) FROM files AS f WHERE f.pk = ? AND f.stored_key IS NOT NULL AND f.hidden = 0 AND f.deleted_at IS NULL AND `+ruled,
		conversation, ts, by, file))
}

// lookAtCommentFile writes down a file just put in a comment on a canvas or a
// list, by the one who put it there, where rules look: it is on no message.
func (w *Writer) lookAtCommentFile(file, by int64) error {
	return w.looksNoted(w.exec(`INSERT INTO dlp_waiting (file, user) SELECT f.pk, nullif(?, 0) FROM files AS f
		WHERE f.pk = ? AND f.stored_key IS NOT NULL AND f.hidden = 0 AND f.deleted_at IS NULL AND `+ruled, by, file))
}

// lookAtCanvas writes down a canvas someone else may open from now on, where
// rules look; its changes are looked over as they settle.
func (w *Writer) lookAtCanvas(file int64) error {
	return w.looksNoted(w.exec(`INSERT INTO dlp_waiting (file) SELECT f.pk FROM files AS f
		WHERE f.pk = ? AND f.filetype = '`+CanvasFiletype+`' AND f.hidden = 0 AND f.deleted_at IS NULL AND `+ruled+`
		AND NOT EXISTS (SELECT 1 FROM dlp_waiting WHERE file = f.pk)`, file))
}

const lookColumns = `SELECT seq, file, ifnull(conversation, 0), ifnull(ts, 0), ifnull(user, 0), tries FROM dlp_waiting`

func scanLook(scan func(...any) error) (Look, error) {
	one := Look{}
	err := scan(&one.Seq, &one.File, &one.Conversation, &one.TS, &one.User, &one.Tries)
	return one, err
}

// NextLook is the next file to look over, ErrNotFound while none is due.
func (store *Store) NextLook(ctx context.Context, now time.Time) (Look, error) {
	one, err := scanLook(store.db.QueryRowContext(ctx, lookColumns+` WHERE due <= ? ORDER BY due, seq LIMIT 1`, now.Unix()).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// LooksAt are what waits of one file.
func (store *Store) LooksAt(ctx context.Context, file int64) ([]Look, error) {
	rows, err := store.db.QueryContext(ctx, lookColumns+` WHERE file = ? ORDER BY seq`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Look{}
	for rows.Next() {
		one, err := scanLook(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// Looked lets go of a file looked over.
func (w *Writer) Looked(seq int64) error {
	_, err := w.exec(`DELETE FROM dlp_waiting WHERE seq = ?`, seq)
	return err
}

// LookLater has a file that couldn't be read tried again.
func (w *Writer) LookLater(seq int64, due time.Time) error {
	_, err := w.exec(`UPDATE dlp_waiting SET tries = tries + 1, due = ? WHERE seq = ?`, due.Unix(), seq)
	return err
}

// DLPRulesOnFile are the rules that gave an alert of a file made since
// (unix seconds) or still hiding it, true for those whose alert still
// waits: one expired is gone from the alerts, and holds nothing back.
func (store *Store) DLPRulesOnFile(ctx context.Context, file, since int64) (map[string]bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT rule, max(resolved_at IS NULL) FROM dlp_alerts AS a WHERE file = ? AND `+shownAlerts+` GROUP BY rule`,
		file, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := map[string]bool{}
	for rows.Next() {
		rule, waits := "", false
		if err := rows.Scan(&rule, &waits); err != nil {
			return nil, err
		}
		rules[rule] = waits
	}
	return rules, rows.Err()
}

// HideFile hides a file from everyone, or shows it again.
func (w *Writer) HideFile(file int64, hidden bool) error {
	if _, err := w.exec(`UPDATE files SET hidden = ? WHERE pk = ?`, hidden, file); err != nil {
		return err
	}
	return w.noticeFile(file)
}
