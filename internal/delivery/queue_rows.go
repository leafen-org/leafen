package delivery

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
)

// queuedRow is an item as an outbox's table keeps it, its person or address
// in UserID.
type queuedRow struct {
	ID     string `json:"id"`
	Place  string `json:"place"`
	UserID string `json:"userId"`
	Due    int64  `json:"due"`
}

// insertQueued puts the items in an outbox's table in one statement, each
// pending from its Due on, an item queued already left as it was: queued a
// statement each, a change telling someone of a thousand rows queued their
// thousand notices' mail and pushes inside its write (2026-12-14). A mail
// outbox's table keeps when an item falls due besides (withDue), and one whose
// places are rows of its own file keeps none for an item of no place (placeless).
func insertQueued(ctx context.Context, store Store, table string, now int64, rows []queuedRow, withDue, placeless bool) error {
	if len(rows) == 0 {
		return nil
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	dueColumn, dueValue, place := "", "", "json_extract([[item]].[[value]], '$.place')"
	if placeless {
		place = "NULLIF(" + place + ", '')"
	}
	if withDue {
		dueColumn, dueValue = "[[due_at]], ", "json_extract([[item]].[[value]], '$.due'), "
	}
	_, err = store.DB().NewQuery(`
		INSERT INTO ` + table + ` (
			[[notification_id]], [[workspace_id]], [[user_id]], [[status]], ` + dueColumn + `
			[[attempts]], [[next_attempt_at]], [[created_at]], [[updated_at]]
		)
		SELECT json_extract([[item]].[[value]], '$.id'), ` + place + `,
			json_extract([[item]].[[value]], '$.userId'), 'pending', ` + dueValue + `
			0, json_extract([[item]].[[value]], '$.due'), {:now}, {:now}
		FROM json_each({:items}) AS [[item]] WHERE true
		ON CONFLICT ([[notification_id]]) DO NOTHING
	`).WithContext(ctx).Bind(dbx.Params{"items": string(encoded), "now": now}).Execute()
	return err
}
