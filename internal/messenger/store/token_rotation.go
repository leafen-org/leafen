package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Token rotation, as Slack's: an app that turns it on gets access tokens
// that expire in twelve hours and a refresh token (kind refresh) for each,
// used once for the next pair. A refresh token keeps which kind of token it
// gives (its scopes begin with "@bot", "@user" or "@app") and, when it came of
// exchanging a long-lived token, that token's hash (rotated_from), which its
// first use lets go.

// Refresh is what a refresh token gives: the kind of access token, its
// app, installation, person and scopes, and the long-lived token it
// replaces ("" for none).
type Refresh struct {
	Token Token
	Bot   bool
	// AppLevel says it refreshes an app's app-level token (app_level_tokens.go).
	AppLevel    bool
	RotatedFrom string
}

// AddRefreshToken keeps a refresh token for the kind of access token given.
func (w *Writer) AddRefreshToken(token string, of Token, bot bool, rotatedFrom string, at time.Time) error {
	marker := "@user"
	if bot {
		marker = "@bot"
	}
	var installation, user any
	if of.Installation != "" {
		installation = of.Installation
	}
	if of.User != 0 {
		user = of.User
	}
	_, err := w.exec(`INSERT INTO tokens (hash, kind, app, installation, user, scopes, created_at, rotated_from) VALUES (?, 'refresh', ?, ?, ?, ?, ?, nullif(?, ''))`,
		HashToken(token), of.App, installation, user, strings.Join(append([]string{marker}, of.Scopes...), ","), at.Unix(), rotatedFrom)
	return err
}

// RefreshByValue is a refresh token as it was given, ErrNotFound for none
// or one used or revoked.
func (store *Store) RefreshByValue(ctx context.Context, token string) (Refresh, error) {
	one, kept, from := Refresh{}, "", ""
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(app, ''), ifnull(installation, ''), ifnull(user, 0), scopes, ifnull(rotated_from, '') FROM tokens
		WHERE hash = ? AND kind = 'refresh' AND revoked_at IS NULL`, HashToken(token)).Scan(&one.Token.App, &one.Token.Installation, &one.Token.User, &kept, &from)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	if err != nil {
		return one, err
	}
	all := scopes(kept)
	if len(all) > 0 {
		one.Bot, one.AppLevel = all[0] == "@bot", all[0] == "@app"
		all = all[1:]
	}
	one.Token.Scopes, one.RotatedFrom = all, from
	return one, nil
}

// Exchanged says whether a long-lived token was exchanged already.
func (store *Store) Exchanged(ctx context.Context, token string) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT 1 FROM tokens WHERE rotated_from = ? LIMIT 1`, HashToken(token)).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// RevokeTokenHash ends a token by what is kept of it.
func (w *Writer) RevokeTokenHash(hash string, at time.Time) error {
	_, err := w.exec(`UPDATE tokens SET revoked_at = ? WHERE hash = ? AND revoked_at IS NULL`, at.Unix(), hash)
	return err
}
