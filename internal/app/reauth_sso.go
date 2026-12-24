package app

import (
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/signinreturn"
)

// A company's login gone through again to prove it is the person
// (person_check_sso.go says what it proves):
//
//	POST /account/reauth/sso       the screen begins one for an action: a ticket, and
//	                               the address to open
//	GET  /auth/reauth/start        that address, opened in a window of the browser or by the
//	                               app in the system's browser, leaves for the company
//	POST /auth/saml/acs, or GET /auth/providers/{id}/callback
//	                               the company's answer, as to a login; it ends on the page
//	                               outside sign-ins come back to, or goes back to the app
//	the request it was asked for   carries the ticket and the code
//
// The request kept for the company's answer says it is one of these by the
// place it returns to (ssoReauthPlace), which no login's request can name, so
// an answer that comes back to a server started again since signs no one in:
// the screen is told to begin again.

const (
	reauthSSOStartPath = "/auth/reauth/start"
	// ssoReauthPlace is the place of the requests these leave with, followed by the login's ID.
	ssoReauthPlace = "/auth/reauth?request="
	// ssoReauthWord is what the page they end on tells the screen that waits.
	ssoReauthWord = "leafen:reauth"
	// ssoReauthReturnName is the code's name on an app's return address.
	ssoReauthReturnName = "reauthCompletion"
)

// beginReauthSSO begins the company's login that proves it is them for one action.
func beginReauthSSO(event *core.RequestEvent) error {
	input := accountReauthSSOInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check what was sent to start the company's login.", bodyRefusalReason("company login", err)))
	}
	user, key, ok, err := reauthFor(event, input.Action)
	if !ok {
		return err
	}
	ways, err := personCheckWaysOf(event.App, user)
	if err != nil {
		return reauthError(event, err)
	}
	switch {
	case ways.sso:
	case ways.companyMade:
		return reauthError(event, errSSOReauthOff)
	default:
		return reauthError(event, errPersonCheckMissing)
	}
	ticket, one, err := ssoReauthsOf(event.App).begin(user.Id, reauthPurpose(key), ways.login, time.Now())
	if err != nil {
		return reauthError(event, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, accountReauthSSOBegun{Ticket: ticket, Request: one.ID,
		Start: apiRoot + reauthSSOStartPath + "?request=" + url.QueryEscape(one.ID)})
}

// ssoReauthDeparture is a request to a company to log someone in again.
type ssoReauthDeparture struct {
	// RequestID is the request its answer names, Back where the answer comes.
	RequestID, Back string
	// Destination is the company's page.
	Destination string
}

// startReauthSSO sends the browser on to the company. Opened by anyone else
// it proves nothing to whoever began it (person_check_sso.go).
func startReauthSSO(event *core.RequestEvent) error {
	event.Response.Header().Set("Cache-Control", "no-store")
	event.Response.Header().Set("Referrer-Policy", "no-referrer")
	query, now := event.Request.URL.Query(), time.Now()
	id := strings.TrimSpace(query.Get("request"))
	appReturn, ok := parseAuthAppReturn(query.Get(authAppReturnParam), query.Get(authAppChallengeParam))
	if !ok {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check where the app's login returns to.", authAppReturnProblem))
	}
	one, kept := ssoReauthsOf(event.App).of(id, now)
	if !kept {
		return ssoReauthEnds(event, id, appReturn, "", errSSOReauthGone)
	}
	origin, err := publicServerOrigin(event.Request)
	if err != nil {
		return reauthError(event, err)
	}
	// It goes on from the address the company's answer comes to, as a login does.
	if appReturn.Address == "" {
		if there := LoginStartAt(event.Request, origin+"/"); there != "" {
			return event.Redirect(http.StatusFound, there)
		}
	}
	departure := ssoReauthDeparture{}
	switch {
	case one.Login.Method == ssoMethodOIDC:
		departure, err = oidcLoginAgain(event, one, origin, appReturn)
	case organizationPolicy.SAMLLoginAgain != nil:
		departure.RequestID, departure.Back, departure.Destination, err =
			organizationPolicy.SAMLLoginAgain(event, one.Login.Provider, ssoReauthPlace+one.ID, appReturn)
	default:
		err = errSSOReauthOff
	}
	if err != nil {
		// The company can't be asked: the screen that waits says so.
		event.App.Logger().Warn("leafen: a company's login to confirm a person didn't start", "provider", one.Login.Provider, "error", err)
		departure = ssoReauthDeparture{RequestID: "none", Back: origin}
	}
	landing, parseErr := url.Parse(signInLanding(departure.Back))
	if parseErr != nil || !ssoReauthsOf(event.App).leave(one.ID, departure.RequestID, landing.Scheme, appReturn, now) {
		return ssoReauthEnds(event, id, appReturn, "", errSSOReauthGone)
	}
	if appReturn.Address == "" {
		signInReturns.MarkOpened(event.Response.Header(), ssoReauthMarkAt(landing.Scheme+"://"+landing.Host), one.ID)
	}
	if err != nil {
		return SSOReauthCameBack(event, one.ID, departure.RequestID, appReturn, ssoReauthAnswer{Refused: errSSOReauthFailed})
	}
	return event.Redirect(http.StatusFound, departure.Destination)
}

