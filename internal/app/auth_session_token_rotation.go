package app

import (
	"encoding/json"
	"errors"
	"math"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/golang-jwt/jwt/v5"
)

// A sign-in's token changes as the app uses it, out of sight, so that a token
// that got out — from a backup, a log, an old copy of the app's store — stops
// working once the device has moved past it. A session keeps the generation
// of token its device last showed it holds and the newest generation handed
// out; each token names its own (a token made before generations names
// none: 0). The renewal due about once a day (auth_session_renewal.go)
// hands out a token one generation on, and the token the device holds keeps
// working until the device uses the new one: a device cut off before that
// answer came — offline, or the app closed — goes on with the one it has and
// is handed the new one again, never signed out. The first request with the
// new token moves the session on. The token before it is still taken for a
// short while and a few requests (two tabs or windows of the device using it
// at once, requests already on their way), each such request answered with
// the current token, and refused after. A token of a later generation than
// the session holds, as when the server's data came back from a backup, is
// taken, and the session moves to it. Rotation adds no end of its own: a
// sign-in still lasts as long as it did, a device that joined with a code
// until it is cut off.

const (
	// authSessionTokenGenerationClaim names a session token's generation.
	authSessionTokenGenerationClaim = "tokenGeneration"
	// authSessionPreviousTokenWindow and authSessionPreviousTokenUses are how
	// long, and for how many requests, the token before the one a device
	// moved to is still taken: what two tabs or windows send in the moment
	// one of them takes the new token, and requests already on their way.
	authSessionPreviousTokenWindow = time.Minute
	authSessionPreviousTokenUses   = 20
	// authSessionTokenHandBackAfter is how long after a token was handed out
	// a request still on the one before is handed it again: requests sent
	// along with the one that brought it are answered within it, and the
	// device takes the token that one brought; past it, the device never got
	// it (its answer was lost, or it went offline or closed).
	authSessionTokenHandBackAfter = time.Minute
	// authSessionAnyTokenGeneration is a generation every token is taken at,
	// for a sign-in read by its session rather than its token.
	authSessionAnyTokenGeneration = int64(math.MaxInt32)
)

// authSessionTokenState is where a sign-in's token stands: the generation
// the request's token names and the session's token columns.
type authSessionTokenState struct {
	// Held is the generation of the token the request came with.
	Held int64 `db:"-"`
	// Unnamed says that token names no server, as those from before marks
	// (server_mark.go): the next request that takes a new one gets it named.
	Unnamed bool `db:"-"`
	// Generation is the one the device last showed it holds.
	Generation int64 `db:"token_generation"`
	// Issued is the newest handed out: Generation, or one more while the
	// device hasn't used it yet.
	Issued int64 `db:"token_issued_generation"`
	// PreviousUntil and PreviousUses bound the token before Generation.
	PreviousUntil int64 `db:"token_previous_until"`
	PreviousUses  int64 `db:"token_previous_uses"`
	// RenewedAt is when the sign-in was last renewed (or made), and
	// ExpiresAt when it ends.
	RenewedAt int64 `db:"renewed_at"`
	ExpiresAt int64 `db:"expires_at"`
	// Method is how the sign-in was made (account_link_sign_in.go).
	Method string `db:"sign_in_method"`
	// MadeBy is the agent's connection the sign-in is answered for by, ""
	// for a person's own (outside_made_ways.go).
	MadeBy string `db:"-"`
	// RequestID names what made it: the sign-in it comes from, for one on its
	// way from the server's earlier address (address_handoff_arrives.go).
	RequestID string `db:"request_id"`
}

// taken says whether the request's token still signs in at now.
func (state authSessionTokenState) taken(now int64) bool {
	if state.Held >= state.Generation {
		return true
	}
	return state.Held == state.Generation-1 && now < state.PreviousUntil && state.PreviousUses < authSessionPreviousTokenUses
}

// previous says whether the request came with the token before the one the
// device moved to.
func (state authSessionTokenState) previous() bool {
	return state.Held < state.Generation
}

