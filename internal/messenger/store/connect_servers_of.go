package store

import (
	"context"
	"encoding/json"
)

// ServersOf are the other servers each of some conversations is shared
// with, read together: a copy's host, or the servers one kept here was
// shared with that aren't blocked.
func (store *Store) ServersOf(ctx context.Context, conversations []int64) (map[int64][]string, error) {
	asked, err := json.Marshal(conversations)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT pk, host_server FROM conversations WHERE pk IN (SELECT value FROM json_each(?1)) AND host_server IS NOT NULL
		UNION SELECT i.conversation, i.server FROM connect_invites AS i JOIN conversations AS c ON c.pk = i.conversation AND c.host_server IS NULL
		JOIN remote_servers AS s ON s.id = i.server
		WHERE i.conversation IN (SELECT value FROM json_each(?1)) AND i.status = 'approved' AND i.direction = 'outgoing' AND s.trust != 'blocked'`, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64][]string{}
	for rows.Next() {
		var conversation int64
		var server string
		if err := rows.Scan(&conversation, &server); err != nil {
			return nil, err
		}
		found[conversation] = append(found[conversation], server)
	}
	return found, rows.Err()
}
