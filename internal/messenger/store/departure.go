package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Keeping is what in the messenger keeps a person's account from being
// deleted yet.
type Keeping struct {
	// LegalHold: a legal hold in force names them.
	LegalHold bool
	// PrimaryOwner: they are an organization's or a workspace's primary
	// owner, which someone else takes over first.
	PrimaryOwner bool
}

// Keeping reads what keeps an account from being deleted: nothing for an
// account the messenger has never seen.
func (store *Store) Keeping(ctx context.Context, accountID string, now time.Time) (Keeping, error) {
	keeping := Keeping{}
	err := store.db.QueryRowContext(ctx, `SELECT
		EXISTS (SELECT 1 FROM legal_hold_custodians AS c JOIN legal_holds AS h ON h.id = c.hold
			WHERE c.user = u.pk AND h.released_at IS NULL AND (h.ends_at IS NULL OR h.ends_at > ?2)),
		EXISTS (SELECT 1 FROM org_members WHERE user = u.pk AND role = 'primary_owner' AND deactivated_at IS NULL)
			OR EXISTS (SELECT 1 FROM workspace_members WHERE user = u.pk AND role = 'primary_owner' AND left_at IS NULL)
		FROM users AS u WHERE u.account_id = ?1`, accountID, now.Unix()).Scan(&keeping.LegalHold, &keeping.PrimaryOwner)
	if errors.Is(err, sql.ErrNoRows) {
		return Keeping{}, nil
	}
	return keeping, err
}

// Departing says whether the messenger has a user for an account, and
// whether its tombstone keeps a photo already.
func (store *Store) Departing(ctx context.Context, accountID string) (known, photo bool, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT tomb_photo_key IS NOT NULL FROM users WHERE account_id = ?`, accountID).
		Scan(&photo)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return err == nil, photo, err
}

// Depart keeps what a deleted account leaves in the messenger: its user,
// with the name and photo it showed, reads as deactivated from then on, and
// everything the person wrote, reacted and shared stays theirs. What only
// they had goes: their profile, drafts, saved items, reminders, settings,
// subscriptions, notices, sidebar and tokens, and messages they scheduled
// that were not sent yet. Their memberships end. Running it again gives the
// same result; a photo already kept stays (photoKey "" keeps it).
func (store *Store) Depart(ctx context.Context, accountID, name, photoKey string, at time.Time) error {
	return store.Write(ctx, func(w *Writer) error {
		var user int64
		if err := w.row(`SELECT pk FROM users WHERE account_id = ?`, accountID).Scan(&user); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		var photo any
		if photoKey != "" {
			photo = photoKey
		}
		when := at.Unix()
		if _, err := w.exec(`UPDATE users SET tomb_name = ?, tomb_photo_key = ifnull(tomb_photo_key, ?),
			deactivated_at = ifnull(deactivated_at, ?) WHERE pk = ?`, name, photo, when, user); err != nil {
			return err
		}
		for _, change := range []string{
			`UPDATE org_members SET deactivated_at = ?2 WHERE user = ?1 AND deactivated_at IS NULL`,
			`UPDATE workspace_members SET left_at = ?2 WHERE user = ?1 AND left_at IS NULL`,
			`UPDATE scheduled_messages SET deleted_at = ?2 WHERE user = ?1 AND sent_ts IS NULL AND deleted_at IS NULL`,
			`UPDATE drafts SET deleted_at = ?2, text = '', blocks = NULL, files = '[]' WHERE user = ?1 AND deleted_at IS NULL`,
			`UPDATE reminders SET deleted_at = ?2 WHERE user = ?1 AND deleted_at IS NULL`,
			`UPDATE tokens SET revoked_at = ?2 WHERE user = ?1 AND revoked_at IS NULL`,
		} {
			if _, err := w.exec(change, user, when); err != nil {
				return err
			}
		}
		for _, gone := range []string{
			`DELETE FROM profiles WHERE user = ?1`,
			`DELETE FROM profile_values WHERE user = ?1`,
			`DELETE FROM user_prefs WHERE user = ?1`,
			`DELETE FROM dnd WHERE user = ?1`,
			`DELETE FROM scheduled_statuses WHERE user = ?1`,
			`DELETE FROM saved_items WHERE user = ?1`,
			`DELETE FROM todos WHERE user = ?1`,
			`DELETE FROM thread_subscriptions WHERE user = ?1`,
			`DELETE FROM activity WHERE user = ?1`,
			`DELETE FROM keyword_alerts WHERE user = ?1`,
			`DELETE FROM sidebar_sections WHERE user = ?1`,
			`DELETE FROM usergroup_users WHERE user = ?1`,
			`DELETE FROM idp_group_people WHERE account = (SELECT account_id FROM users WHERE pk = ?1)`,
			`DELETE FROM idp_group_placed WHERE account = (SELECT account_id FROM users WHERE pk = ?1)`,
			`DELETE FROM app_external_auths WHERE user = ?1`,
			`DELETE FROM app_user_connections WHERE user = ?1`,
			`DELETE FROM file_uploads WHERE user = ?1`,
			`DELETE FROM file_access WHERE user = ?1`,
			`DELETE FROM file_views WHERE user = ?1`,
		} {
			if _, err := w.exec(gone, user); err != nil {
				return err
			}
		}
		return nil
	})
}

// Holds says whether the messenger's records point to bytes in its area of
// the server's large-file folder: a file's own, its preview or thumbnail, a
// person's photo or name recording, a workspace's icon, a custom emoji, a
// deleted person's kept photo, an export, an import, an upload, or an app's
// picture (heldPlaces).
func (store *Store) Holds(ctx context.Context, key string) (bool, error) {
	var holds bool
	err := store.db.QueryRowContext(ctx, holdsQuery, key).Scan(&holds)
	return holds, err
}

// holdsQuery asks whether any of heldPlaces has the key, its one argument.
var holdsQuery = func() string {
	asks := make([]string, 0, len(heldPlaces))
	for _, place := range heldPlaces {
		asks = append(asks, "EXISTS (SELECT 1 FROM "+place[0]+" WHERE "+place[1]+" = ?1)")
	}
	return "SELECT " + strings.Join(asks, "\n\tOR ")
}()
