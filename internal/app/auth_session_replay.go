package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/keptroom"
)

var (
	errAuthSessionRequestIDReused = errors.New(errorCodeAuthSessionRequestIDReused)
	errAuthSessionReplayRace      = errors.New("AUTH_SESSION_REPLAY_RACE")
)

type authSessionReplayIdentity struct {
	RequestID   string
	RequestHash string
}

type storedAuthSessionReplay struct {
	ID          string `db:"id"`
	RequestHash string `db:"request_hash"`
	ExpiresAt   int64  `db:"expires_at"`
	RevokedAt   int64  `db:"revoked_at"`
	// Issued is the newest token generation the sign-in handed out.
	Issued int64 `db:"token_issued_generation"`
}

// serverSignInRequests begin the request IDs the server writes itself on the
// sign-ins it makes, each read for what it says: a passkey's, answered once
// more (auth_passkey_login.go), and that of one on its way from the server's
// earlier address, which no list shows and no count takes
// (address_handoff_arrives.go).
var serverSignInRequests = []string{passkeyLoginRequests, signInArrivesPrefix}

// serverRequestIDProblem is why an ID a client gave can't name its sign-in
// where it begins as the server's own do, "" for any other. Whatever way in
// takes one from outside asks here.
func serverRequestIDProblem(requestID string) string {
	for _, own := range serverSignInRequests {
		if strings.HasPrefix(requestID, own) {
			return fmt.Sprintf("requestId begins with %s, as only the server's own do: give a new id of yours", own)
		}
	}
	return ""
}

func passwordLoginReplayIdentity(input loginInput) (authSessionReplayIdentity, bool) {
	requestID := strings.TrimSpace(input.RequestID)
	if requestID == "" || utf8.RuneCountInString(requestID) > maxAuthLoginRequestIDRunes || serverRequestIDProblem(requestID) != "" {
		return authSessionReplayIdentity{}, false
	}
	semantic := "password-login:v1:replace-oldest=" + strconv.FormatBool(input.ReplaceOldestSession)
	digest := sha256.Sum256([]byte(semantic))
	return authSessionReplayIdentity{
		RequestID: requestID, RequestHash: hex.EncodeToString(digest[:]),
	}, true
}

func issueAuthenticatedBrowserSessionWithReplayInTransaction(
	app core.App,
	user *core.Record,
	metadata browserSessionMetadata,
	replaceOldest bool,
	method string,
	providerID string,
	secondFactor string,
	replay authSessionReplayIdentity,
) (sessionResponse, error) {
	if err := authorizeAdministratorAccountSession(app, user.Id); err != nil {
		if errors.Is(err, errAdministratorAccountDisabled) {
			return sessionResponse{}, errAdministratorAccountDisabled
		}
		return sessionResponse{}, err
	}
	if err := authorizeEnterpriseSSOSignIn(app, user.Id, method, providerID); err != nil {
		return sessionResponse{}, err
	}
	if method == authSessionMethodDevice {
		if err := authorizeDeviceSignIn(app, user.Id); err != nil {
			return sessionResponse{}, err
		}
	}
	if method == samlAuthenticationMethodSAML || (method == samlAuthenticationMethodOAuth && providerID != "" && providerID != authProviderGoogle) {
		if err := companyLoggedIn(app, user.Id); err != nil {
			return sessionResponse{}, err
		}
	}
	return issueBrowserSessionWithReplayInTransaction(app, user, metadata, replaceOldest, replay,
		authSessionProof{Method: method, SecondFactor: secondFactor})
}

// authSessionProof is how a session signed in and the second factor it went
// through ("totp" for a 2-step or recovery code, "passkey", "provider" for
// its sign-in provider's assurance), if any.
type authSessionProof struct {
	Method       string
	SecondFactor string
}

