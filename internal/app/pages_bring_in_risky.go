package app

import (
	"database/sql"
	"io"
	"slices"

	"leafen.org/leafen/internal/bringin"
)

// A file that could run on someone's computer comes with what others shared
// only where the person chose it, by its ID, from those the window showed. One
// nobody chose is not kept on this server at all: it is told by its name and
// its own bytes as the import counts them, before its line is written to the
// list the import takes its files by. What named it is left as what names a
// file that isn't there, and the import says which was left and why.
//
// A Leafen file imported by itself comes with all of its files: nothing asks
// which, and someone who moves their own would lose their archives without a
// word.

const broughtFilesLeftTable = `CREATE TABLE IF NOT EXISTS brought_files_left (
	source_id TEXT PRIMARY KEY, name TEXT NOT NULL, bytes INTEGER NOT NULL, why TEXT NOT NULL)`

// broughtFileLeft is one that was let by.
type broughtFileLeft struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Bytes int64             `json:"bytes"`
	Why   bringin.RiskyKind `json:"why"`
}

// broughtRisky says why one of a file's own files could run on someone's
// computer, "" for one that couldn't. Its bytes are those the file index gives,
// counted already; a picture a page is drawn with is no file of its own.
func broughtRisky(entry workspaceImportArchiveFile, bytes io.ReaderAt) (bringin.RiskyKind, error) {
	return bringin.Risky(entry.Name, bytes, entry.Bytes)
}

// letBroughtFileBy says why a file is left out, "" for one that comes in.
func letBroughtFileBy(
	payload workspaceImportJobPayload, entry workspaceImportArchiveFile, open func() (io.ReaderAt, func() error, error),
) (bringin.RiskyKind, error) {
	if payload.Gate != broughtGateShared || slices.Contains(payload.Take, entry.SourceID) {
		return "", nil
	}
	bytes, closed, err := open()
	if err != nil {
		return "", err
	}
	defer closed()
	why, err := broughtRisky(entry, bytes)
	if err != nil {
		return "", workspaceImportStorageErrorAt(err, "archive-file-risky")
	}
	return why, nil
}

func noteBroughtFileLeft(tx *sql.Tx, entry workspaceImportArchiveFile, why bringin.RiskyKind) error {
	if _, err := tx.Exec(broughtFilesLeftTable); err != nil {
		return workspaceImportStorageErrorAt(err, "archive-files-left")
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO brought_files_left (source_id, name, bytes, why) VALUES (?, ?, ?, ?)`,
		entry.SourceID, bringin.ShownName(entry.Name), entry.Bytes, string(why)); err != nil {
		return workspaceImportStorageErrorAt(err, "archive-files-left")
	}
	return nil
}

// broughtFilesLeft are the files let by, in the order they stand in the file.
func broughtFilesLeft(db *sql.DB) ([]broughtFileLeft, error) {
	if _, err := db.Exec(broughtFilesLeftTable); err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-files-left")
	}
	rows, err := db.Query(`SELECT source_id, name, bytes, why FROM brought_files_left ORDER BY rowid`)
	if err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-files-left")
	}
	defer rows.Close()
	left := []broughtFileLeft{}
	for rows.Next() {
		one := broughtFileLeft{}
		if err := rows.Scan(&one.ID, &one.Name, &one.Bytes, &one.Why); err != nil {
			return nil, workspaceImportStorageErrorAt(err, "archive-files-left")
		}
		left = append(left, one)
	}
	return left, rows.Err()
}
