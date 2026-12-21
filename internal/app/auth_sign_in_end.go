package app

import (
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A sign-out whose end never reached the server — the device offline, the
// server down, the page closed before its request went — leaves the sign-in
// open there till it runs out, while the device already forgot its token, so
// that the next person at a shared device can't sign in with it. To end it
// there once the server answers again, the device keeps what can end that
// sign-in and nothing else: the token's claims and the first half of its
// signature. Only this server, which holds the key, makes the signature again
// from the claims, and it ends the sign-in the claims name when the half
// matches. The other half, without which the token signs in nowhere, stays
// with the token the device forgot, and the first half tells nothing of it
// (web/src/lib/productSignOut.ts, shared-web/src/signInsEnding.ts).
// Tried as signing in is (request_limits.go); a half that doesn't match ends
// nothing and says only that.

const (
	signInEndPath = "/auth/sessions/end"
	// signInEndHalfBytes is how much of the signature ends a sign-in: half its 32 bytes.
	signInEndHalfBytes = 16
)

func registerSignInEndRoute(event *core.ServeEvent) {
	event.Router.POST(apiRoot+signInEndPath, endSignInByItsHalf).Bind(requestBodyLimit(signInEndMaxBodyBytes))
}

// endSignInByItsHalf ends the sign-in a token's claims and the first half of
// its signature name, as above; one ended before or run out has nothing left
// to end, and it answers the same.
func endSignInByItsHalf(event *core.RequestEvent) error {
	input := authSignInEndInput{}
	_ = event.BindBody(&input)
	event.Response.Header().Set("Cache-Control", "no-store")
	claims, half, found := cutLast(input.Proof, ".")
	given, err := base64.RawURLEncoding.DecodeString(half)
	if !found || err != nil || len(given) != signInEndHalfBytes {
		return signInEndRefused(event)
	}
	signature, token, err := signatureOfClaims(event.App, claims)
	if err != nil {
		return apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeAuthSessionUnavailable, "Couldn't check the login state.", err)
	}
	// Claims of no account here — gone, and every sign-in with it — end nothing, answered as a half that doesn't match.
	if token == "" || !hmac.Equal(signature[:signInEndHalfBytes], given) {
		return signInEndRefused(event)
	}
	named := struct {
		ID        string `json:"id"`
		Type      string `json:"type"`
		SessionID string `json:"sessionId"`
	}{}
	_, payload, _ := strings.Cut(claims, ".")
	decoded, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(decoded, &named) != nil || named.Type != core.TokenTypeAuth || !validAuthSessionID(named.SessionID) {
		return signInEndRefused(event)
	}
	ended, err := endSignIns(event.App, `[[id]] = {:id} AND [[owner_id]] = {:ownerId}`, dbx.Params{"id": named.SessionID, "ownerId": named.ID})
	if err != nil {
		if storageError, ok := authStorageAPIError(event, err, diagnosticOperation(event), "session-end-later"); ok {
			return storageError
		}
		return apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeAuthSessionRevokeFailed, "Couldn't end the login session.", err)
	}
	if ended > 0 {
		event.App.Logger().Info("leafen sign-in ended by the device that signed out of it", "user", named.ID, "ip", event.RealIP())
	}
	return event.NoContent(http.StatusNoContent)
}

func signInEndRefused(event *core.RequestEvent) error {
	return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "That ends no login here.")
}

// cutLast cuts a value around the last time a separator is in it.
func cutLast(value, separator string) (string, string, bool) {
	at := strings.LastIndex(value, separator)
	if at < 0 {
		return value, "", false
	}
	return value[:at], value[at+len(separator):], true
}
