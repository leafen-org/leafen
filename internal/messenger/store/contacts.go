package store

import "context"

// Together says whether two people are in a conversation that goes on: one
// works with the other there.
func (store *Store) Together(ctx context.Context, one, other int64) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_members AS a JOIN conversation_members AS b ON b.conversation = a.conversation
		JOIN conversations AS c ON c.pk = a.conversation WHERE a.user = ? AND b.user = ? AND c.archived_at IS NULL)`, one, other).Scan(&found)
	return found == 1, err
}

// MeetsPeopleOf says whether someone here is in a conversation that goes on
// with someone of a server's own — one met there, or one a third server said
// is at home there.
func (store *Store) MeetsPeopleOf(ctx context.Context, server string, user int64) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_members AS a JOIN conversation_members AS b ON b.conversation = a.conversation
		JOIN conversations AS c ON c.pk = a.conversation WHERE a.user = ?1 AND c.archived_at IS NULL AND b.user IN (
			SELECT h.user FROM remote_names AS h WHERE h.server = ?2 AND h.home = 1
			UNION SELECT r.user FROM remote_users AS r WHERE r.server = ?2
				AND NOT EXISTS (SELECT 1 FROM remote_names AS h WHERE h.user = r.user AND h.home = 1 AND h.server != ?2)))`, user, server).Scan(&found)
	return found == 1, err
}
