package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// View is something an app drew for one person: a window over the screen
// (modal), with those under it, or its home.
type View struct {
	ID, Installation string
	User             int64
	Root, Previous   string
	Kind             string
	View, Hash       string
	External         string
	CreatedAt        int64
	Closed           bool
}

const viewColumns = `id, ifnull(installation, ''), user, ifnull(root_view, ''), ifnull(previous_view, ''), kind, view, hash, ifnull(external_id, ''), created_at, closed_at IS NOT NULL`

func scanView(scan func(...any) error) (View, error) {
	one := View{}
	err := scan(&one.ID, &one.Installation, &one.User, &one.Root, &one.Previous, &one.Kind, &one.View, &one.Hash, &one.External, &one.CreatedAt, &one.Closed)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// ViewByID is a view by its ID.
func (store *Store) ViewByID(ctx context.Context, id string) (View, error) {
	return scanView(store.db.QueryRowContext(ctx, `SELECT `+viewColumns+` FROM views WHERE id = ?`, id).Scan)
}

// ViewByExternal is an installation's view by the ID its app gave it.
func (store *Store) ViewByExternal(ctx context.Context, installation, external string) (View, error) {
	return scanView(store.db.QueryRowContext(ctx, `SELECT `+viewColumns+` FROM views WHERE installation = ? AND external_id = ?`, installation, external).Scan)
}

// HomeView is what an app drew last on its home for someone.
func (store *Store) HomeView(ctx context.Context, installation string, user int64) (View, error) {
	return scanView(store.db.QueryRowContext(ctx, `SELECT `+viewColumns+` FROM views WHERE installation = ? AND user = ? AND kind = 'home' ORDER BY created_at DESC LIMIT 1`, installation, user).Scan)
}

// OpenViews are how many windows of a root stand over each other.
func (store *Store) OpenViews(ctx context.Context, root string) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM views WHERE root_view = ? AND closed_at IS NULL`, root).Scan(&count)
	return count, err
}

// SaveView keeps a view, new or drawn anew.
func (w *Writer) SaveView(one View) error {
	nothing := func(word string) any {
		if word == "" {
			return nil
		}
		return word
	}
	_, err := w.exec(`INSERT INTO views (id, installation, user, root_view, previous_view, kind, view, hash, external_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET view = excluded.view, hash = excluded.hash, external_id = excluded.external_id`,
		one.ID, one.Installation, one.User, nothing(one.Root), nothing(one.Previous), one.Kind, one.View, one.Hash, nothing(one.External), one.CreatedAt)
	return err
}

// CloseView closes a window — with those over it when whole, the whole of
// its root.
func (w *Writer) CloseView(id, root string, whole bool, at time.Time) error {
	_, err := w.exec(`UPDATE views SET closed_at = ?, external_id = NULL WHERE closed_at IS NULL AND (id = ? OR ?4 AND root_view = ?3)`, at.Unix(), id, root, whole)
	return err
}

// ForgetViews lets go of windows opened before a time, at most most of
// them.
func (w *Writer) ForgetViews(before time.Time, most int) (int, error) {
	result, err := w.exec(`DELETE FROM views WHERE id IN (SELECT id FROM views WHERE kind != 'home' AND created_at < ? LIMIT ?)`, before.Unix(), most)
	if err != nil {
		return 0, err
	}
	gone, _ := result.RowsAffected()
	return int(gone), nil
}
