package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/signinreturn"
)

// An administrator tries a connection's OIDC login before turning it on or
// requiring it: the same trip to the provider and back, by the saved
// settings, its answer checked the same, but no one signed in and nothing
// kept of the person — no account made, linked or changed. What came back,
// and whose account a login like it would be, waits with the trip's request
// until it runs out, for the settings screen that began it, or the agent
// setting the connection up, to read (oidcTrialOf). The trip ends on the
// page outside sign-ins come back to (sign_in_callback_page.go).

const oidcTrialWord = "leafen:oidc-trial"

// BeginOIDCTrial starts a trial of the connection's login: the address to
// open in a browser, and the trial's id.
func BeginOIDCTrial(event *core.RequestEvent, connectionID string) (oidcTrialStartResponse, error) {
	stored, err := oidcProviderOfConnection(event.App, connectionID)
	if err != nil {
		return oidcTrialStartResponse{}, err
	}
	config, err := loadAuthProviderConfig(event.App, stored.ID, true)
	if err != nil {
		return oidcTrialStartResponse{}, err
	}
	// Back to the address the settings give for the provider to register,
	// whichever address this call came to.
	origin := authProviderReturnOrigin(event)
	if origin == "" {
		return oidcTrialStartResponse{}, errAuthProviderUnavailable
	}
	giveTurnsBack(event.Request)
	destination, state, failure := authProviderDeparture(event.Request.Context(), event.App, config, origin, authAppReturn{}, "", true)
	if failure != nil {
		// What answers at the issuer isn't a provider Leafen can use, or
		// names itself otherwise, rather than not answering.
		if failure.cause != nil && failure.cause.Error() == errorCodeAuthProviderResponseInvalid {
			return oidcTrialStartResponse{}, errAuthProviderResponseInvalid
		}
		return oidcTrialStartResponse{}, failedBecause(errAuthProviderUnavailable, failure.cause)
	}
	if person, ok := authenticatedUser(event); ok {
		oidcTrialsBegun.begin(authProviderStateID(state), person.Id)
	}
	markSignInStart(event, destination)
	return oidcTrialStartResponse{TrialID: authProviderStateID(state), URL: destination, ExpiresAt: authProviderStateExpiry()}, nil
}

// oidcTrialStarters are who began each trial under way, by its id: whom
// someone is asked about who logs in for it in another browser
// (sign_in_returned.go). A server started again knows none, and such a trial
// is begun again.
type oidcTrialStarters struct {
	mu    sync.Mutex
	begun map[string]oidcTrialStarter
}

type oidcTrialStarter struct {
	personID string
	until    time.Time
}

var oidcTrialsBegun = oidcTrialStarters{begun: map[string]oidcTrialStarter{}}

func (starters *oidcTrialStarters) begin(trialID, personID string) {
	now := time.Now()
	starters.mu.Lock()
	defer starters.mu.Unlock()
	for id, one := range starters.begun {
		if now.After(one.until) {
			delete(starters.begun, id)
		}
	}
	starters.begun[trialID] = oidcTrialStarter{personID: personID, until: now.Add(authProviderStateTTLSeconds * time.Second)}
}

func (starters *oidcTrialStarters) of(trialID string) string {
	starters.mu.Lock()
	defer starters.mu.Unlock()
	return starters.begun[trialID].personID
}

// oidcTrialStarted is the trial a state finds under way.
func oidcTrialStarted(app core.App, provider, state string) (signInStarted, error) {
	started, issuer := signInStarted{PersonID: oidcTrialsBegun.of(authProviderStateID(state))}, ""
	found, err := queryRow(app.DB().NewQuery(`SELECT [[redirect_uri]], [[issuer]] FROM {{leafen_auth_provider_states}}
		WHERE [[state_hash]] = {:hash} AND [[provider]] = {:provider} AND [[trial]] = 1 AND [[expires_at]] > {:now}`).
		Bind(dbx.Params{"hash": hashAuthProviderToken(state), "provider": provider, "now": time.Now().UTC().UnixMilli()}), &started.Back, &issuer)
	if err != nil {
		return started, err
	}
	if !found || started.PersonID == "" {
		return started, errSignInNotUnderWay
	}
	started.Question = signinreturn.Question{Trial: true, Service: signInSite(issuer)}
	return started, nil
}