// oidcLoginAgain is the departure to a connection's OIDC provider.
func oidcLoginAgain(event *core.RequestEvent, one ssoReauth, origin string, appReturn authAppReturn) (ssoReauthDeparture, error) {
	config, err := loadAuthProviderConfig(event.App, one.Login.Provider, false)
	if err != nil {
		return ssoReauthDeparture{}, err
	}
	back := authProviderReturnFor(event.App, config, authProviderRedirectURI(origin, config.ID))
	// The provider answers in its own time.
	giveTurnsBack(event.Request)
	destination, state, failure := authProviderDeparture(event.Request.Context(), event.App, config, origin, appReturn,
		authProviderTrip{Place: ssoReauthPlace + one.ID, Again: true})
	if failure != nil {
		return ssoReauthDeparture{}, errors.Join(errors.New(failure.message), failure.cause)
	}
	return ssoReauthDeparture{RequestID: authProviderStateID(state), Back: back, Destination: destination}, nil
}

// SSOReauthOf is the login begun to prove it is the person that a request's
// place names, "" where it is a login's own.
func SSOReauthOf(place string) string {
	id, found := strings.CutPrefix(place, ssoReauthPlace)
	if !found {
		return ""
	}
	return id
}

// waitingSSOReauth is the login begun to prove it is the person that a
// provider's answer is to, "" for a login's own answer.
func waitingSSOReauth(app core.App, state string) (string, error) {
	if len(state) < 40 || len(state) > 128 {
		return "", nil
	}
	place := ""
	err := app.DB().NewQuery(`SELECT [[return_place]] FROM {{leafen_auth_provider_states}} WHERE [[state_hash]] = {:hash}`).
		Bind(dbx.Params{"hash": hashAuthProviderToken(state)}).Row(&place)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return SSOReauthOf(place), err
}

// completeOIDCReauth takes a provider's answer to a login gone through again:
// checked as a login's is, and read for whose account it is, nothing more.
func completeOIDCReauth(event *core.RequestEvent, id string) error {
	provider, query := strings.TrimSpace(event.Request.PathValue("provider")), event.Request.URL.Query()
	stateValue := strings.TrimSpace(query.Get("state"))
	state, err := claimAuthProviderState(event.App, provider, stateValue, false)
	if err != nil {
		return ssoReauthEnds(event, id, authAppReturn{}, "", err)
	}
	// Taken, whatever it says: an answer is read once.
	defer markAuthProviderStateFailed(event.App, state.ID)
	appReturn := authAppReturn{Address: state.AppReturn, Challenge: state.AppChallenge}
	answer := ssoReauthAnswer{Refused: errSSOReauthFailed}
	code := strings.TrimSpace(query.Get("code"))
	if code != "" && len(code) <= 4096 && query.Get("error") == "" {
		config, claims, failure := verifyAuthProviderAnswer(event, state, code, strings.TrimSpace(query.Get("iss")))
		if failure != nil {
			event.App.Logger().Warn("leafen: a company's login to confirm a person wasn't verified", "provider", provider, "stage", failure.stage, "error", failure.cause)
		} else if answer, err = oidcReauthAnswer(event.App, provider, config.Connection, claims); err != nil {
			return ssoReauthEnds(event, id, appReturn, "", err)
		}
	}
	return SSOReauthCameBack(event, id, state.ID, appReturn, answer)
}