// authSessionTokenColumnsSQL reads a session row's token state.
const authSessionTokenColumnsSQL = `[[session]].[[token_generation]], [[session]].[[token_issued_generation]],
	[[session]].[[token_previous_until]], [[session]].[[token_previous_uses]],
	COALESCE([[session]].[[rotated_at]], [[session]].[[created_at]]) AS [[renewed_at]], [[session]].[[expires_at]],
	[[session]].[[sign_in_method]], [[session]].[[request_id]]`

// tokenGenerationOf is the generation a session token's claims name, 0 for
// none.
func tokenGenerationOf(claims jwt.MapClaims) int64 {
	switch value := claims[authSessionTokenGenerationClaim].(type) {
	case float64:
		if value >= 0 && value <= float64(authSessionAnyTokenGeneration) {
			return int64(value)
		}
	case json.Number:
		if generation, err := value.Int64(); err == nil && generation >= 0 && generation <= authSessionAnyTokenGeneration {
			return generation
		}
	}
	return 0
}

// admittedBrowserSession returns the session a browser token names, with
// where its token stands, while that session is still open and the token is
// one it takes (activeBrowserSessionID).
func admittedBrowserSession(app core.App, token string, ownerID string) (string, authSessionTokenState, error) {
	claims, err := security.ParseUnverifiedJWT(token)
	if err != nil {
		return "", authSessionTokenState{}, errAuthSessionInvalid
	}
	sessionID, _ := claims[authSessionClaim].(string)
	state, err := openAuthSessionState(app, sessionID, ownerID)
	if err != nil {
		return "", authSessionTokenState{}, err
	}
	state.Held = tokenGenerationOf(claims)
	named, _ := claims[serverMarkClaim].(string)
	mark := currentServerMark(app)
	state.Unnamed = mark != "" && named != mark
	if !state.taken(time.Now().UTC().UnixMilli()) {
		return "", authSessionTokenState{}, errAuthSessionInvalid
	}
	return sessionID, state, nil
}

// countPreviousSessionToken counts a request that came with the token before
// the one the device moved to. A count that can't be written leaves it as it
// was: the short while still bounds it.
func countPreviousSessionToken(app core.App, sessionID string, state authSessionTokenState) {
	if !state.previous() {
		return
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_auth_sessions}}
		SET [[token_previous_uses]] = [[token_previous_uses]] + 1
		WHERE [[id]] = {:id} AND [[token_generation]] = {:generation}
	`).Bind(dbx.Params{"id": sessionID, "generation": state.Generation}).Execute(); err != nil {
		app.Logger().Warn("leafen session token use not counted", "error", err)
	}
}

// moveSessionToToken moves a session to the token generation a request
// showed it holds, newer than the one it had; the one before stays taken for
// its short while. Requests racing to move it move it once.
func moveSessionToToken(app core.App, sessionID string, held int64, now int64) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_auth_sessions}}
		SET [[token_generation]] = {:held}, [[token_issued_generation]] = MAX([[token_issued_generation]], {:held}),
			[[token_previous_until]] = {:until}, [[token_previous_uses]] = 0, [[updated_at]] = {:now}
		WHERE [[id]] = {:id} AND [[token_generation]] < {:held}
	`).Bind(dbx.Params{
		"id": sessionID, "held": held, "now": now, "until": now + authSessionPreviousTokenWindow.Milliseconds(),
	}).Execute()
	return err
}

// ensureNativeAuthSessionTokenGenerationSchema gives every sign-in its token
// generation, at 0 — the generation of the tokens made before — so each
// device signed in before goes on with the token it holds.
func ensureNativeAuthSessionTokenGenerationSchema(app core.App) error {
	for _, column := range []string{"token_generation", "token_issued_generation", "token_previous_until", "token_previous_uses"} {
		if _, err := app.DB().NewQuery(`ALTER TABLE {{` + authSessionsTable + `}}
			ADD COLUMN [[` + column + `]] INTEGER NOT NULL DEFAULT 0`).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAuthSessionTokenGenerationSchema(app)
}

func validateNativeAuthSessionTokenGenerationSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('` + authSessionsTable + `')
		WHERE [[name]] IN ('token_generation', 'token_issued_generation', 'token_previous_until', 'token_previous_uses')
			AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 4 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
