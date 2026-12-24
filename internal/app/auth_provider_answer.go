package app

import (
	"context"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// authProviderStepFailure is why a step of a sign-in with a provider didn't
// go: the answer's status, code and words, and the step and cause kept in
// the server's records (nothing to look into without a stage).
type authProviderStepFailure struct {
	status  int
	code    string
	message string
	stage   string
	cause   error
}

func (failure *authProviderStepFailure) answer(event *core.RequestEvent, email, phase, operation string) error {
	if failure.stage == "" {
		return recordRejectedAuthAttempt(event, "", email, authAuditMethodOAuthSignin, phase, failure.status, failure.code, failure.message)
	}
	return recordRejectedAuthAttemptWithCause(
		event, "", email, authAuditMethodOAuthSignin, phase, failure.status, failure.code, failure.message,
		operation, failure.stage, failure.code, failure.cause,
	)
}

// verifyAuthProviderAnswer is what the provider says of the person it signed
// in, checked against the request the sign-in left with: the provider's
// settings as they were, the code traded with the client's secret and the
// request's verifier, and the ID token's signature, issuer, audience and
// nonce; with what the provider gives at its userinfo endpoint alone, where
// the login needs it (auth_provider_userinfo.go).
func verifyAuthProviderAnswer(event *core.RequestEvent, state storedAuthProviderState, code, responseIssuer string) (authProviderConfig, authProviderClaims, *authProviderStepFailure) {
	failed := func(message, stage string, cause error) *authProviderStepFailure {
		return &authProviderStepFailure{http.StatusUnauthorized, errorCodeAuthProviderClaimsInvalid, message, stage, cause}
	}
	config, err := loadAuthProviderConfig(event.App, state.Provider, state.Trial)
	if err != nil || config.SettingsRevision != state.SettingsRevision || config.Issuer != state.Issuer ||
		(responseIssuer != "" && responseIssuer != config.Issuer) {
		return config, authProviderClaims{}, failed("The login provider response doesn't match.", "", nil)
	}
	// The provider answers three times, each in its own time: its settings, the code
	// traded and its keys. Kept after them is the one person's sign-in.
	giveTurnsBack(event.Request)
	metadata, err := discoverAuthProvider(event.Request.Context(), config)
	if err != nil {
		return config, authProviderClaims{}, failed("Couldn't verify the login provider response.", "discovery", err)
	}
	verifier, err := decryptAuthProviderVerifier(event.App, state.VerifierCipher)
	if err != nil {
		return config, authProviderClaims{}, failed("Couldn't verify the login request.", "state-decrypt", err)
	}
	adapter, err := newAuthProviderPlatformAdapter(event.Request.Context(), config, metadata, state.RedirectURI)
	if err != nil {
		return config, authProviderClaims{}, failed("Couldn't verify the login provider settings.", "provider-build", err)
	}
	defer adapter.close()
	token, err := adapter.fetchToken(code, verifier)
	if err != nil {
		return config, authProviderClaims{}, failed("Couldn't verify the login provider exchange.", "token-exchange", err)
	}
	claims, err := adapter.validateProfile(token, state.NonceHash)
	if err != nil {
		return config, authProviderClaims{}, failed("Couldn't verify the login provider identity.", "claims-validation", err)
	}
	return config, adapter.withUserinfo(event.Request.Context(), event.App, metadata.UserinfoEndpoint, token, claims), nil
}

// authProviderTrip is what a request to a provider is for: a login, from the
// place it goes back to; an administrator's trial of one; or a login gone
// through again to prove it is the person (reauth_sso.go), whose place says so.
type authProviderTrip struct {
	Place        string
	Trial, Again bool
}

// authProviderDeparture is where a sign-in leaves for: the provider's login
// address, carrying a request kept here for its answer.
func authProviderDeparture(
	ctx context.Context,
	app core.App,
	config authProviderConfig,
	origin string,
	appReturn authAppReturn,
	trip authProviderTrip,
) (destination, state string, failure *authProviderStepFailure) {
	unavailable := func(status int, message, stage string, cause error) *authProviderStepFailure {
		return &authProviderStepFailure{status, errorCodeAuthProviderUnavailable, message, stage, cause}
	}
	metadata, err := discoverAuthProvider(ctx, config)
	if err != nil {
		return "", "", unavailable(http.StatusServiceUnavailable, "Couldn't connect to the login provider.", "discovery", err)
	}
	// After an address change the provider may hold only the old return
	// address, which forwards here (auth_provider_redirects.go).
	redirectURI := authProviderReturnFor(app, config, authProviderRedirectURI(origin, config.ID))
	// The place the sign-in started from comes back on its return address
	// (auth_provider_place.go).
	state, nonce, verifier, err := createAuthProviderState(app, config, redirectURI, appReturn, trip)
	if err != nil {
		return "", "", unavailable(http.StatusInternalServerError, "Couldn't save the login request.", "state-write", err)
	}
	adapter, err := newAuthProviderPlatformAdapter(ctx, config, metadata, redirectURI)
	if err != nil {
		return "", "", unavailable(http.StatusServiceUnavailable, "Couldn't check the login provider settings.", "provider-build", err)
	}
	defer adapter.close()
	destination, err = adapter.authorizationURL(state, nonce, verifier, trip.Again)
	if err != nil {
		return "", "", unavailable(http.StatusServiceUnavailable, "Couldn't check the login provider address.", "redirect-build", err)
	}
	return destination, state, nil
}

// authProviderStateExpiry is when a sign-in request begun now runs out.
func authProviderStateExpiry() int64 {
	return time.Now().UTC().Add(authProviderStateTTLSeconds * time.Second).UnixMilli()
}
