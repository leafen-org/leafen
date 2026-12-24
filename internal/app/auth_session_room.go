package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An account is signed in on at most authSessionLimit devices. A sign-in past
// that ends its least recently used one only when its person said so
// (replaceOldestSession, which every way in that a person signs in through
// takes — a password, a passkey, a device code, an agent's number, a sign-in
// provider's or the company's SSO's completion code), and is refused with
// errAuthSessionCapacity otherwise, which the sign-in screen answers with that
// choice. The count is taken where the session opens
// (issueBrowserSessionWithReplayInTransaction) and, for an account with 2-step
// verification, before its code is asked for too (challengeTicketWithRoom):
// the choice belongs to the sign-in's first step, which can ask it again with
// the same password or completion code; the code's step can't, and an account
// that signs in only through its company's SSO would have no other way in.

// liveAuthSessionCount is how many of an account's sign-ins are open now, one
// on its way from the server's earlier address counted as the one it comes
// from.
func liveAuthSessionCount(app core.App, ownerID string, nowMillis int64) (int, error) {
	var live int
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_auth_sessions}}
		WHERE [[owner_id]] = {:ownerId} AND [[revoked_at]] = 0 AND [[expires_at]] > {:now} AND ` + signInArrivedSQL + `
	`).Bind(dbx.Params{"ownerId": ownerID, "now": nowMillis}).Row(&live)
	return live, err
}

// challengeTicketWithRoom is a 2-step challenge's ticket, once the account
// has room for the sign-in the challenge opens: at its limit, the sign-in is
// refused with errAuthSessionCapacity unless replaceOldest lets the session
// end its least recently used sign-in when it opens.
func challengeTicketWithRoom(app core.App, ownerID string, replaceOldest bool) (string, error) {
	if !replaceOldest {
		live, err := liveAuthSessionCount(app, ownerID, time.Now().UTC().UnixMilli())
		if err != nil {
			return "", err
		}
		if live >= authSessionLimit {
			return "", errAuthSessionCapacity
		}
	}
	return generateMFATicket()
}
