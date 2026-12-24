package store

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// stepReleasedKeys writes down, as each record lets go of them, the keys of
// the bytes in the messenger's area of the large-file folder its records
// pointed to — the places Holds reads (heldPlaces) — when the record goes or
// its key changes. The large-file folder's clean-up asks about these each
// hour (ReleasedKeys) rather than about every byte the messenger keeps, and
// forgets them once it has. A table one of these names that a later step
// makes anew takes its trigger again.
var stepReleasedKeys = releasedKeysSQL(releasedPlaces)

// heldPlaces are the places, a table and its column, the messenger's records
// keep the keys of bytes of its area in: Holds asks each, so the clean-up
// never lets go of bytes one of them points to. A place added later takes a
// step of its own making its triggers (releasedKeysSQL's) and joins these.
var heldPlaces = slices.Concat(releasedPlaces, outsidePhotoPlace, workspaceExportPlace)

// releasedPlaces are the places step 86 made the triggers of, as it made
// them: never changed, as a step once made isn't.
var releasedPlaces = [][2]string{
	{"files", "stored_key"},
	{"files", "preview_key"},
	{"files", "thumb_key"},
	{"users", "tomb_photo_key"},
	{"profiles", "photo_key"},
	{"profiles", "name_recording_key"},
	{"workspaces", "icon_key"},
	{"emoji", "image_key"},
	{"ediscovery_exports", "stored_key"},
	{"import_jobs", "stored_key"},
	{"file_uploads", "stored_key"},
	{"apps", "icon"},
}

func releasedKeysSQL(held [][2]string) string {
	return `
CREATE TABLE released_keys (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	key TEXT NOT NULL
) STRICT;` + releaseTriggersSQL(held) + "\n"
}

// releaseTriggersSQL are the triggers that write down the keys some places
// let go of.
func releaseTriggersSQL(held [][2]string) string {
	statements := []string{""}
	for _, place := range held {
		table, column := place[0], place[1]
		name := table + "_" + column
		statements = append(statements, `
CREATE TRIGGER released_`+name+`_deleted AFTER DELETE ON `+table+`
	WHEN OLD.`+column+` IS NOT NULL AND OLD.`+column+` <> ''
	BEGIN INSERT INTO released_keys (key) VALUES (OLD.`+column+`); END;
CREATE TRIGGER released_`+name+`_changed AFTER UPDATE OF `+column+` ON `+table+`
	WHEN OLD.`+column+` IS NOT NULL AND OLD.`+column+` <> '' AND OLD.`+column+` IS NOT NEW.`+column+`
	BEGIN INSERT INTO released_keys (key) VALUES (OLD.`+column+`); END;`)
	}
	return strings.Join(statements, "\n")
}

// Released is a key the messenger's records let go of, as its file wrote
// it down.
type Released struct {
	Seq int64
	Key string
}

// ReleasedKeys reads the keys the messenger's records let go of written down
// after seq, in order, most at a time.
func (store *Store) ReleasedKeys(ctx context.Context, after int64, most int) ([]Released, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT seq, key FROM released_keys WHERE seq > ? ORDER BY seq LIMIT ?`, after, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	taken := []Released{}
	for rows.Next() {
		release := Released{}
		if err := rows.Scan(&release.Seq, &release.Key); err != nil {
			return nil, err
		}
		taken = append(taken, release)
	}
	return taken, rows.Err()
}

// ForgetReleased forgets the keys the clean-up has dealt with.
func (store *Store) ForgetReleased(ctx context.Context, seqs []int64) error {
	encoded, err := json.Marshal(seqs)
	if err != nil {
		return err
	}
	_, err = store.exec(ctx, `DELETE FROM released_keys WHERE seq IN (SELECT value FROM json_each(?))`, string(encoded))
	return err
}
