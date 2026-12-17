package store

import "context"

// FilePlace is where a file shows: a message it is on (TS), or a
// conversation's tab it is (TS 0).
type FilePlace struct {
	Conversation int64
	TS           int64
}

// FilePlaces are where a file shows — the messages it is on, then the tabs
// it is —, the oldest first.
func (store *Store) FilePlaces(ctx context.Context, file int64, id string) ([]FilePlace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, ts FROM (
			SELECT conversation, ts, shared_at AS at FROM file_shares WHERE file = ?
			UNION ALL SELECT conversation, 0, created_at FROM conversation_tabs WHERE target = ?)
		ORDER BY at`, file, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	places := []FilePlace{}
	for rows.Next() {
		place := FilePlace{}
		if err := rows.Scan(&place.Conversation, &place.TS); err != nil {
			return nil, err
		}
		places = append(places, place)
	}
	return places, rows.Err()
}
