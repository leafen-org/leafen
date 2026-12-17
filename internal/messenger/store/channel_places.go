package store

import (
	"context"
	"errors"
)

// Who a channel lets in, by where it is: as Slack's Grid has it, a channel
// is in some of its organization's workspaces, and only their people come
// into it — whoever of the organization is in none of them can't see it, so
// isn't added. One shared with the whole organization takes any of it, and
// one placed nowhere (made before channels had places) anyone. Another
// server's person, a bot and someone brought over are let in by those who
// bring them (their server, their app, the import).

// ErrNotInPlaces is a person of the server let into a channel in none of
// whose workspaces they are.
var ErrNotInPlaces = errors.New("messenger store: the person is in none of the channel's workspaces")

// outsideQuery says whether the person at ?2 is kept out of the channel at
// ?1 by where it is.
const outsideQuery = `SELECT EXISTS (SELECT 1 FROM users WHERE pk = ?2 AND kind = 'person')
	AND EXISTS (SELECT 1 FROM conversations WHERE pk = ?1 AND kind IN ('public', 'private') AND org_wide = 0)
	AND EXISTS (SELECT 1 FROM conversation_workspaces WHERE conversation = ?1)
	AND NOT EXISTS (SELECT 1 FROM conversation_workspaces AS cw JOIN workspace_members AS wm ON wm.workspace = cw.workspace
		WHERE cw.conversation = ?1 AND wm.user = ?2 AND wm.left_at IS NULL)`

func (w *Writer) outsidePlaces(conversation, user int64) (bool, error) {
	var outside bool
	err := w.row(outsideQuery, conversation, user).Scan(&outside)
	return outside, err
}

// OutsidePlaces says whether a person is kept out of a channel by where it
// is, for those who add many at once to leave them out.
func (store *Store) OutsidePlaces(ctx context.Context, conversation, user int64) (bool, error) {
	var outside bool
	err := store.db.QueryRowContext(ctx, outsideQuery, conversation, user).Scan(&outside)
	return outside, err
}
