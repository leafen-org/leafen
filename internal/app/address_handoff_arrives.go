package app

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A sign-in made at the server's new address for the one a browser had at the
// earlier (address_handoff.go) is on its way till the browser uses it: the
// answer that brings it may never come — the page was loaded again, another
// place opened, the tab closed, the network gone —, and with the earlier
// sign-in ended by then the browser had neither, and its person the login
// screen. So the earlier one goes on till the new one is first used, and ends
// then; one never used ends by itself soon after, and the earlier address
// hands its own over anew. The two are one device all along: it is counted and
// listed as the one it comes from.
//
// Till then the same browser may ask for it again (Claim): what it says it by
// is a secret it made itself and sent with the pass, kept there and in no
// address, so a pass someone finds in one is worth as little as any used one.
// Every asking gives the one sign-in, never a second.
//
// Such a sign-in names the one it comes from where one made by a request names
// that request (request_id), and what its browser said (request_hash).

const (
	signInArrivesPrefix = "address-handoff:"
	// signInArrivesWithin is how long a sign-in waits to be used first: past a
	// pass's own time, for a browser that got it and then lost its network.
	signInArrivesWithin = 10 * time.Minute
	// signInArrivedSQL is of the sign-ins that aren't on their way.
	signInArrivedSQL = `[[request_id]] NOT GLOB '` + signInArrivesPrefix + `*'`
)

// arrivingSignIn is a sign-in on its way, none without an ID.
type arrivingSignIn struct {
	ID         string `db:"id"`
	Claim      string `db:"request_hash"`
	Method     string `db:"sign_in_method"`
	DeadlineAt int64  `db:"deadline_at"`
	Issued     int64  `db:"token_issued_generation"`
}

// signInArrivingFrom is the one on its way from a sign-in at the earlier address.
func signInArrivingFrom(app core.App, ownerID, from string, now int64) (arrivingSignIn, error) {
	arriving := arrivingSignIn{}
	err := app.DB().NewQuery(`SELECT [[id]], [[request_hash]], [[sign_in_method]], [[deadline_at]], [[token_issued_generation]]
		FROM {{leafen_auth_sessions}} WHERE [[owner_id]] = {:owner} AND [[request_id]] = {:request}
			AND [[revoked_at]] = 0 AND [[expires_at]] > {:now}`).
		Bind(dbx.Params{"owner": ownerID, "request": signInArrivesPrefix + from, "now": now}).One(&arriving)
	if errors.Is(err, sql.ErrNoRows) {
		return arrivingSignIn{}, nil
	}
	return arriving, err
}

// askedBy says whether the browser with this secret is the one it was made for.
func (arriving arrivingSignIn) askedBy(claim string) bool {
	return claim != "" && arriving.ID != "" && arriving.Claim == mcpTokenHash(claim)
}

// session is the answer that brought it, given again.
func (arriving arrivingSignIn) session(app core.App, user *core.Record) (sessionResponse, error) {
	token, err := newBrowserSessionToken(app, user, arriving.ID, arriving.Issued, signInLasts(arriving.Method, arriving.DeadlineAt, time.Now()))
	if err != nil {
		return sessionResponse{}, err
	}
	return browserSessionResponse(user, arriving.ID, token), nil
}

