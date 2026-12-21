package store

import "strings"

// releasedBlobs writes down, as each record lets go of them, the keys of the
// stored files' bytes the drive's records pointed to — a version, a purged
// or held one, a vault export's file, a content's piece, an upload's piece,
// a small picture, a file's drawn pages — when the record goes or its key
// changes, the cascades of a file deleted with its versions too. The stored
// files' clean-up asks about these each hour (drive.Released) rather than
// about every byte the drive keeps, and forgets them once it has. A table
// one of these names that a later migration makes anew takes its trigger
// again.
var releasedBlobs = releasedBlobsSQL([][2]string{
	{"revisions", "blob"},
	{"purged_revisions", "blob"},
	{"vault_revisions", "blob"},
	{"vault_export_files", "blob"},
	{"chunks", "key"},
	{"upload_parts", "key"},
	{"thumbnails", "key"},
	{"seen_pages", "key"},
})

func releasedBlobsSQL(held [][2]string) string {
	statements := []string{`
CREATE TABLE released_blobs (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	key TEXT NOT NULL
);`}
	for _, place := range held {
		statements = append(statements, releasing(place[0], place[1]))
	}
	return strings.Join(statements, "\n") + "\n"
}

// releasing is the triggers that write down the keys a table's column lets go of.
func releasing(table, column string) string {
	return `
CREATE TRIGGER released_` + table + `_deleted AFTER DELETE ON ` + table + `
	WHEN OLD.` + column + ` IS NOT NULL AND OLD.` + column + ` <> ''
	BEGIN INSERT INTO released_blobs (key) VALUES (OLD.` + column + `); END;
CREATE TRIGGER released_` + table + `_changed AFTER UPDATE OF ` + column + ` ON ` + table + `
	WHEN OLD.` + column + ` IS NOT NULL AND OLD.` + column + ` <> '' AND OLD.` + column + ` IS NOT NEW.` + column + `
	BEGIN INSERT INTO released_blobs (key) VALUES (OLD.` + column + `); END;`
}