// oidcReauthAnswer is whose account a provider's login is, by the login's own
// rule (sso_oidc_people.go), nothing linked or changed.
func oidcReauthAnswer(app core.App, provider string, connection *storedOIDCProvider, claims authProviderClaims) (ssoReauthAnswer, error) {
	answer := ssoReauthAnswer{}
	if seconds, ok := claims.Raw["auth_time"].(float64); ok && seconds > 0 {
		answer.LoggedInAt = time.Unix(int64(seconds), 0)
	}
	user, _, err := authProviderPerson(app, provider, connection, claims)
	if storageFailure(err) {
		return answer, err
	}
	if err == nil && user != nil {
		answer.UserID = user.Id
		return answer, nil
	}
	if err == nil {
		_, err = requireProvenLoginEmail(app, connection, claims)
	}
	if err == nil {
		answer.UserID, err = SSOReauthAccount(app, claims.Email)
	}
	if storageFailure(err) {
		return answer, err
	}
	// A login that names no one here isn't this account's.
	return answer, nil
}

// SSOReauthAccount is the account that proved an address, "" for none: one
// that holds it unproven isn't said to be the company's person by it.
func SSOReauthAccount(app core.App, email string) (string, error) {
	holder, proven, err := accountEmailHolder(app, email)
	if err != nil || !proven {
		return "", err
	}
	return holder, nil
}

// SSOReauthCameBack keeps a company's answer to a request and hands its code
// to whoever began the login: the app, or the window that waits in the
// browser it came back in.
func SSOReauthCameBack(event *core.RequestEvent, id, requestID string, appReturn authAppReturn, answer ssoReauthAnswer) error {
	code, refused, err := ssoReauthsOf(event.App).comeBack(id, requestID, answer, time.Now())
	if err != nil {
		return reauthError(event, err)
	}
	if errors.Is(refused, errSSOReauthEarlier) {
		// The screen waits on for the one under way: this names none.
		id = ""
	}
	return ssoReauthEnds(event, id, appReturn, code, refused)
}

// ssoReauthEnds is the end of the trip in the window or browser it went on
// in: back to the app with the code, or the page outside sign-ins come back
// to, which tells the screen that waits. refused says only what the page
// reads: why is the screen's to say, once it sends the code. Without a login
// left to take it a code takes nothing, and the screen says to begin again.
func ssoReauthEnds(event *core.RequestEvent, id string, appReturn authAppReturn, code string, refused error) error {
	if code == "" {
		code = "lrc_none"
	}
	if appReturn.Address != "" {
		destination, err := authAppReturnDestination(appReturn.Address, ssoReauthReturnName, code)
		if err != nil {
			return reauthError(event, err)
		}
		return event.Redirect(http.StatusSeeOther, destination)
	}
	page := signInCallbackPage{
		Done: signinreturn.Confirmed, Failed: signinreturn.NotConfirmed,
		Result: map[string]any{"type": ssoReauthWord, "request": id, "code": code}, Back: "/",
		Code: errorCodeReauthSSOExpired, Call: "This login ran out or was already used.",
	}
	return page.write(event, refused == nil)
}

// ssoReauthRefused answers a company's login that proved nothing, or one an
// account its company made can't go through; false for any other error.
func ssoReauthRefused(event *core.RequestEvent, err error) (bool, error) {
	switch {
	case errors.Is(err, errSSOReauthGone):
		return true, apiError(event, http.StatusConflict, errorCodeReauthSSOExpired,
			"This login ran out, was used already, or was begun before the server last started: begin it again.")
	case errors.Is(err, errSSOReauthOtherAccount):
		return true, apiError(event, http.StatusForbidden, errorCodeReauthSSOOtherAccount,
			"The login was made as someone other than this account's person: log in there as this account.")
	case errors.Is(err, errSSOReauthFailed):
		return true, apiError(event, http.StatusForbidden, errorCodeReauthSSOFailed,
			"The login didn't finish, or its answer couldn't be verified.")
	case errors.Is(err, errSSOReauthOff):
		return true, apiError(event, http.StatusConflict, errorCodeReauthSSOOff,
			"This account's company made it, and the company's single sign-on isn't on here now, so there is no way to confirm it's its person. "+
				"An administrator turns it on again, deletes its connection if it is no longer used, or resets the account's password; "+
				"leafen account reset-password on the server's own computer does too.")
	}
	return false, nil
}
