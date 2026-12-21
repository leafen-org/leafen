package store

import (
	"context"
	"encoding/json"
)

// ChannelCounts are what an administrator's list of channels says of each
// beyond its people, as Slack's channel management does: those in it from
// other servers and the servers they are of, its managers, and the canvases
// and lists among its tabs.
type ChannelCounts struct {
	Outside  int
	Servers  []string
	Managers int
	Canvases int
	Lists    int
}

// countsOf are the sums of channelCounts each needs, by the channel's key (c.pk).
const (
	outsideCount  = `(SELECT count(*) FROM conversation_members AS m JOIN users AS u ON u.pk = m.user WHERE m.conversation = c.pk AND u.kind = 'remote')`
	managersCount = `(SELECT count(*) FROM conversation_members WHERE conversation = c.pk AND channel_manager = 1)`
)

// CountsOfChannels are those of some channels, by their keys.
func (store *Store) CountsOfChannels(ctx context.Context, conversations []int64) (map[int64]ChannelCounts, error) {
	keys, err := json.Marshal(append([]int64{}, conversations...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, `+outsideCount+`,
		ifnull((SELECT json_group_array(DISTINCT s.name) FROM conversation_members AS m JOIN remote_users AS r ON r.user = m.user
			JOIN remote_servers AS s ON s.id = r.server WHERE m.conversation = c.pk), '[]'),
		`+managersCount+`,
		(SELECT count(*) FROM conversation_tabs WHERE conversation = c.pk AND kind = 'canvas'),
		(SELECT count(*) FROM conversation_tabs WHERE conversation = c.pk AND kind = 'list')
		FROM conversations AS c WHERE c.pk IN (SELECT value FROM json_each(?))`, string(keys))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[int64]ChannelCounts{}
	for rows.Next() {
		var pk int64
		var servers string
		one := ChannelCounts{}
		if err := rows.Scan(&pk, &one.Outside, &servers, &one.Managers, &one.Canvases, &one.Lists); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(servers), &one.Servers); err != nil {
			return nil, err
		}
		counts[pk] = one
	}
	return counts, rows.Err()
}
