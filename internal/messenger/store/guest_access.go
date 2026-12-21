package store

import "context"

// A channel may be kept from guests (ChannelRules.Guests), as Slack's
// settings have it: none is let in by whatever way people come in (Join), and
// those there go as it is turned off (setChannelPrefs).

const keepsGuestsOut = `ifnull(json_extract(c.prefs, '$.guest_access.enabled'), 1) = 0`

// keptFromGuests says whether a person is a guest a channel lets none of in.
func (w *Writer) keptFromGuests(conversation, user int64) (bool, error) {
	var kept bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = ?1 AND `+keepsGuestsOut+` AND `+onlyGuest("?2", "c.org")+`)`,
		conversation, user).Scan(&kept)
	return kept, err
}

// KeepsGuestsOut says whether a channel lets no guest in.
func (w *Writer) KeepsGuestsOut(conversation int64) (bool, error) {
	var kept bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = ? AND `+keepsGuestsOut+`)`, conversation).Scan(&kept)
	return kept, err
}

// GuestsIn are the guests in a channel.
func (store *Store) GuestsIn(ctx context.Context, conversation int64) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT cm.user FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.conversation = ? AND `+onlyGuest("cm.user", "c.org")+` ORDER BY cm.user`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	guests := []int64{}
	for rows.Next() {
		var guest int64
		if err := rows.Scan(&guest); err != nil {
			return nil, err
		}
		guests = append(guests, guest)
	}
	return guests, rows.Err()
}
