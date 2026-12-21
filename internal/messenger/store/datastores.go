package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// A server-run app's datastores (apps.datastore.*): the items it keeps, each
// its JSON object under its primary key's value, in the tables the first
// data model laid out for them (app_datastores, datastore_items). A
// datastore is named again with its key and attributes each time it is
// written, as the app's manifest says it now.

// DatastoreItem is one item an app keeps.
type DatastoreItem struct {
	ID string
	// Item is the item, as JSON.
	Item      string
	UpdatedAt int64
}

// NameDatastore keeps what an app's manifest says of one of its datastores,
// before its items are written.
func (w *Writer) NameDatastore(app, name, primaryKey, attributes string) error {
	_, err := w.exec(`INSERT INTO app_datastores (app, name, primary_key, attributes) VALUES (?, ?, ?, ?)
		ON CONFLICT (app, name) DO UPDATE SET primary_key = excluded.primary_key, attributes = excluded.attributes`, app, name, primaryKey, attributes)
	return err
}

// PutDatastoreItem keeps an item in place of the one with its key.
func (w *Writer) PutDatastoreItem(app, datastore string, item DatastoreItem, at time.Time) error {
	_, err := w.exec(`INSERT INTO datastore_items (app, datastore, item_id, item, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (app, datastore, item_id) DO UPDATE SET item = excluded.item, updated_at = excluded.updated_at`, app, datastore, item.ID, item.Item, at.Unix())
	return err
}

// DatastoreItemOf is an item by its key, for a write that changes part of
// it; ErrNotFound for none.
func (w *Writer) DatastoreItemOf(app, datastore, id string) (DatastoreItem, error) {
	one := DatastoreItem{ID: id}
	err := w.row(`SELECT item, updated_at FROM datastore_items WHERE app = ? AND datastore = ? AND item_id = ?`, app, datastore, id).Scan(&one.Item, &one.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// DeleteDatastoreItems lets items go, answering whether each was there.
func (w *Writer) DeleteDatastoreItems(app, datastore string, ids []string) ([]bool, error) {
	there := make([]bool, len(ids))
	for at, id := range ids {
		result, err := w.exec(`DELETE FROM datastore_items WHERE app = ? AND datastore = ? AND item_id = ?`, app, datastore, id)
		if err != nil {
			return nil, err
		}
		gone, _ := result.RowsAffected()
		there[at] = gone > 0
	}
	return there, nil
}

// DatastoreItems are items by their keys, those there.
func (store *Store) DatastoreItems(ctx context.Context, app, datastore string, ids []string) (map[string]DatastoreItem, error) {
	found := map[string]DatastoreItem{}
	for _, id := range ids {
		one := DatastoreItem{ID: id}
		err := store.db.QueryRowContext(ctx, `SELECT item, updated_at FROM datastore_items WHERE app = ? AND datastore = ? AND item_id = ?`, app, datastore, id).
			Scan(&one.Item, &one.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return nil, err
		}
		found[id] = one
	}
	return found, nil
}

// DatastorePage is at most most items after a key ("" from the first), in
// their keys' order — fewer once they come to bytes together, though always
// one —, and whether more come after.
func (store *Store) DatastorePage(ctx context.Context, app, datastore, after string, most, bytes int) ([]DatastoreItem, bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT item_id, item, updated_at FROM datastore_items WHERE app = ? AND datastore = ? AND item_id > ?
		ORDER BY item_id LIMIT ?`, app, datastore, after, most+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items, held := []DatastoreItem{}, 0
	for rows.Next() {
		if len(items) == most || held >= bytes {
			return items, true, nil
		}
		one := DatastoreItem{}
		if err := rows.Scan(&one.ID, &one.Item, &one.UpdatedAt); err != nil {
			return nil, false, err
		}
		items, held = append(items, one), held+len(one.Item)
	}
	return items, false, rows.Err()
}

// DatastoreSize is how many items a datastore has.
func (store *Store) DatastoreSize(ctx context.Context, app, datastore string) (int, error) {
	size := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM datastore_items WHERE app = ? AND datastore = ?`, app, datastore).Scan(&size)
	return size, err
}
