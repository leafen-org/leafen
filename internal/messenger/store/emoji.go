package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Emoji is an emoji an organization's people added: a picture of its own,
// or another name of an emoji (AliasFor).
type Emoji struct {
	Name, ImageKey, AliasFor string
	// By is who added it, their ID.
	By        string
	CreatedAt int64
}

// Emojis are an organization's own emoji, by name.
func (store *Store) Emojis(ctx context.Context, org string) ([]Emoji, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT e.name, ifnull(e.image_key, ''), ifnull(e.alias_for, ''), ifnull(u.id, ''), e.created_at
		FROM emoji AS e LEFT JOIN users AS u ON u.pk = e.created_by WHERE e.org = ? ORDER BY e.name`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Emoji{}
	for rows.Next() {
		one := Emoji{}
		if err := rows.Scan(&one.Name, &one.ImageKey, &one.AliasFor, &one.By, &one.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// EmojiNamed is one of an organization's own emoji; ErrNotFound for none.
func (store *Store) EmojiNamed(ctx context.Context, org, name string) (Emoji, error) {
	one := Emoji{}
	err := store.db.QueryRowContext(ctx, `SELECT e.name, ifnull(e.image_key, ''), ifnull(e.alias_for, ''), ifnull(u.id, ''), e.created_at
		FROM emoji AS e LEFT JOIN users AS u ON u.pk = e.created_by WHERE e.org = ? AND e.name = ?`, org, name).Scan(&one.Name, &one.ImageKey, &one.AliasFor, &one.By, &one.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// AddEmoji gives an organization an emoji, its own picture or another name.
func (w *Writer) AddEmoji(org string, by int64, one Emoji, at time.Time) error {
	var image, alias any
	if one.AliasFor != "" {
		alias = one.AliasFor
	} else {
		image = one.ImageKey
	}
	_, err := w.exec(`INSERT INTO emoji (org, name, image_key, alias_for, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`, org, one.Name, image, alias, by, at.Unix())
	return err
}

// RemoveEmoji takes an emoji away, with the names that stood for it.
func (w *Writer) RemoveEmoji(org, name string) error {
	_, err := w.exec(`DELETE FROM emoji WHERE org = ?1 AND (name = ?2 OR alias_for = ?2)`, org, name)
	return err
}

// RenameEmoji gives an emoji another name, the names that stood for it
// following.
func (w *Writer) RenameEmoji(org, name, to string) error {
	if _, err := w.exec(`UPDATE emoji SET name = ?3 WHERE org = ?1 AND name = ?2`, org, name, to); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE emoji SET alias_for = ?3 WHERE org = ?1 AND alias_for = ?2`, org, name, to)
	return err
}

// EmojiPicture says whether a picture is one of the emoji's: their route
// serves only those.
func (store *Store) EmojiPicture(key string) bool {
	var found int
	return key != "" && store.db.QueryRow(`SELECT 1 FROM emoji WHERE image_key = ?`, key).Scan(&found) == nil
}
