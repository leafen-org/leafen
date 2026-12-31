package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A browser stays signed in while it is used: a sign-in lasts thirty days
// without use, and a request on a sign-in renewed more than a day ago
// extends it by another thirty days and hands the browser a token, one
// generation on, that lasts as long. Only a request that says it takes the
// new token renews (the app's own requests), so no renewal is lost on a path
// that can't keep it, and none to the forms' own place, whose moment the
// renewal would keep (validateBrowserSession). The token the request carried
// keeps working until the device uses the new one, and a short while after
// (auth_session_token_rotation.go); a revoked or expired sign-in is never
// renewed. A managed user's sign-in is never renewed past its organization's
// session duration (deadline_at). A device that joined with a code
// (account_device_codes.go) keeps its end, until it is cut off.

const (
	// authSessionIdleLifetime is how long a sign-in lasts without use.
	authSessionIdleLifetime = 30 * 24 * time.Hour
	// authSessionRenewInterval is how often a sign-in in use is renewed.
	authSessionRenewInterval = 24 * time.Hour
	// authSessionTokenHeader carries a renewed sign-in's token.
	authSessionTokenHeader = "X-Leafen-Session-Token"
	// authSessionRenewHeader is set ("1") on a request that takes a renewed token.
	authSessionRenewHeader = "X-Leafen-Session-Renew"
)

// renewBrowserSession settles the token a request came on and extends the
// open session when it was last renewed (or made) more than a renewal
// interval ago. A request with a newer token than the session holds moves it
// to that token, and one with the token before is counted and, when it takes
// a new token, handed the current one (auth_session_token_rotation.go). The
// renewal hands out a token one generation on, set on the response; a token
// handed out and not yet used is handed again once past its short while.
// Requests racing to renew it renew it once. Whether it is due comes from
// the read that admitted the request: the renewal writes, and a write waits
// for the one write connection, so every request of the app waited behind
// the changes under way though it renews at most once a day (2026-11-14, NAS
// condition: an API write burst held each read of a page opening 1–3 s).
func renewBrowserSession(event *core.RequestEvent, sessionID string, token authSessionTokenState) error {
	now := time.Now().UTC()
	nowMillis := now.UnixMilli()
	takesToken := event.Request.Header.Get(authSessionRenewHeader) == "1"
	switch {
	case token.previous():
		countPreviousSessionToken(event.App, sessionID, token)
		if !takesToken {
			return nil
		}
		return handBackSessionToken(event, sessionID, token.Generation, token.ExpiresAt, now)
	case token.Held > token.Generation:
		if err := moveSessionToToken(event.App, sessionID, token.Held, nowMillis); err != nil {
			return err
		}
		token.Generation, token.Issued = token.Held, max(token.Issued, token.Held)
	}
	if !takesToken {
		return nil
	}
	if token.Issued > token.Generation {
		if token.RenewedAt > now.Add(-authSessionTokenHandBackAfter).UnixMilli() {
			return nil
		}
		return handBackSessionToken(event, sessionID, token.Issued, token.ExpiresAt, now)
	}
	due := now.Add(-authSessionRenewInterval).UnixMilli()
	// A token that names no server is given one that does at once, whenever
	// the sign-in was renewed (server_mark.go): once for each device.
	if token.Unnamed {
		due = nowMillis
	}
	if token.RenewedAt > due {
		return nil
	}
	params := dbx.Params{
		"id": sessionID, "ownerId": event.Auth.Id, "now": nowMillis,
		"expiresAt": now.Add(authSessionIdleLifetime).UnixMilli(),
		"due":       due,
		"device":    authSessionMethodDevice,
		"held":      token.Generation, "next": token.Generation + 1,
	}
	result, err := event.App.DB().NewQuery(`
		UPDATE {{leafen_auth_sessions}}
		SET [[expires_at]] = CASE WHEN [[sign_in_method]] = {:device} THEN [[expires_at]]
				WHEN [[deadline_at]] > 0 AND [[deadline_at]] < {:expiresAt}
				THEN [[deadline_at]] ELSE {:expiresAt} END,
			[[rotated_at]] = {:now}, [[updated_at]] = {:now}, [[token_issued_generation]] = {:next}
		WHERE [[id]] = {:id} AND [[owner_id]] = {:ownerId}
			AND [[revoked_at]] = 0 AND [[expires_at]] > {:now}
			AND COALESCE([[rotated_at]], [[created_at]]) <= {:due}
			AND [[token_generation]] = {:held} AND [[token_issued_generation]] = {:held}
	`).Bind(params).Execute()
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return err
	}
	// The token lasts as long as the sign-in now does.
	var expiresAt int64
	if err := event.App.DB().NewQuery(`SELECT [[expires_at]] FROM {{leafen_auth_sessions}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": sessionID}).Row(&expiresAt); err != nil {
		return err
	}
	return handBackSessionToken(event, sessionID, token.Generation+1, expiresAt, now)
}

// handBackSessionToken sets a token of the sign-in at generation on the
// response, lasting as long as the sign-in does.
func handBackSessionToken(event *core.RequestEvent, sessionID string, generation, expiresAt int64, now time.Time) error {
	token, err := newBrowserSessionToken(event.App, event.Auth, sessionID, generation, time.UnixMilli(expiresAt).Sub(now))
	if err != nil {
		return err
	}
	event.Response.Header().Set(authSessionTokenHeader, token)
	return nil
}
