package store

import (
	"context"
	"encoding/json"
)

// CanvasIn is a canvas and the conversations it is in, of those asked of:
// shared there, opened to them, or at their top.
type CanvasIn struct {
	File   File
	Places []int64
}

// CanvasesIn are the canvases in some conversations, as an export of them
// lists them.
func (store *Store) CanvasesIn(ctx context.Context, conversations []int64) ([]CanvasIn, error) {
	list, err := json.Marshal(conversations)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT f.id, json_group_array(DISTINCT s.conversation) FROM files AS f JOIN (
			SELECT file, conversation FROM file_shares
			UNION SELECT file, conversation FROM file_access WHERE conversation IS NOT NULL
			UNION SELECT t.pk, c.conversation FROM conversation_tabs AS c JOIN files AS t ON t.id = c.target WHERE c.kind = 'canvas'
		) AS s ON s.file = f.pk
		WHERE f.filetype = ?1 AND f.deleted_at IS NULL AND s.conversation IN (SELECT value FROM json_each(?2))
		GROUP BY f.pk ORDER BY f.pk`, CanvasFiletype, string(list))
	if err != nil {
		return nil, err
	}
	found := map[string][]int64{}
	order := []string{}
	for rows.Next() {
		var id, places string
		if err := rows.Scan(&id, &places); err != nil {
			rows.Close()
			return nil, err
		}
		in := []int64{}
		if err := json.Unmarshal([]byte(places), &in); err != nil {
			rows.Close()
			return nil, err
		}
		found[id], order = in, append(order, id)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	canvases := []CanvasIn{}
	for _, id := range order {
		file, err := store.FileByID(ctx, id)
		if err != nil {
			return nil, err
		}
		canvases = append(canvases, CanvasIn{File: file, Places: found[id]})
	}
	return canvases, nil
}
