package store

import (
	"context"
	"encoding/json"
)

// A message scheduled with files holds them while it waits: files of its
// writer's from then on, unshared, or some they picked among those there are.
// Deleted, or hidden by a rule, one goes from the message too, and the rest is
// sent without it; what its writer may no longer read then stays behind as
// well, as nobody shares what they can't open. A canvas or a list is held the
// same way, and goes as its link.

const stepScheduledFiles = `
CREATE TABLE scheduled_files (
	scheduled TEXT NOT NULL REFERENCES scheduled_messages(id) ON DELETE CASCADE,
	place INTEGER NOT NULL,
	file INTEGER NOT NULL REFERENCES files(pk) ON DELETE CASCADE,
	PRIMARY KEY (scheduled, place)
) STRICT, WITHOUT ROWID;
CREATE INDEX scheduled_files_file ON scheduled_files(file);
`

// awaited says a file, f, waits in a scheduled message: where that goes it is
// as one shared at that time, still to come, so no rule on old files lets go
// of it meanwhile.
const awaited = `EXISTS (SELECT 1 FROM scheduled_files AS w JOIN scheduled_messages AS s ON s.id = w.scheduled JOIN conversations AS sc ON sc.pk = s.conversation
	WHERE w.file = f.pk AND s.sent_ts IS NULL AND s.deleted_at IS NULL AND sc.erased_at IS NULL)`

// holdScheduled keeps a scheduled message's files, in their order.
func (w *Writer) holdScheduled(id string, files []File) error {
	for place, file := range files {
		if _, err := w.exec(`INSERT INTO scheduled_files (scheduled, place, file) VALUES (?, ?, ?)`, id, place, file.PK); err != nil {
			return err
		}
	}
	return nil
}

// gatherScheduled reads the files scheduled messages hold, those that are
// still there.
func (store *Store) gatherScheduled(ctx context.Context, list []Scheduled) error {
	if len(list) == 0 {
		return nil
	}
	at, ids := map[string]int{}, make([]string, len(list))
	for i, item := range list {
		at[item.ID], ids[i] = i, item.ID
	}
	wanted, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT h.scheduled, `+fileColumns+` FROM scheduled_files AS h JOIN files AS f ON f.pk = h.file
		WHERE h.scheduled IN (SELECT value FROM json_each(?)) AND f.deleted_at IS NULL AND f.hidden = 0 ORDER BY h.scheduled, h.place`, string(wanted))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		file, err := scanFile(func(dest ...any) error { return rows.Scan(append([]any{&id}, dest...)...) })
		if err != nil {
			return err
		}
		list[at[id]].Files = append(list[at[id]].Files, file)
	}
	return rows.Err()
}
