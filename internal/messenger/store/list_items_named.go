package store

import (
	"context"
	"encoding/json"
)

// ListItemsNamed are those of a list's items whose IDs are given, in no
// order; one not the list's isn't among them.
func (store *Store) ListItemsNamed(ctx context.Context, list int64, ids []string) ([]ListItem, error) {
	named, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	return scanItems(store.db.QueryContext(ctx, itemQuery+`WHERE i.list = ? AND i.id IN (SELECT value FROM json_each(?))`, list, string(named)))
}