var errAuthProviderResponseInvalid = errors.New(errorCodeAuthProviderResponseInvalid)

// ErrOIDCTrialNotFound is a trial that isn't the connection's, or ran out.
var ErrOIDCTrialNotFound = errors.New(errorCodeOIDCTrialNotFound)

// OIDCTrialOf is how a trial of the connection's login went so far.
func OIDCTrialOf(app core.App, connectionID, trialID string) (oidcTrialResponse, error) {
	row := struct {
		Status string `db:"status"`
		Result string `db:"trial_result"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[state]].[[status]], [[state]].[[trial_result]]
		FROM {{leafen_auth_provider_states}} [[state]]
		JOIN {{leafen_oidc_providers}} [[provider]] ON [[provider]].[[id]] = [[state]].[[provider]]
		WHERE [[state]].[[id]] = {:id} AND [[state]].[[trial]] = 1 AND [[provider]].[[connection_id]] = {:connection}
			AND [[state]].[[expires_at]] > {:now}`).
		Bind(dbx.Params{"id": trialID, "connection": connectionID, "now": time.Now().UTC().UnixMilli()}), &row)
	if err != nil {
		return oidcTrialResponse{}, err
	}
	if !found {
		return oidcTrialResponse{}, ErrOIDCTrialNotFound
	}
	if row.Result == "" {
		return oidcTrialResponse{Status: oidcTrialWaiting}, nil
	}
	result := oidcTrialResponse{}
	return result, json.Unmarshal([]byte(row.Result), &result)
}

