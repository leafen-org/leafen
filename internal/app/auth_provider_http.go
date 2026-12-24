package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func registerAuthProviderRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/auth/providers", listConfiguredAuthProviders)
	event.Router.GET(apiRoot+"/auth/providers/{provider}/start", returnAuthProviderFailures(beginAuthProviderSignIn))
	event.Router.GET(apiRoot+"/auth/providers/{provider}/callback", returnAuthProviderFailures(completeAuthProviderCallback))
	// What someone answers who logged in for another browser's trial (sso_oidc_trial.go).
	event.Router.POST(apiRoot+"/auth/providers/{provider}/callback", returnAuthProviderFailures(completeOIDCTrial))
	event.Router.POST(apiRoot+"/auth/providers/exchange", exchangeAuthProviderSession)
}

func beginAuthProviderSignIn(event *core.RequestEvent) error {
	provider := strings.TrimSpace(event.Request.PathValue("provider"))
	query := event.Request.URL.Query()
	appReturn, ok := parseAuthAppReturn(query.Get(authAppReturnParam), query.Get(authAppChallengeParam))
	if !ok {
		return recordRejectedAuthAttempt(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseRequest,
			http.StatusBadRequest, errorCodeAuthProviderStateInvalid, refusalMessage("Check where the app's login returns to.", authAppReturnProblem),
		)
	}
	config, err := loadAuthProviderConfig(event.App, provider, false)
	if errors.Is(err, errAuthProviderNotFound) {
		return recordRejectedAuthAttempt(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseRequest,
			http.StatusNotFound, errorCodeAuthProviderNotFound, "Login provider not found.",
		)
	}
	if err != nil {
		return recordRejectedAuthAttemptWithCause(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseRequest,
			http.StatusServiceUnavailable, errorCodeAuthProviderUnavailable,
			"The login provider is unavailable.", "auth_provider.start", "configuration",
			errorCodeAuthProviderUnavailable, err,
		)
	}
	origin, err := publicServerOrigin(event.Request)
	if err != nil {
		return recordRejectedAuthAttempt(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseRequest,
			http.StatusBadRequest, errorCodeAuthProviderResponseInvalid, refusalMessage("Check the server's public address.",
				"the login provider sends people back to it, so it is the http or https address they open this server at (LEAFEN_PUBLIC_URL)"),
		)
	}
	// A browser's login is kept with that browser (sign_in_returned.go); an
	// app's has its verifier.
	back := authProviderReturnFor(event.App, config, authProviderRedirectURI(origin, config.ID))
	if appReturn.Address == "" {
		if there := LoginStartAt(event.Request, back); there != "" {
			return event.Redirect(http.StatusFound, there)
		}
	}
	// The provider answers in its own time; kept after it is the one sign-in begun.
	giveTurnsBack(event.Request)
	destination, state, failure := authProviderDeparture(
		event.Request.Context(), event.App, config, origin, appReturn,
		authProviderTrip{Place: signInReturnPlace(query.Get(authProviderPlaceParam))},
	)
	if failure != nil {
		return failure.answer(event, "", authAuditPhaseRequest, "auth_provider.start")
	}
	if appReturn.Address == "" {
		MarkLoginStart(event, back, authProviderStateID(state))
	}
	if recorded, err := recordSuccessfulAuthAttempt(
		event, "", "", authAuditMethodOAuthSignin, authAuditPhaseRequest,
	); !recorded {
		return err
	}
	return event.Redirect(http.StatusFound, destination)
}