// signInComesFrom makes the sign-in that is to take the place of one at the
// earlier address, and lets go of another on its way from there: asked with a
// pass of its own, it was given to a browser that has forgotten it.
func signInComesFrom(app core.App, user *core.Record, metadata browserSessionMetadata, method, secondFactor, from string, before arrivingSignIn, claim string) (sessionResponse, error) {
	request := signInArrivesPrefix + from
	if before.ID != "" {
		if _, err := endSignIns(app, `[[id]] = {:id}`, dbx.Params{"id": before.ID}); err != nil {
			return sessionResponse{}, err
		}
	}
	// One that ran out unused, or ended, still names where it came from.
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_auth_sessions}} SET [[request_id]] = '', [[request_hash]] = ''
		WHERE [[owner_id]] = {:owner} AND [[request_id]] = {:request}`).
		Bind(dbx.Params{"owner": user.Id, "request": request}).Execute(); err != nil {
		return sessionResponse{}, err
	}
	metadata.TakesPlaceOf, metadata.CameOf = from, from
	session, err := issueAuthenticatedBrowserSessionInTransaction(app, user, metadata, false, method, "", secondFactor)
	if err != nil {
		return sessionResponse{}, err
	}
	said := ""
	if claim != "" {
		said = mcpTokenHash(claim)
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_auth_sessions}}
		SET [[request_id]] = {:request}, [[request_hash]] = {:said}, [[expires_at]] = MIN([[expires_at]], {:until}) WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"request": request, "said": said, "id": session.SessionID, "until": time.Now().Add(signInArrivesWithin).UnixMilli()}).Execute()
	return session, err
}

// signInUsed has the sign-in a request came on stay where it was on its way,
// and refuses one that can't. Where that couldn't be written, the sign-in is
// open all the same, and the next request has it stay.
func signInUsed(event *core.RequestEvent, signInID string, token *authSessionTokenState) error {
	from, arrives := strings.CutPrefix(token.RequestID, signInArrivesPrefix)
	if !arrives {
		return nil
	}
	expiresAt, err := signInArrives(event.App, event.Auth.Id, signInID, from)
	if err == nil {
		token.ExpiresAt = expiresAt
	} else if !errors.Is(err, errAuthSessionInvalid) {
		event.App.Logger().Warn("leafen login brought over is still on its way", "error", err)
		return nil
	}
	return err
}

// signInArrives has a sign-in on its way stay, as its browser uses it: it
// lasts as any does from here on, and the one it came from ends. Where that
// one ended meanwhile — its person logged out, or was logged out — this one
// ends too. It answers when the sign-in ends.
func signInArrives(app core.App, ownerID, signInID, from string) (int64, error) {
	var expiresAt int64
	err := app.RunInTransaction(func(txApp core.App) error {
		now := time.Now().UTC()
		arriving, err := signInArrivingFrom(txApp, ownerID, from, now.UnixMilli())
		if err != nil {
			return err
		}
		if arriving.ID != signInID {
			// Another request of its browser's had it stay, or it ended.
			err := txApp.DB().NewQuery(`SELECT [[expires_at]] FROM {{leafen_auth_sessions}}
				WHERE [[id]] = {:id} AND [[owner_id]] = {:owner} AND [[revoked_at]] = 0 AND [[expires_at]] > {:now}`).
				Bind(dbx.Params{"id": signInID, "owner": ownerID, "now": now.UnixMilli()}).Row(&expiresAt)
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		if ended, err := signInGoesOnIn(txApp, ownerID, from, signInID); err != nil {
			return err
		} else if !ended {
			_, err := endSignIns(txApp, `[[id]] = {:id}`, dbx.Params{"id": signInID})
			return err
		}
		expiresAt = now.Add(signInLasts(arriving.Method, arriving.DeadlineAt, now)).UnixMilli()
		_, err = txApp.DB().NewQuery(`UPDATE {{leafen_auth_sessions}}
			SET [[request_id]] = '', [[request_hash]] = '', [[expires_at]] = {:expires}, [[updated_at]] = {:now} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": signInID, "expires": expiresAt, "now": now.UnixMilli()}).Execute()
		return err
	})
	if err == nil && expiresAt == 0 {
		return 0, errAuthSessionInvalid
	}
	return expiresAt, err
}

// signInGoesOnIn ends a device's sign-in at the earlier address as it goes on
// in another, which the list keys it gave go on with; whether it was open.
func signInGoesOnIn(app core.App, ownerID, from, signInID string) (bool, error) {
	ended, err := endSignInsAnd(app, `[[id]] = {:id} AND [[owner_id]] = {:owner}`, dbx.Params{"id": from, "owner": ownerID}, from, "")
	if err != nil || ended != 1 {
		return false, err
	}
	return true, switcherKeysGoOnIn(app, ownerID, from, signInID)
}