// waitingOIDCTrial is whether a provider's answer is to a trial.
func waitingOIDCTrial(app core.App, state string) (bool, error) {
	if len(state) < 40 || len(state) > 128 {
		return false, nil
	}
	var trials int
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_auth_provider_states}} WHERE [[state_hash]] = {:hash} AND [[trial]] = 1`).
		Bind(dbx.Params{"hash": hashAuthProviderToken(state)}).Row(&trials)
	return trials == 1, err
}

// completeOIDCTrial takes the provider's answer to a trial and keeps how it
// went. Someone who logs in for it in another browser than it was begun in is
// asked first whether to show who they are (sign_in_returned.go).
func completeOIDCTrial(event *core.RequestEvent) error {
	provider := strings.TrimSpace(event.Request.PathValue("provider"))
	query, canceled, asked := signInCameBack(event, func(state string) (signInStarted, error) { return oidcTrialStarted(event.App, provider, state) })
	if asked {
		return nil
	}
	if canceled {
		query.Set("error", "access_denied")
	}
	code, stateValue := strings.TrimSpace(query.Get("code")), strings.TrimSpace(query.Get("state"))
	page := signInCallbackPage{
		Done:   [2]string{"The login was tested. See how it went in Leafen’s settings.", "로그인을 테스트했습니다. 결과는 리펜 설정에서 확인하세요."},
		Failed: [2]string{"This test ran out or was already used. Try the login again from Leafen’s settings.", "테스트 시간이 지났거나 이미 끝난 테스트입니다. 리펜 설정에서 다시 테스트해 보세요."},
		Result: map[string]any{"type": oidcTrialWord, "trial": authProviderStateID(stateValue)}, Back: "/server/sso",
		Code: errorCodeAuthProviderStateInvalid, Call: "This trial ran out or was already used.",
	}
	state, err := claimAuthProviderState(event.App, provider, stateValue, true)
	if err != nil {
		return page.write(event, false)
	}
	result := oidcTrialResponse{Status: oidcTrialFailed}
	if code == "" || len(code) > 4096 || query.Get("error") != "" {
		// The provider refused: its own short code says why, such as access_denied.
		result.ErrorCode = boundedAuthSessionMetadata(firstNonEmpty(strings.TrimSpace(query.Get("error")), errorCodeAuthProviderStateInvalid), 64)
	} else if config, claims, failure := verifyAuthProviderAnswer(event, state, code, strings.TrimSpace(query.Get("iss"))); failure != nil {
		result.ErrorCode = failure.code + ":" + failure.stage
		event.App.Logger().Warn("leafen OIDC login trial failed", "provider", provider, "stage", failure.stage, "error", failure.cause)
	} else if result, err = oidcTrialAnswer(event.App, *config.Connection, claims); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAuthProviderAccountFailed, "Couldn’t keep how the login went.", err)
	}
	kept, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if _, err := event.App.DB().NewQuery(`UPDATE {{leafen_auth_provider_states}}
		SET [[status]] = {:consumed}, [[trial_result]] = {:result}, [[updated_at]] = {:now} WHERE [[id]] = {:id}`).Bind(dbx.Params{
		"consumed": authProviderStateConsumed, "result": string(kept), "now": time.Now().UTC().UnixMilli(), "id": state.ID,
	}).Execute(); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAuthProviderAccountFailed, "Couldn’t keep how the login went.", err)
	}
	if canceled {
		return page.canceled(event)
	}
	return page.write(event, true)
}

// oidcTrialAnswer is what the provider said and whose account a login like
// it is, read by the login's own rule (sso_oidc_people.go) with nothing
// changed.
func oidcTrialAnswer(app core.App, connection storedOIDCProvider, claims authProviderClaims) (oidcTrialResponse, error) {
	result := oidcTrialResponse{
		Status: oidcTrialPassed, Email: claims.Email, EmailVerified: claims.EmailVerified, Name: claims.Name, Subject: claims.Subject,
		Claims: oidcTrialClaims(claims.Raw),
	}
	if claims.Userinfo != nil {
		result.UserinfoProblem, result.UserinfoDetail = claims.Userinfo.code, claims.Userinfo.detail
	}
	// The company groups the login's claim would give (sso_groups_claim.go).
	var err error
	if result.GroupsClaim, result.Groups, result.GroupsProblem, err = loginGroupsTold(app, connection.ConnectionID, claims); err != nil {
		return result, err
	}
	refused := func(err error) (oidcTrialResponse, error) {
		if storageFailure(err) {
			return result, err
		}
		result.Outcome, result.ErrorCode = oidcTrialRefused, err.Error()
		if signupPolicyRefused(err) {
			result.ErrorCode = errorCodeSignupRestricted
		}
		return result, nil
	}
	user, way, err := authProviderPerson(app, connection.ID, &connection, claims)
	if err != nil {
		return refused(err)
	}
	if way == "" {
		onDomain, err := requireProvenLoginEmail(app, &connection, claims)
		if err != nil {
			return refused(err)
		}
		holderID, proven, err := accountEmailHolder(app, claims.Email)
		if err != nil {
			return result, err
		}
		if holderID == "" {
			result.Outcome = oidcTrialNew
			// Whether a service's own invitation waits isn't asked for a trial: the login asks.
			if err := authorizeProviderNewcomer(app, &connection, claims, onDomain, serviceInvitationsAsked{}); err != nil {
				return refused(err)
			}
			return result, nil
		}
		if user, err = app.FindRecordById("users", holderID); err != nil {
			return result, err
		}
		if way = oidcTrialEmail; !proven {
			way = oidcTrialChoice
		}
	}
	result.Outcome = way
	result.Account = &ssoConnectionAdministratorResponse{UserID: user.Id, Name: user.GetString("name"), Email: user.Email()}
	return result, nil
}

// maxOIDCTrialClaims bounds the claims a trial shows.
const maxOIDCTrialClaims = 16 << 10

// oidcTrialClaims is what the token said, to read: as JSON, without what
// only the trip itself used.
func oidcTrialClaims(raw map[string]any) string {
	shown := map[string]any{}
	for name, value := range raw {
		switch name {
		case "nonce", "at_hash", "c_hash", "s_hash", "sid", "jti":
		default:
			shown[name] = value
		}
	}
	encoded, err := json.MarshalIndent(shown, "", "  ")
	if err != nil || len(encoded) > maxOIDCTrialClaims {
		return ""
	}
	return string(encoded)
}
