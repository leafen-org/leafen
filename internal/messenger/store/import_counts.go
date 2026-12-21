package store

import (
	"context"
	"database/sql"
	"errors"
)

// How much an import has brought, counted in the very writes that bring it:
// a server ended halfway goes on from the counts as they are, none of what
// came uncounted. what is a conversation of the export by its ID there, or
// broughtFiles for the files fetched.

const stepImportCounts = `
CREATE TABLE import_counts (
	job TEXT NOT NULL REFERENCES import_jobs(id) ON DELETE CASCADE,
	what TEXT NOT NULL,
	count INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (job, what)
) STRICT, WITHOUT ROWID;
`

// BroughtFiles is what the files an import fetched are counted as.
const BroughtFiles = ":files"

// CountBrought adds to what an import has brought of something.
func (w *Writer) CountBrought(job, what string, more int) error {
	_, err := w.exec(`INSERT INTO import_counts (job, what, count) VALUES (?, ?, ?)
		ON CONFLICT (job, what) DO UPDATE SET count = count + excluded.count`, job, what, more)
	return err
}

// Counted is what an import has brought of something; one counted since
// before it was counted so (an import begun on an older server) starts from
// what it said it had.
func (store *Store) Counted(ctx context.Context, job, what string, said int) (int, error) {
	count := 0
	err := store.Write(ctx, func(w *Writer) error {
		if _, err := w.exec(`INSERT INTO import_counts (job, what, count) VALUES (?, ?, ?) ON CONFLICT (job, what) DO NOTHING`, job, what, said); err != nil {
			return err
		}
		err := w.row(`SELECT count FROM import_counts WHERE job = ? AND what = ?`, job, what).Scan(&count)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return count, err
}

// ForgetCounts lets go of an import's counts once it is done.
func (w *Writer) ForgetCounts(job string) error {
	_, err := w.exec(`DELETE FROM import_counts WHERE job = ?`, job)
	return err
}
