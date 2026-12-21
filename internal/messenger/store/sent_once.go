package store

import (
	"context"
	"database/sql"
	"errors"
)

// A message whose answer was lost on its way is sent again by its sender's
// screen under the ID it gave it the first time (client_msg_id): what was
// posted in the conversation under that ID is that message, not another —
// and one deleted since, from another device, stays deleted.

// stepSentOnce finds a person's message by the ID their screen gave it.
const stepSentOnce = `
CREATE INDEX messages_client ON messages(user, client_msg_id) WHERE client_msg_id IS NOT NULL;
`

// ErrSentAlready is a message to be posted once that was posted already.
var ErrSentAlready = errors.New("messenger store: sent already")

// The one that stands, where one of several does.
const sentAs = `SELECT ts, deleted_at IS NOT NULL AS gone FROM messages
	WHERE user = ? AND client_msg_id = ? AND conversation = ? ORDER BY gone LIMIT 1`

// SentAs is the time of the message a person sent in a conversation under
// an ID of their screen's, 0 when there was none, and whether it was deleted
// since.
func (store *Store) SentAs(ctx context.Context, conversation, user int64, client string) (int64, bool, error) {
	return timeOf(store.db.QueryRowContext(ctx, sentAs, user, client, conversation))
}

func (w *Writer) sentAs(message Message) (int64, error) {
	ts, _, err := timeOf(w.row(sentAs, message.User, message.ClientMsgID, message.Conversation))
	return ts, err
}

func timeOf(row *sql.Row) (ts int64, gone bool, err error) {
	if err := row.Scan(&ts, &gone); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	return ts, gone, nil
}
