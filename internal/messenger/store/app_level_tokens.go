package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// An app's app-level tokens, as Slack's Basic Information lists them: each
// with the name it was given, the scopes it was given, who made it and
// when. A token of an app that rotates its app-level tokens is a family: its
// access tokens, each expiring, and the refresh token for the next, all
// kept under the hash of the first (family), so the family is listed once
// and revoked as one. What made a token is kept in its user column, which
// an app-level token has no other use for.

// stepAppLevelTokenNames keeps the name and family of an app's app-level
// tokens, and whether an app's missed events are tried again for a day.
const stepAppLevelTokenNames = `
ALTER TABLE tokens ADD COLUMN name TEXT;
ALTER TABLE tokens ADD COLUMN family TEXT;
ALTER TABLE apps ADD COLUMN delayed_events INTEGER NOT NULL DEFAULT 0;
CREATE INDEX tokens_app ON tokens(app, kind) WHERE app IS NOT NULL;
`

// MostAppLevelTokens is how many app-level tokens an app may hold at once,
// as Slack's.
const MostAppLevelTokens = 10

// AppLevelToken is one of an app's app-level tokens as its settings list it.
type AppLevelToken struct {
	// ID is the first sixteen letters of what is kept of its family's first
	// token: enough to name it, nothing to call with.
	ID        string
	Name      string
	Scopes    []string
	MadeBy    int64
	CreatedAt int64
	// Rotating says it is a family of expiring tokens.
	Rotating bool
}

// appLevelLive are an app's app-level tokens and refresh tokens that stand.
const appLevelLive = `app = ?1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?2)
	AND (kind = 'app' OR kind = 'refresh' AND (scopes = '@app' OR scopes LIKE '@app,%'))`

// AppLevelTokens are an app's app-level tokens that stand, the oldest first.
func (store *Store) AppLevelTokens(ctx context.Context, app string, now time.Time) ([]AppLevelToken, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT substr(ifnull(family, hash), 1, 16), max(ifnull(name, '')),
		max(iif(kind = 'app', scopes, '')), max(iif(kind = 'refresh', scopes, '')), max(ifnull(user, 0)), min(created_at), max(family IS NOT NULL)
		FROM tokens WHERE `+appLevelLive+` GROUP BY ifnull(family, hash) ORDER BY min(created_at), min(rowid)`, app, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AppLevelToken{}
	for rows.Next() {
		one, given, refreshing := AppLevelToken{}, "", ""
		if err := rows.Scan(&one.ID, &one.Name, &given, &refreshing, &one.MadeBy, &one.CreatedAt, &one.Rotating); err != nil {
			return nil, err
		}
		if given == "" {
			given = strings.TrimPrefix(strings.TrimPrefix(refreshing, "@app"), ",")
		}
		one.Scopes = scopes(given)
		list = append(list, one)
	}
	return list, rows.Err()
}

// AppLevelToken is what a token of an app's own was given: whether it was
// named (one made before tokens had names was not), its name, and its
// family (its own hash for a long-lived one).
func (store *Store) AppLevelToken(ctx context.Context, token string) (named bool, name, family string, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT name IS NOT NULL, ifnull(name, ''), ifnull(family, hash) FROM tokens WHERE hash = ? AND kind IN ('app', 'refresh')`,
		HashToken(token)).Scan(&named, &name, &family)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", "", ErrNotFound
	}
	return named, name, family, err
}

// AddAppLevelToken keeps an app-level token made by someone: long-lived, or
// one of a family (family the hash of its first, expires when it does).
func (w *Writer) AddAppLevelToken(token, app, name string, scopes []string, maker int64, family string, expires int64, at time.Time) error {
	var who any
	if maker != 0 {
		who = maker
	}
	_, err := w.exec(`INSERT INTO tokens (hash, kind, app, user, scopes, created_at, expires_at, name, family) VALUES (?, 'app', ?, ?, ?, ?, nullif(?, 0), ?, nullif(?, ''))`,
		HashToken(token), app, who, strings.Join(scopes, ","), at.Unix(), expires, name, family)
	return err
}

// AddAppLevelRefresh keeps the refresh token for a family's next access
// token; its first use lets go the long-lived token it came of (rotatedFrom).
func (w *Writer) AddAppLevelRefresh(token, app, name string, scopes []string, maker int64, family, rotatedFrom string, at time.Time) error {
	var who any
	if maker != 0 {
		who = maker
	}
	_, err := w.exec(`INSERT INTO tokens (hash, kind, app, user, scopes, created_at, rotated_from, name, family) VALUES (?, 'refresh', ?, ?, ?, ?, nullif(?, ''), ?, ?)`,
		HashToken(token), app, who, strings.Join(append([]string{"@app"}, scopes...), ","), at.Unix(), rotatedFrom, name, family)
	return err
}

// RevokeAppLevelToken ends one of an app's app-level tokens by its ID, its
// whole family with it; whether there was one.
func (w *Writer) RevokeAppLevelToken(app, id string, at time.Time) (bool, error) {
	if len(id) != 16 {
		return false, nil
	}
	result, err := w.exec(`UPDATE tokens SET revoked_at = ?3 WHERE app = ?1 AND revoked_at IS NULL
		AND (kind = 'app' OR kind = 'refresh' AND (scopes = '@app' OR scopes LIKE '@app,%'))
		AND (substr(hash, 1, 16) = ?2 AND family IS NULL OR substr(family, 1, 16) = ?2)`, app, id, at.Unix())
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed > 0, err
}

// AuthedUsers counts the people who have let an app in: who installed it
// where it is installed, and who gave it a token to act for them.
func (store *Store) AuthedUsers(ctx context.Context, app string) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM (
		SELECT installed_by FROM app_installations WHERE app = ?1 AND uninstalled_at IS NULL AND installed_by IS NOT NULL
		UNION SELECT user FROM tokens WHERE app = ?1 AND kind = 'user' AND revoked_at IS NULL AND user IS NOT NULL)`, app).Scan(&count)
	return count, err
}

// RevokeAppOAuthTokens ends every OAuth token of an app's installations —
// its bots', the people's it acts for, and their refresh tokens — as
// Slack's Revoke All OAuth Tokens; the installations whose tokens went.
func (w *Writer) RevokeAppOAuthTokens(app string, at time.Time) ([]string, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT DISTINCT installation FROM tokens WHERE app = ? AND installation IS NOT NULL AND kind IN ('bot', 'user', 'refresh')
		AND function_run IS NULL AND revoked_at IS NULL ORDER BY installation`, app)
	if err != nil {
		return nil, err
	}
	places := []string{}
	for rows.Next() {
		one := ""
		if err := rows.Scan(&one); err != nil {
			rows.Close()
			return nil, err
		}
		places = append(places, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	_, err = w.exec(`UPDATE tokens SET revoked_at = ? WHERE app = ? AND installation IS NOT NULL AND kind IN ('bot', 'user', 'refresh')
		AND function_run IS NULL AND revoked_at IS NULL`, at.Unix(), app)
	return places, err
}

// DelayedEvents says whether an app's missed events are tried again
// hourly for a day after its first tries, as Slack's Delayed Events.
func (store *Store) DelayedEvents(ctx context.Context, app string) (bool, error) {
	on := false
	err := store.db.QueryRowContext(ctx, `SELECT delayed_events FROM apps WHERE id = ?`, app).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return on, err
}

// SetDelayedEvents turns an app's Delayed Events on or off.
func (w *Writer) SetDelayedEvents(app string, on bool) error {
	_, err := w.exec(`UPDATE apps SET delayed_events = ? WHERE id = ?`, on, app)
	return err
}
