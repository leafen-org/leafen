package store

import (
	"context"
	"encoding/json"
)

// The messages a draft or a scheduled message is to forward: each named by
// where it stands, not copied, so what its writer may read of it then is what
// goes. A scheduled message keeps what each said when it was scheduled as well
// (attachments); a draft, which goes when its writer sends it, reads it anew.

// stepWaitingForwards keeps them, and finds those of the messages scheduled
// before by what their attachments carry.
const stepWaitingForwards = `
CREATE TABLE waiting_forwards (
	draft TEXT REFERENCES drafts(id) ON DELETE CASCADE,
	scheduled TEXT REFERENCES scheduled_messages(id) ON DELETE CASCADE,
	place INTEGER NOT NULL,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	ts INTEGER NOT NULL,
	CHECK ((draft IS NULL) != (scheduled IS NULL))
) STRICT;
CREATE UNIQUE INDEX waiting_forwards_draft ON waiting_forwards(draft, conversation, ts) WHERE draft IS NOT NULL;
CREATE UNIQUE INDEX waiting_forwards_scheduled ON waiting_forwards(scheduled, conversation, ts) WHERE scheduled IS NOT NULL;
CREATE INDEX waiting_forwards_message ON waiting_forwards(conversation, ts);
INSERT OR IGNORE INTO waiting_forwards (scheduled, place, conversation, ts)
	SELECT s.id, card.key, c.pk, CAST(replace(json_extract(card.value, '$.ts'), '.', '') AS INTEGER)
	FROM scheduled_messages AS s, json_each(CASE WHEN json_valid(s.attachments) THEN s.attachments ELSE '[]' END) AS card
	JOIN conversations AS c ON c.id = json_extract(card.value, '$.channel_id')
	WHERE s.sent_ts IS NULL AND s.deleted_at IS NULL AND json_extract(card.value, '$.is_share') = 1
		AND json_extract(card.value, '$.ts') LIKE '%.______';
`

// MessageAt is a message by where it stands: its conversation and its time.
type MessageAt struct {
	Conversation int64
	ChannelID    string
	TS           int64
}

// DraftForwards has a draft forward messages: those alone, or — join — those
// after the ones it has.
func (w *Writer) DraftForwards(draft string, messages []MessageAt, join bool) error {
	return w.keepForwards("draft", draft, messages, join)
}

func (w *Writer) keepForwards(owner, id string, messages []MessageAt, join bool) error {
	if !join {
		if _, err := w.exec(`DELETE FROM waiting_forwards WHERE `+owner+` = ?`, id); err != nil {
			return err
		}
	}
	for _, one := range messages {
		if _, err := w.exec(`INSERT OR IGNORE INTO waiting_forwards (`+owner+`, place, conversation, ts)
			VALUES (?1, (SELECT ifnull(max(place), -1) + 1 FROM waiting_forwards WHERE `+owner+` = ?1), ?2, ?3)`, id, one.Conversation, one.TS); err != nil {
			return err
		}
	}
	return nil
}

// forwardsOf are the messages drafts or scheduled messages (owner) are to
// forward, by the ID of each, in their order.
func (store *Store) forwardsOf(ctx context.Context, owner string, ids []string) (map[string][]MessageAt, error) {
	found := map[string][]MessageAt{}
	if len(ids) == 0 {
		return found, nil
	}
	wanted, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT f.`+owner+`, f.conversation, c.id, f.ts FROM waiting_forwards AS f JOIN conversations AS c ON c.pk = f.conversation
		WHERE f.`+owner+` IN (SELECT value FROM json_each(?)) ORDER BY f.`+owner+`, f.place`, string(wanted))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		one := MessageAt{}
		if err := rows.Scan(&id, &one.Conversation, &one.ChannelID, &one.TS); err != nil {
			return nil, err
		}
		found[id] = append(found[id], one)
	}
	return found, rows.Err()
}