func completeAuthProviderCallback(event *core.RequestEvent) error {
	provider := strings.TrimSpace(event.Request.PathValue("provider"))
	query := event.Request.URL.Query()
	code := strings.TrimSpace(query.Get("code"))
	stateValue := strings.TrimSpace(query.Get("state"))
	// The answer to an administrator's trial of a connection's login (sso_oidc_trial.go).
	trial, err := waitingOIDCTrial(event.App, stateValue)
	if err != nil {
		return recordRejectedAuthAttemptWithCause(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusServiceUnavailable, errorCodeAuthProviderUnavailable,
			"Couldn't read the login request.", "auth_provider.callback", "state-read",
			errorCodeAuthProviderUnavailable, err,
		)
	}
	if trial {
		return completeOIDCTrial(event)
	}
	// The answer to a login gone through again to prove it is the person (reauth_sso.go).
	if again, err := waitingSSOReauth(event.App, stateValue); err != nil {
		return recordRejectedAuthAttemptWithCause(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusServiceUnavailable, errorCodeAuthProviderUnavailable,
			"Couldn't read the login request.", "auth_provider.callback", "state-read",
			errorCodeAuthProviderUnavailable, err,
		)
	} else if again != "" {
		return completeOIDCReauth(event, again)
	}
	if code == "" || len(code) > 4096 || stateValue == "" || query.Get("error") != "" {
		return recordRejectedAuthAttempt(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusBadRequest, errorCodeAuthProviderStateInvalid, "Couldn't verify the login response.",
		)
	}
	state, err := claimAuthProviderState(event.App, provider, stateValue, false)
	if err != nil {
		return recordRejectedAuthAttempt(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusBadRequest, errorCodeAuthProviderStateInvalid, "The login request expired or was already used.",
		)
	}
	completed := false
	defer func() {
		if !completed {
			markAuthProviderStateFailed(event.App, state.ID)
		}
	}()
	config, claims, failure := verifyAuthProviderAnswer(event, state, code, strings.TrimSpace(query.Get("iss")))
	if failure != nil {
		return failure.answer(event, "", authAuditPhaseVerify, "auth_provider.callback")
	}
	exchangeCode, err := completeAuthProviderSignIn(event.App, state, config.Connection, claims)
	switch {
	case errors.Is(err, errAuthProviderEmailUnverified) && claims.Userinfo != nil:
		// The address may have been userinfo's to give.
		return recordRejectedAuthAttemptWithCause(
			event, "", claims.Email, authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusForbidden, errorCodeAuthProviderEmailUnverified, "The login provider doesn't say this email address is verified.",
			"auth_provider.callback", "userinfo", errorCodeAuthProviderEmailUnverified, claims.Userinfo,
		)
	case errors.Is(err, errAuthProviderEmailUnverified):
		return recordRejectedAuthAttempt(
			event, "", claims.Email, authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusForbidden, errorCodeAuthProviderEmailUnverified, "The login provider doesn't say this email address is verified.",
		)
	case errors.Is(err, errAuthProviderIdentityDenied):
		return recordRejectedAuthAttempt(
			event, "", claims.Email, authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusForbidden, errorCodeAuthProviderIdentityDenied, "This login is for the people of its company's email domains.",
		)
	}
	if signupPolicyRefused(err) {
		failure := signupPolicyFailure(event, err)
		return recordRejectedAuthAttemptWithCause(
			event, "", claims.Email, authAuditMethodOAuthSignin, authAuditPhaseVerify,
			failure.Status, failure.Code, failure.Message, "auth_provider.callback",
			failure.Stage, failure.CauseCode, err,
		)
	}
	if err != nil {
		return recordRejectedAuthAttemptWithCause(
			event, "", claims.Email, authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusInternalServerError, errorCodeAuthProviderAccountFailed,
			"Couldn't prepare the Leafen account.", "auth_provider.callback", "account-prepare",
			errorCodeAuthProviderAccountFailed, err,
		)
	}
	destination, err := authProviderCompletionDestination(event.Request, state, exchangeCode)
	if err != nil {
		return recordRejectedAuthAttemptWithCause(
			event, "", claims.Email, authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusInternalServerError, errorCodeAuthProviderAccountFailed,
			"Couldn't create the login completion URL.", "auth_provider.callback", "redirect-build",
			errorCodeAuthProviderAccountFailed, err,
		)
	}
	keepAuthProviderReturn(event.App, config, state.RedirectURI)
	completed = true
	return event.Redirect(http.StatusFound, destination)
}

// authProviderRedirectURI is the address a provider sends people back to,
// which its administrators register with it; none without the server's
// address.
func authProviderRedirectURI(origin, provider string) string {
	if origin == "" {
		return ""
	}
	return origin + apiRoot + "/auth/providers/" + provider + "/callback"
}

// authProviderReturnOrigin is the server's address its administrators
// register with a sign-in provider: the written address, else the chosen one
// (server_tunnel_chosen.go) — the one people outside reach, and the https a
// provider asks for — else the address the request came to; none when it
// can't be read.
func authProviderReturnOrigin(event *core.RequestEvent) string {
	if strings.TrimSpace(os.Getenv("LEAFEN_PUBLIC_URL")) == "" {
		if chosen := chosenServerOrigin(); chosen != "" {
			return chosen
		}
	}
	origin, err := publicServerOrigin(event.Request)
	if err != nil {
		return ""
	}
	return origin
}

// authProviderCompletionDestination is where a finished sign-in goes with its
// completion code: the app that started it, or the server's own page.
func authProviderCompletionDestination(request *http.Request, state storedAuthProviderState, code string) (string, error) {
	if state.AppReturn != "" {
		return authAppReturnDestination(state.AppReturn, "code", code)
	}
	origin, err := publicServerOrigin(request)
	if err != nil {
		return "", err
	}
	destination, err := url.Parse(origin + "/auth/callback")
	if err != nil {
		return "", err
	}
	destination.RawQuery = url.Values{"code": []string{code}}.Encode()
	withSignInReturnPlace(destination, state.ReturnPlace)
	return destination.String(), nil
}

