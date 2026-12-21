package store

import (
	"database/sql"
	"errors"
	"time"

	"leafen.org/leafen/internal/filenames"
)

// ErrFileKept is a file whose bytes a hold or a rule keeps as they are.
var ErrFileKept = errors.New("messenger store: the file is kept as it is")

// SetFileTitle gives a file its title, which searches find it by, kept as
// every file name is (filenames.Kept).
func (w *Writer) SetFileTitle(file File, title string) error {
	title = filenames.Kept(title)
	_, err := w.exec(`UPDATE files SET title = ?, search_terms = ? WHERE pk = ?`, title, searchTerms(file.Name+" "+title), file.PK)
	return err
}

// SetFileType gives a file of words the kind its words are read as (Slack's
// filetype: "text", "python" …), which its name doesn't change.
func (w *Writer) SetFileType(file int64, filetype string) error {
	_, err := w.exec(`UPDATE files SET filetype = ? WHERE pk = ?`, filetype, file)
	return err
}

// SetFileContent puts other bytes in a file's place, on every message it is
// on: those it had are held by nothing then, and the rules on what must not
// leak look the new ones over wherever the file was shared. One whose bytes
// a hold or a rule keeps (keptFile) stays as it is, ErrFileKept; one changed
// or deleted since it was read, ErrNotFound.
func (w *Writer) SetFileContent(file File, key string, size int64, at time.Time) error {
	var kept bool
	err := w.row(`SELECT `+keptFile+` FROM files AS f WHERE f.pk = ? AND f.stored_key = ? AND f.deleted_at IS NULL`, file.PK, file.StoredKey).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if kept {
		return ErrFileKept
	}
	if _, err := w.exec(`UPDATE files SET stored_key = ?, size = ?, preview_key = NULL, updated_at = ? WHERE pk = ?`, key, size, at.Unix(), file.PK); err != nil {
		return err
	}
	shares, err := w.sharesOf(file.PK)
	if err != nil {
		return err
	}
	for _, share := range shares {
		if err := w.lookAtFile(file.PK, share.Conversation, share.TS, file.User); err != nil {
			return err
		}
	}
	return nil
}
