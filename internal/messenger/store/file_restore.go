package store

import (
	"context"
	"time"
)

// A canvas or a list its owner deleted may be put back for a day: what it held
// stays meanwhile — its words and versions, whom it was given to and where it
// was shared —, and goes after.

// RestoreWithin is how long a deleted canvas or list may be put back.
const RestoreWithin = 24 * time.Hour

// restorable is true of a deleted file (f) that may still be put back,
// what it held kept for that.
const restorable = `(f.filetype IN ` + givenKinds + ` AND f.deleted_at >= CAST(strftime('%s', 'now', '-1 day') AS INTEGER))`

// DeleteForNow deletes a canvas or a list as DeleteFile does, what it held
// kept for its owner to put it back (RestoreFile).
func (w *Writer) DeleteForNow(file int64, at time.Time) ([]FileShare, error) {
	return w.deleteFile(file, at, true)
}

// Deleted is a canvas or a list deleted, and when.
type Deleted struct {
	File      File
	DeletedAt int64
}

// Restorable are a person's canvases and lists deleted since a time that
// may be put back, the last deleted first.
func (store *Store) Restorable(ctx context.Context, owner int64, since time.Time) ([]Deleted, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+fileColumns+`, f.deleted_at FROM files AS f
		WHERE f.user = ? AND f.deleted_at >= ? AND f.filetype IN `+givenKinds+` AND `+hasContent+` ORDER BY f.deleted_at DESC, f.pk DESC LIMIT 200`,
		owner, since.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Deleted{}
	for rows.Next() {
		one := Deleted{}
		file, err := scanFile(func(into ...any) error { return rows.Scan(append(into, &one.DeletedAt)...) })
		if err != nil {
			return nil, err
		}
		one.File = file
		found = append(found, one)
	}
	return found, rows.Err()
}

// RestoreFile puts back a deleted canvas or list whose words are still kept,
// where it was before but at the tops of conversations, and says whether it
// was there to put back.
func (w *Writer) RestoreFile(file File) (bool, error) {
	result, err := w.exec(`UPDATE files AS f SET deleted_at = NULL, search_terms = ? WHERE f.pk = ? AND f.deleted_at IS NOT NULL AND `+hasContent,
		searchTerms(file.Name+" "+file.Title), file.PK)
	if err != nil {
		return false, err
	}
	put, err := result.RowsAffected()
	if err != nil || put == 0 {
		return false, err
	}
	return true, w.noticeFile(file.PK)
}

// DropUnrestored lets go of what the canvases and lists deleted before a
// time held, kept to be put back, that no hold or rule keeps: some at once,
// saying how many went.
func (w *Writer) DropUnrestored(before time.Time, limit int) (int64, error) {
	return w.dropDeleted(`f.filetype IN `+givenKinds+` AND f.deleted_at < ? AND NOT `+keptFile, before.Unix(), limit)
}
