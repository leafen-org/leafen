package store

import (
	"context"
	"database/sql"
	"errors"
)

// IsMember says whether a user is in a conversation.
func (w *Writer) IsMember(conversation, user int64) (bool, error) {
	return isMember(w.row(memberThere, conversation, user))
}

// IsMember says whether someone is in a conversation.
func (store *Store) IsMember(ctx context.Context, conversation, user int64) (bool, error) {
	return isMember(store.db.QueryRowContext(ctx, memberThere, conversation, user))
}

const memberThere = `SELECT 1 FROM conversation_members WHERE conversation = ? AND user = ?`

func isMember(row *sql.Row) (bool, error) {
	var found int
	err := row.Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
