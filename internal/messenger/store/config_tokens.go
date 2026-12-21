package store

import (
	"strings"
	"time"
)

// A person's app configuration tokens are no app's: each is of a workspace,
// and of a set — "" for the one a person makes in the apps' page, which a
// new one ends, else one each time the Slack CLI logs in, so that neither
// ends the other: the token and the refresh token it is got anew with, or a
// service token alone.

// configScopes are what a configuration token of a set is kept as.
func configScopes(workspace, set string) string {
	scopes := "config,workspace:" + workspace
	if set != "" {
		scopes += "," + set
	}
	return scopes
}

// ConfigSet is the set a configuration token's scopes say it is of.
func ConfigSet(scopes []string) string {
	for _, scope := range scopes {
		if scope != "config" && !strings.HasPrefix(scope, "workspace:") {
			return scope
		}
	}
	return ""
}

// AddConfigToken keeps a person's app configuration token, or its refresh
// token, of a workspace and a set.
func (w *Writer) AddConfigToken(token, kind string, user int64, workspace, set string, expires int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO tokens (hash, kind, user, scopes, created_at, expires_at) VALUES (?, ?, ?, ?, ?, nullif(?, 0))`,
		HashToken(token), kind, user, configScopes(workspace, set), at.Unix(), expires)
	return err
}

// RevokeConfigTokens ends a person's configuration tokens of a workspace
// and a set.
func (w *Writer) RevokeConfigTokens(user int64, workspace, set string, at time.Time) error {
	_, err := w.exec(`UPDATE tokens SET revoked_at = ? WHERE user = ? AND app IS NULL AND kind IN ('config', 'refresh') AND scopes = ? AND revoked_at IS NULL`,
		at.Unix(), user, configScopes(workspace, set))
	return err
}
