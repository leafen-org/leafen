package store

import (
	"context"

	"leafen.org/leafen/internal/messenger/ids"
)

// Bookmark is a link or a file a channel keeps in a folder at its top, or
// the folder itself (bookmark_folders.go), as Slack's: a person or an app's
// Web API adds one, everyone sees it among the channel's.
type Bookmark struct {
	ID, Title, Link, Emoji, Type string
	// Parent is the folder it is in, Entity the file it is, by their IDs.
	Parent, Entity       string
	Position             int64
	CreatedAt, UpdatedAt int64
	// UpdatedBy is who changed it last, their ID.
	UpdatedBy string
}

// Bookmarks are a conversation's, in their order.
func (store *Store) Bookmarks(ctx context.Context, conversation int64) ([]Bookmark, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT b.id, b.title, b.link, b.emoji, b.type, ifnull(b.parent, ''), ifnull(b.entity, ''),
			b.position, b.created_at, b.updated_at, ifnull(u.id, '')
		FROM bookmarks AS b LEFT JOIN users AS u ON u.pk = b.updated_by WHERE b.conversation = ? ORDER BY b.position, b.id`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Bookmark{}
	for rows.Next() {
		one := Bookmark{}
		if err := rows.Scan(&one.ID, &one.Title, &one.Link, &one.Emoji, &one.Type, &one.Parent, &one.Entity,
			&one.Position, &one.CreatedAt, &one.UpdatedAt, &one.UpdatedBy); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// AddBookmark puts a bookmark after the conversation's others.
func (w *Writer) AddBookmark(conversation, user int64, one Bookmark) (Bookmark, error) {
	var err error
	if one.ID, err = ids.Named("Bk", 10); err != nil {
		return one, err
	}
	err = w.row(`INSERT INTO bookmarks (id, conversation, title, type, link, emoji, parent, entity, position, created_by, created_at, updated_by, updated_at)
		SELECT ?1, ?2, ?3, ?4, ?5, ?6, nullif(?9, ''), nullif(?10, ''), ifnull(max(position), 0) + 1, ?7, ?8, ?7, ?8 FROM bookmarks WHERE conversation = ?2 RETURNING position`,
		one.ID, conversation, one.Title, one.Type, one.Link, one.Emoji, user, one.CreatedAt, one.Parent, one.Entity).Scan(&one.Position)
	return one, err
}

// EditBookmark changes what a bookmark says and opens.
func (w *Writer) EditBookmark(one Bookmark, user int64) error {
	_, err := w.exec(`UPDATE bookmarks SET title = ?, link = ?, emoji = ?, updated_by = ?, updated_at = ? WHERE id = ?`, one.Title, one.Link, one.Emoji, user, one.UpdatedAt, one.ID)
	return err
}

// RemoveBookmark takes a bookmark away.
func (w *Writer) RemoveBookmark(id string) error {
	_, err := w.exec(`DELETE FROM bookmarks WHERE id = ?`, id)
	return err
}

// CloseDM puts a direct message away from a person's list until something
// new is said in it, or (open) has it there again.
func (w *Writer) CloseDM(conversation, user int64, open bool) error {
	_, err := w.exec(`UPDATE conversation_members SET closed_ts = CASE WHEN ?3 THEN 0 ELSE max(1, ifnull((SELECT latest_ts FROM conversations WHERE pk = ?1), 0)) END
		WHERE conversation = ?1 AND user = ?2 AND (?3 = 0 OR closed_ts != 0)`, conversation, user, open)
	return err
}

// Place is a message by where and when it was posted.
type Place struct{ Conversation, TS int64 }

// Reacted is a message someone reacted to, and when they last did.
type Reacted struct {
	Place
	At int64
}

// ReactedBy are the messages someone reacted to that a viewer may read, the
// latest reaction first.
// after, those reacted to before one (zero for the latest).
func (store *Store) ReactedBy(ctx context.Context, user, viewer int64, after Reacted, limit int) ([]Reacted, error) {
	if after.At == 0 {
		after = Reacted{At: 1 << 60}
	}
	rows, err := store.db.QueryContext(ctx, `SELECT r.conversation, r.ts, max(r.created_at) FROM reactions AS r JOIN conversations AS c ON c.pk = r.conversation
		WHERE r.user = ?1 AND `+store.readableHere("?2")+` GROUP BY r.conversation, r.ts
		HAVING (max(r.created_at), r.conversation, r.ts) < (?3, ?4, ?5)
		ORDER BY max(r.created_at) DESC, r.conversation DESC, r.ts DESC LIMIT ?6`, user, viewer, after.At, after.Conversation, after.TS, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	places := []Reacted{}
	for rows.Next() {
		one := Reacted{}
		if err := rows.Scan(&one.Conversation, &one.TS, &one.At); err != nil {
			return nil, err
		}
		places = append(places, one)
	}
	return places, rows.Err()
}
