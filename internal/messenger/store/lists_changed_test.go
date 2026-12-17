package store

import (
	"path/filepath"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/listdoc"
)

// Lists made before their file kept when they last changed say it once the
// messenger's file comes to that step: one changed since is not taken for
// one left as it was made.
func TestListsMadeBeforeSayWhenTheyChanged(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "messenger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	made := time.Unix(1_700_000_000, 0)
	later := made.Add(19 * 24 * time.Hour)
	if _, err := store.db.ExecContext(ctx, `INSERT INTO organizations (id, name, created_at) VALUES ('E1', 'Org', 1);
		INSERT INTO users (id, kind, account_id, created_at) VALUES ('UONE', 'person', 'one', 1)`); err != nil {
		t.Fatal(err)
	}
	var edited, filled, left File
	if err := store.Write(ctx, func(w *Writer) error {
		list := List{Columns: []listdoc.Column{{ID: "Col1", Key: "name", Type: "text", Primary: true}}}
		for id, file := range map[string]*File{"Fedited": &edited, "Ffilled": &filled, "Fleft": &left} {
			if *file, err = w.NewList(id, 1, "E1", id, list, made); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `UPDATE lists SET edited_at = ?1 WHERE file = ?2;
		INSERT INTO list_items (id, list, position, cells, created_at, updated_at) VALUES ('Rec1', ?3, 1, '{}', ?4, ?1)`, later.Unix(), edited.PK, filled.PK, made.Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, stepListsChanged); err != nil {
		t.Fatal(err)
	}
	due, err := store.CanvasesDue(ctx, "E1", later.Add(-24*time.Hour).Unix(), FileDue{}, 10)
	if err != nil || len(due) != 1 || due[0].PK != left.PK {
		t.Fatalf("due: %v, %v; want only the one left as it was made", due, err)
	}
}