func exchangeAuthProviderSession(event *core.RequestEvent) error {
	input := authProviderSignInExchangeInput{}
	if err := event.BindBody(&input); err != nil {
		return recordRejectedAuthAttempt(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusBadRequest, errorCodeAuthProviderExchangeInvalid, refusalMessage("Check the login completion code.", bodyRefusalReason("login completion", err)),
		)
	}
	if strings.TrimSpace(input.Code) == "" {
		return refuseMissingInput(event, errorCodeAuthProviderExchangeInvalid, "code", "the completion code the login page sent back.")
	}
	// One waiting on its person's choice was asked for here first, with none.
	if input.Choice == "" && !LoginStartedHere(event.Request, strings.TrimSpace(input.Code)) {
		return recordRejectedAuthAttempt(
			event, "", "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusBadRequest, errorCodeAuthProviderExchangeInvalid, LoginElsewhere,
		)
	}
	ask, answered, err := authProviderExchangeAskOf(event, input)
	if answered {
		return err
	}
	outcome, err := consumeAuthProviderExchange(event.App, ask, browserSessionMetadataFromEvent(event))
	ownerID := outcome.OwnerID
	if errors.Is(err, errAuthProviderExchangeUsed) {
		return recordRejectedAuthAttempt(
			event, ownerID, "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusConflict, errorCodeAuthProviderExchangeConsumed, "This login completion code was already used.",
		)
	}
	// An account being deleted is gone to every way in, each in its own words
	// (account_deleting_sign_in.go): here the login starts again.
	if errors.Is(err, errAuthProviderExchangeInvalid) || errors.Is(err, errAccountBeingDeleted) {
		return recordRejectedAuthAttemptWithCause(
			event, ownerID, "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusBadRequest, errorCodeAuthProviderExchangeInvalid, "The login completion code expired or is invalid.",
			"auth_provider.exchange", "exchange", errorCodeAuthProviderExchangeInvalid, err,
		)
	}
	if errors.Is(err, errAuthProviderChoiceOtherAccount) {
		return recordRejectedAuthAttempt(
			event, ownerID, "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusConflict, errorCodeAuthProviderChoiceOtherAccount, "Log in to the account that holds this address.",
		)
	}
	if errors.Is(err, errSAMLRequired) {
		return recordRejectedAuthAttempt(
			event, ownerID, "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			http.StatusForbidden, errorCodeSAMLRequired, "This account logs in through its company's single sign-on.",
		)
	}
	if signupPolicyRefused(err) {
		failure := signupPolicyFailure(event, err)
		return recordRejectedAuthAttemptWithCause(
			event, ownerID, "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			failure.Status, failure.Code, failure.Message, "auth_provider.exchange",
			failure.Stage, failure.CauseCode, err,
		)
	}
	if err != nil {
		failure := browserSessionFailure(err)
		return recordRejectedAuthAttemptWithCause(
			event, ownerID, "", authAuditMethodOAuthSignin, authAuditPhaseVerify,
			failure.Status, failure.Code, failure.Message, "auth_provider.exchange",
			failure.Stage, failure.CauseCode, err,
		)
	}
	switch {
	case outcome.Choice != nil:
		return event.JSON(http.StatusAccepted, outcome.Choice)
	case outcome.Joined:
		return event.NoContent(http.StatusNoContent)
	case outcome.Challenge.MFARequired:
		return event.JSON(http.StatusAccepted, outcome.Challenge)
	}
	return event.JSON(http.StatusOK, outcome.Session)
}

// returnAuthProviderFailures brings a refused provider step, which the
// browser reached by following a link, back to the sign-in page with the
// refusal's code and reference, recorded as before (2026-10-16: an
// unreachable provider showed its JSON error as the page).
func returnAuthProviderFailures(step func(*core.RequestEvent) error) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		original := event.Response
		capture := &authProviderResponseCapture{header: http.Header{}}
		event.Response = capture
		err := step(event)
		event.Response = original
		if err != nil {
			return err
		}
		if capture.status < http.StatusBadRequest {
			for key, values := range capture.header {
				original.Header()[key] = values
			}
			original.WriteHeader(capture.status)
			_, writeErr := original.Write(capture.body.Bytes())
			return writeErr
		}
		refusal := errorResponse{}
		origin, originErr := publicServerOrigin(event.Request)
		if json.Unmarshal(capture.body.Bytes(), &refusal) != nil || refusal.Error.Code == "" || originErr != nil {
			for key, values := range capture.header {
				original.Header()[key] = values
			}
			original.WriteHeader(capture.status)
			_, writeErr := original.Write(capture.body.Bytes())
			return writeErr
		}
		query := url.Values{"error": {refusal.Error.Code}}
		if refusal.Error.Reference != "" {
			query.Set("reference", refusal.Error.Reference)
		}
		// A try again from there goes on to the same place (auth_provider_place.go).
		if place := authProviderFailurePlace(event.App, event.Request.URL.Query()); place != "" {
			query.Set(authProviderPlaceParam, place)
		}
		return event.Redirect(http.StatusFound, origin+"/auth/callback?"+query.Encode())
	}
}

type authProviderResponseCapture struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (capture *authProviderResponseCapture) Header() http.Header { return capture.header }

func (capture *authProviderResponseCapture) Write(data []byte) (int, error) {
	if capture.status == 0 {
		capture.status = http.StatusOK
	}
	return capture.body.Write(data)
}

func (capture *authProviderResponseCapture) WriteHeader(status int) {
	if capture.status == 0 {
		capture.status = status
	}
}
