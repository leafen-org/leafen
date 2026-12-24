package app

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// When a sign-in's person last proved it is them (proved_at of a session):
// what a 2-step code is weighed against where it is to prove the person
// again (twoStepStandingOf), and what a place that asks nothing for a while
// after a login counts from (account.Session's Proved).
//
// A password, a passkey, a provider's or a company's login, an address
// confirmed by its mail prove the person as the sign-in is made, and so does
// making the account. A sign-in carried on from another proves nothing: an
// app registered from a browser, a device that joined with a signed-in
// device's code, a browser come over to the server's new address. Whoever
// sits down at an open screen makes one, so it keeps the time of the one it
// came from. One nobody proved anything for has none (0): a code an
// administrator or the command line gave, an agent's approval, a restored
// server's first window, the earlier desktop app's own.
//
// A sign-in made before the server kept this has none written (NULL). One by
// a password or a provider was its person's proof as it was made. Of a
// device's it isn't known: it isn't a login just made; a 2-step code
// confirms its person where the code was on before the device itself signed
// in, as it did, but gives the account no new way in; and what is carried on
// from it has none.

// signInProof is when a sign-in's person last proved it is them.
type signInProof struct {
	// At is that time, 0 for none.
	At int64
	// UnknownBefore, when not 0, says At isn't known, only that it was no
	// later than this: when a device's sign-in from before it was kept was made.
	UnknownBefore int64
}

// carriedSignInMethods are the ways of signing in that prove no one.
var carriedSignInMethods = []string{"", authSessionMethodDevice, authSessionMethodAccountLink}

func signInProofFrom(provedAt sql.NullInt64, method string, createdAt int64) signInProof {
	switch {
	case provedAt.Valid:
		return signInProof{At: provedAt.Int64}
	case slices.Contains(carriedSignInMethods, method):
		return signInProof{UnknownBefore: createdAt}
	}
	return signInProof{At: createdAt}
}

// newSignInProved is what a new sign-in keeps: now for one that proves its
// person, else what it is carried on from (browserSessionMetadata.ProvedAt).
func newSignInProved(method string, metadata browserSessionMetadata, now int64) int64 {
	if slices.Contains(carriedSignInMethods, method) {
		return metadata.ProvedAt
	}
	return now
}

// signInProofOf is the proof of one of an account's sign-ins; none for one
// that isn't there, or no sign-in at all, as a key's call.
func signInProofOf(app core.App, userID, sessionID string) (signInProof, error) {
	row := storedAuthSession{}
	err := app.DB().NewQuery(`SELECT [[proved_at]], [[sign_in_method]], [[created_at]] FROM {{leafen_auth_sessions}}
		WHERE [[id]] = {:id} AND [[owner_id]] = {:owner}`).Bind(dbx.Params{"id": sessionID, "owner": userID}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return signInProof{}, nil
	}
	if err != nil {
		return signInProof{}, err
	}
	return signInProofFrom(row.ProvedAt, row.SignInMethod, row.CreatedAt), nil
}

// twoStepStanding is what an account's 2-step code proves from one of its
// sign-ins. Turning 2-step verification on asks nothing, so whoever sat down
// at an open screen could turn it on with an authenticator of their own.
type twoStepStanding struct {
	// Stands says it was on before the person last proved it is them there:
	// its code proves them, even where the account is given a way in.
	Stands bool
	// Confirms says its code confirms them to a service: it stands, or it
	// was on before a sign-in whose proof isn't known was made.
	Confirms bool
}

func twoStepStandingOf(app core.App, userID, sessionID string) (twoStepStanding, error) {
	factor, enabled, err := verifiedTOTPMFAFactor(app, userID)
	if err != nil || !enabled {
		return twoStepStanding{}, err
	}
	proof, err := signInProofOf(app, userID, sessionID)
	if err != nil {
		return twoStepStanding{}, err
	}
	stands := factor.VerifiedAt < proof.At
	return twoStepStanding{Stands: stands, Confirms: stands || factor.VerifiedAt < proof.UnknownBefore}, nil
}

// accountProvesNothingHere says whether an account has ways to prove itself,
// none of them to be had here (personCheckWays.nothingHere).
func accountProvesNothingHere(app core.App, userID string) (bool, error) {
	user, err := app.FindRecordById("users", userID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	ways, err := personCheckWaysOf(app, user)
	return ways.nothingHere(), err
}
