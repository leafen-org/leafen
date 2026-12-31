package app

import (
	sqlite3 "modernc.org/sqlite/lib"

	"leafen.org/leafen/internal/keptroom"
)

// diskFull says whether a failure is the disk having no room left, as the
// system or SQLite says it (keptroom.Full), the errors of a record's fields
// looked in as well.
func diskFull(err error) bool {
	return keptroom.Full(err) || isSQLiteBaseCode(err, sqlite3.SQLITE_FULL)
}