func issueBrowserSessionWithReplayInTransaction(
	app core.App,
	user *core.Record,
	metadata browserSessionMetadata,
	replaceOldest bool,
	replay authSessionReplayIdentity,
	proof authSessionProof,
) (sessionResponse, error) {
	// Who is to make room on a full disk signs in first.
	defer keptroom.MakingRoom()()
	response := sessionResponse{}
	now := time.Now().UTC()
	nowMillis := now.UnixMilli()
	if replay.RequestID != "" {
		replayed, found, err := replayBrowserSession(app, user, replay, nowMillis)
		if err != nil || found {
			return replayed, err
		}
	}

	liveCount, err := liveAuthSessionCount(app, user.Id, nowMillis)
	if err != nil {
		return response, err
	}
	// One to take another's place leaves as many as there were.
	if metadata.TakesPlaceOf != "" {
		liveCount--
	}
	if liveCount > authSessionLimit {
		return response, errAuthSessionCapacity
	}
	if liveCount == authSessionLimit {
		if !replaceOldest {
			return response, errAuthSessionCapacity
		}
		victimID, err := leastRecentlyUsedAuthSession(app, user.Id, nowMillis)
		if err != nil {
			return response, err
		}
		ended, err := endSignIns(app, `[[id]] = {:id} AND [[owner_id]] = {:ownerId} AND [[expires_at]] > {:now}`,
			dbx.Params{"id": victimID, "ownerId": user.Id, "now": nowMillis})
		if err != nil {
			return response, err
		}
		if ended != 1 {
			return response, errAuthSessionCapacity
		}
	}

	// One that goes on in another's place was let in as that one was.
	if metadata.TakesPlaceOf != "" {
		if err := app.DB().NewQuery(`SELECT [[created_by_connection]] FROM {{leafen_auth_sessions}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": metadata.TakesPlaceOf}).Row(&metadata.CreatedByConnection); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return response, err
		}
	}
	// A login an agent let in isn't, once that agent is disconnected.
	if holds, err := connectionLineageHolds(app, metadata.CreatedByConnection); err != nil {
		return response, err
	} else if !holds {
		return response, errAuthSessionInvalid
	}
	sessionID := authSessionIDPrefix + security.RandomString(authSessionIDRandomLength)
	deadline, err := managedUserSessionDeadline(app, user, now)
	if err != nil {
		return response, err
	}
	duration := signInLasts(proof.Method, deadline, now)
	expiresAt := now.Add(duration).UnixMilli()
	token, err := newBrowserSessionToken(app, user, sessionID, 0, duration)
	if err != nil {
		return response, err
	}
	secondFactor, providerSecondFactor := authSessionSecondFactorColumns(proof.SecondFactor)
	_, err = app.DB().Insert(authSessionsTable, dbx.Params{
		"id": sessionID, "owner_id": user.Id,
		"user_agent": metadata.UserAgent, "ip": metadata.IP, "app_window": appWindowFlag(metadata.AppWindow),
		"expires_at": expiresAt, "rotated_at": nil, "revoked_at": 0, "deadline_at": deadline,
		"request_id": replay.RequestID, "request_hash": replay.RequestHash,
		"sign_in_method": boundedAuthSessionMetadata(proof.Method, 32), "second_factor": secondFactor,
		"provider_second_factor": providerSecondFactor, "created_by_connection": metadata.CreatedByConnection,
		"proved_at":  newSignInProved(proof.Method, metadata, nowMillis),
		"created_at": nowMillis, "updated_at": nowMillis,
	}).Execute()
	if err != nil {
		if replay.RequestID != "" && isSQLiteConstraintError(err) {
			return response, fmt.Errorf("%w: %v", errAuthSessionReplayRace, err)
		}
		return response, err
	}
	if err := passMadeInLogin(app, metadata.CameOf, sessionID); err != nil {
		return response, err
	}
	notifyAuthSessionCleanupAfterCommit(app)
	return browserSessionResponse(user, sessionID, token), nil
}

// signInLasts is how long a sign-in made at now lasts: as long without use as
// a renewal makes it last — a device that joined with a code until it is cut
// off — and a managed user's no longer than their organization's session
// duration.
func signInLasts(method string, deadline int64, now time.Time) time.Duration {
	duration := authSessionIdleLifetime
	if method == authSessionMethodDevice {
		duration = authDeviceSessionLifetime
	}
	if left := time.Duration(deadline-now.UnixMilli()) * time.Millisecond; deadline > 0 && left < duration {
		return left
	}
	return duration
}

func recoverBrowserSessionReplay(
	app core.App,
	ownerID string,
	replay authSessionReplayIdentity,
) (sessionResponse, bool, error) {
	user, err := app.FindRecordById("users", ownerID)
	if err != nil {
		return sessionResponse{}, false, err
	}
	return replayBrowserSession(app, user, replay, time.Now().UTC().UnixMilli())
}

func replayBrowserSession(
	app core.App,
	user *core.Record,
	replay authSessionReplayIdentity,
	nowMillis int64,
) (sessionResponse, bool, error) {
	row := storedAuthSessionReplay{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[request_hash]], [[expires_at]], [[revoked_at]], [[token_issued_generation]]
		FROM {{leafen_auth_sessions}}
		WHERE [[owner_id]] = {:ownerId} AND [[request_id]] = {:requestId}
			AND [[request_id]] <> ''
		LIMIT 1
	`).Bind(dbx.Params{"ownerId": user.Id, "requestId": replay.RequestID}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return sessionResponse{}, false, nil
	}
	if err != nil {
		return sessionResponse{}, false, err
	}
	if row.RequestHash != replay.RequestHash || row.RevokedAt != 0 || row.ExpiresAt <= nowMillis {
		return sessionResponse{}, false, errAuthSessionRequestIDReused
	}
	remaining := time.Duration(row.ExpiresAt-nowMillis) * time.Millisecond
	token, err := newBrowserSessionToken(app, user, row.ID, row.Issued, remaining)
	if err != nil {
		return sessionResponse{}, false, err
	}
	return browserSessionResponse(user, row.ID, token), true, nil
}

func browserSessionResponse(user *core.Record, sessionID string, token string) sessionResponse {
	return sessionResponse{
		Token: token, SessionID: sessionID,
		User: sessionUserResponse{
			ID: user.Id, Email: user.Email(), Name: user.GetString("name"),
		},
	}
}
