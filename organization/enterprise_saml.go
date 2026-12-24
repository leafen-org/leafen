package organization

import (
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/crewjam/saml"
)

func registerEnterpriseSAMLRoutes(event *core.ServeEvent) {
	event.Router.PUT(leafen.APIRoot+"/admin/sso/connections/{connectionId}/saml", updateSAMLConfiguration)
	event.Router.POST(leafen.APIRoot+"/admin/sso/connections/{connectionId}/saml/return", setSAMLServiceReturn)
	event.Router.GET(leafen.APIRoot+"/auth/saml/{providerId}/metadata", serveSAMLMetadata)
	event.Router.GET(leafen.APIRoot+"/auth/saml/{providerId}/start", leafen.ReturnAuthProviderFailures(beginSAMLSignIn))
	event.Router.POST(leafen.APIRoot+"/auth/saml/acs", leafen.ReturnAuthProviderFailures(completeSAMLResponse)).
		Bind(leafen.RouteBodyLimit(leafen.SAMLMaxEncodedResponseBytes + 8192))
	event.Router.POST(leafen.APIRoot+"/auth/saml/exchange", exchangeSAMLCompletion)
	event.Router.POST(leafen.APIRoot+"/auth/saml/find", findSAMLConnection)
}

func updateSAMLConfiguration(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	// Which settings the request sent is read beside them: what it left out
	// stays as the login has it (samlInputOver).
	input, sent := leafen.SAMLConfigurationInput{}, samlSentFields{}
	err := leafen.RereadableRequestBody(event)
	if err == nil {
		err = errors.Join(event.BindBody(&input), event.BindBody(&sent))
	}
	if err != nil {
		return samlAPIError(event, leafen.BodyRefusal(leafen.ErrSAMLConfigurationInvalid, "SAML configuration", err), "configuration-bind")
	}
	if err := validSAMLRuleGiven(input); err != nil {
		return samlAPIError(event, err, "configuration-read")
	}
	// A key's call asks its person only for a change that would be made
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, func(txApp core.App) error {
		_, err := saveSAMLConfiguration(txApp, access, input, sent)
		return err
	}); err != nil {
		return samlAPIError(event, err, "configuration-write")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	response, err := saveSAMLConfiguration(event.App, access, input, sent)
	if err != nil {
		return samlAPIError(event, err, "configuration-write")
	}
	fillSAMLServiceOrigins(event.App, event.Request, &response)
	return event.JSON(http.StatusOK, response)
}

func serveSAMLMetadata(event *core.RequestEvent) error {
	provider, err := enabledSAMLProvider(event.App, event.Request.PathValue("providerId"))
	if err != nil {
		return samlAPIError(event, err, "metadata-provider")
	}
	config, err := loadSAMLProviderConfig(event.App, provider)
	if err != nil {
		return samlAPIError(event, err, "metadata-configuration")
	}
	serviceProvider, err := newSAMLServiceProvider(event.App, event.Request, config, false)
	if err != nil {
		return samlAPIError(event, err, "metadata-build")
	}
	payload, err := xml.MarshalIndent(serviceProvider.Metadata(), "", "  ")
	if err != nil {
		return samlAPIError(event, err, "metadata-render")
	}
	event.Response.Header().Set("Content-Type", "application/samlmetadata+xml; charset=utf-8")
	event.Response.Header().Set("Cache-Control", "private, max-age=300")
	event.Response.WriteHeader(http.StatusOK)
	_, err = event.Response.Write(append([]byte(xml.Header), payload...))
	return err
}

func beginSAMLSignIn(event *core.RequestEvent) error {
	provider, err := enabledSAMLProvider(event.App, event.Request.PathValue("providerId"))
	if errors.Is(err, errSAMLProviderNotFound) {
		// A link that starts a company's sign-in by its connection goes on
		// to its OIDC login when that is how the connection signs in now.
		if oidc, oidcErr := leafen.OIDCProviderOfConnection(event.App, strings.TrimSpace(event.Request.PathValue("providerId"))); oidcErr == nil && oidc.SignsIn() {
			query := event.Request.URL.Query()
			query.Del("redirect")
			return event.Redirect(http.StatusFound, leafen.APIRoot+"/auth/providers/"+url.PathEscape(oidc.ID)+"/start?"+query.Encode())
		}
	}
	if err != nil {
		return samlAPIError(event, err, "start-provider")
	}
	query := event.Request.URL.Query()
	relayState, err := validateSAMLRelayState(query.Get("redirect"))
	if err == nil && leafen.SSOReauthOf(relayState) != "" {
		// The place of a login gone through again (enterprise_saml_reauth.go) is no login's.
		err = newSAMLProtocolError(leafen.ErrorCodeSAMLResponseInvalid, "invalid SAML RelayState")
	}
	if err != nil {
		return samlAPIError(event, err, "start-relay-state")
	}
	appReturn, ok := leafen.ParseAuthAppReturn(query.Get(leafen.AuthAppReturnParam), query.Get(leafen.AuthAppChallengeParam))
	if !ok {
		return samlAPIError(event, newSAMLProtocolError(leafen.ErrorCodeSAMLResponseInvalid, "invalid app return"), "start-app-return")
	}
	config, err := loadSAMLProviderConfig(event.App, provider)
	if err != nil {
		return samlAPIError(event, err, "start-configuration")
	}
	serviceProvider, err := newSAMLServiceProvider(event.App, event.Request, config, true)
	if err != nil {
		return samlAPIError(event, err, "start-provider-build")
	}
	// A browser's login is kept with that browser (internal/app/sign_in_returned.go);
	// an app's has its verifier.
	back := serviceProvider.AcsURL.String()
	if appReturn.Address == "" {
		if there := leafen.LoginStartAt(event.Request, back); there != "" {
			return event.Redirect(http.StatusFound, there)
		}
	}
	request, err := serviceProvider.MakeAuthenticationRequest(
		config.LoginURL, saml.HTTPRedirectBinding, saml.HTTPPostBinding,
	)
	if err != nil {
		return samlAPIError(event, err, "start-request-build")
	}
	// The way back goes as it is: the binding's address encodes it once, so
	// the IdP reads (and posts back) the path itself.
	destination, err := request.Redirect(relayState, serviceProvider)
	if err != nil {
		return samlAPIError(event, err, "start-redirect-build")
	}
	// The IdP is sent only the way back; the request kept here also holds
	// the place the sign-in started from, for the completion's address.
	kept := samlRelayStateWithPlace(relayState, query.Get("place"))
	if err := storeSAMLAuthenticationRequest(event.App, provider.ID, request.ID, kept, appReturn); err != nil {
		return samlAPIError(event, err, "start-request-write")
	}
	if appReturn.Address == "" {
		leafen.MarkLoginStart(event, back, request.ID)
	}
	return event.Redirect(http.StatusFound, destination.String())
}

// verifiedSAMLResponse is an identity provider's answer that passed every
// check there is of it: its size and shape, the request it answers, its
// signature, audience and times.
type verifiedSAMLResponse struct {
	Context     samlResponseContext
	Config      samlProviderConfig
	Assertion   *saml.Assertion
	AssertionID string
	// ACS is the address it was checked against.
	ACS string
}

// verifySAMLResponse reads and checks what an identity provider posted, or
// says at which step it was refused.
func verifySAMLResponse(event *core.RequestEvent) (verified verifiedSAMLResponse, stage string, err error) {
	if err := event.Request.ParseForm(); err != nil {
		return verified, "acs-form", newSAMLProtocolError(leafen.ErrorCodeSAMLResponseInvalid, "SAML form is invalid")
	}
	decoded, err := preflightSAMLResponse(event.Request.Form.Get("SAMLResponse"))
	if err != nil {
		return verified, "acs-preflight", err
	}
	envelope, err := readSAMLEnvelope(decoded)
	if err != nil {
		return verified, "acs-envelope", err
	}
	if verified.Context, err = resolveSAMLResponseContext(event.App, envelope); err != nil {
		return verified, "acs-correlation", err
	}
	if verified.Context.IDPInitiated {
		if verified.Context.RelayState, err = validateSAMLRelayState(event.Request.Form.Get("RelayState")); err != nil {
			return verified, "acs-relay-state", err
		}
	}
	if verified.Config, err = loadSAMLProviderConfig(event.App, verified.Context.Provider); err != nil {
		return verified, "acs-configuration", err
	}
	serviceProvider, err := newSAMLServiceProvider(event.App, event.Request, verified.Config, true)
	if err != nil {
		return verified, "acs-provider-build", err
	}
	verified.ACS = serviceProvider.AcsURL.String()
	if verified.Assertion, err = parseVerifiedSAMLResponse(serviceProvider, decoded, verified.Context.RequestIDs); err != nil {
		return verified, "acs-signature-validation", err
	}
	verified.AssertionID = envelope.Assertion.ID
	if err := validateVerifiedSAMLAssertion(verified.Assertion, verified.AssertionID); err != nil {
		return verified, "acs-assertion-validation", err
	}
	return verified, "", nil
}

func completeSAMLResponse(event *core.RequestEvent) error {
	asked := samlSignInAsked{}
	verified, stage, err := verifySAMLResponse(event)
	if again, found, readErr := samlReauthAnswered(event); readErr != nil {
		return samlSignInRefused(event, asked, readErr, "acs-request-read")
	} else if found {
		return completeSAMLReauth(event, again, verified, err)
	}
	if err != nil {
		return samlSignInRefused(event, asked, err, stage)
	}
	responseContext := verified.Context
	// dropped read: named in the log line only; unread, accepting it refuses it
	asked.Email, _ = samlAssertionEmail(verified.Assertion, verified.Config.EmailAttribute)
	responseContext.Back = verified.ACS
	code, relayState, err := acceptSAMLAssertion(
		event.App, responseContext, verified.Assertion, verified.AssertionID,
	)
	if err != nil {
		return samlSignInRefused(event, asked, err, "acs-durable-acceptance")
	}
	keepSAMLServiceOrigin(event.App, verified.Config, verified.ACS)
	// A sign-in an app started goes back to that app.
	destination, err := samlCompletionRedirect(relayState, code)
	if responseContext.AppReturn != "" {
		destination, err = leafen.AuthAppReturnDestination(responseContext.AppReturn, "samlCompletion", code)
	}
	if err != nil {
		return samlSignInRefused(event, asked, err, "acs-completion-redirect")
	}
	return event.Redirect(http.StatusSeeOther, destination)
}

func exchangeSAMLCompletion(event *core.RequestEvent) error {
	input := leafen.SAMLExchangeInput{}
	if err := event.BindBody(&input); err != nil {
		return samlSignInRefused(event, samlSignInAsked{}, leafen.BodyRefusal(errSAMLCompletionInvalid, "login completion", err), "exchange-bind")
	}
	// One without its code is told so (api_missing_input.go).
	if strings.TrimSpace(input.Code) == "" {
		return leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeSAMLCompletionInvalid,
			"Check code: the completion code the SAML login page sent back.")
	}
	// One waiting on its person's choice was asked for here first, with none.
	if input.Choice == "" && !leafen.LoginStartedHere(event.Request, strings.TrimSpace(input.Code)) {
		return leafen.RecordRejectedAuthAttempt(event, "", "", leafen.AuthAuditMethodSAMLSignin, leafen.AuthAuditPhaseVerify,
			http.StatusBadRequest, leafen.ErrorCodeSAMLCompletionInvalid, leafen.LoginElsewhere)
	}
	ask, answered, err := samlExchangeAskOf(event, input)
	if answered {
		return err
	}
	response, outcome, err := consumeSAMLCompletion(event.App, ask, leafen.BrowserSessionMetadataFromEvent(event))
	switch {
	case err != nil:
		return samlSignInRefused(event, samlSignInAsked{OwnerID: outcome.OwnerID}, err, "exchange-consume")
	case outcome.Choice != nil:
		return event.JSON(http.StatusAccepted, outcome.Choice)
	case outcome.Joined:
		return event.NoContent(http.StatusNoContent)
	}
	return event.JSON(http.StatusOK, response)
}

func enabledSAMLProvider(app core.App, providerID string) (storedSAMLProvider, error) {
	identifier := strings.TrimSpace(providerID)
	provider, err := loadStoredSAMLProviderByID(app, identifier)
	if errors.Is(err, errSAMLProviderNotFound) {
		// The browser's entry point carries its connection's id — that of the
		// organization that held it before, for a connection moved from one.
		// Provider metadata and IdP callbacks continue to use the provider ID.
		provider, err = loadStoredSAMLProviderByConnection(app, identifier)
	}
	if err != nil {
		return storedSAMLProvider{}, err
	}
	if provider.Enabled != 1 {
		return storedSAMLProvider{}, errSAMLProviderNotFound
	}
	return provider, nil
}

func validateVerifiedSAMLAssertion(assertion *saml.Assertion, assertionID string) error {
	if assertion == nil || assertion.ID == "" || assertion.ID != assertionID || assertion.Subject == nil ||
		len(assertion.Subject.SubjectConfirmations) == 0 || assertion.Conditions == nil {
		return newSAMLProtocolError(leafen.ErrorCodeSAMLResponseInvalid, "verified SAML assertion is incomplete")
	}
	return nil
}

func samlCompletionRedirect(relayState string, code string) (string, error) {
	destination, err := url.Parse(relayState)
	if err != nil {
		return "", err
	}
	query := destination.Query()
	query.Set("samlCompletion", code)
	destination.RawQuery = query.Encode()
	return destination.String(), nil
}

// samlRelayStateWithPlace is the browser's way back with the place its
// sign-in started from — a page, a ?workspace= link — which the completion
// takes on (samlCompletionRedirect) to the sign-in's page
// (web/src/lib/reauthReturnPath.ts), as an OIDC sign-in's return address
// does (internal/app/auth_provider_place.go). The completion comes to the
// address the IdP posts to, the server's public one, so a sign-in started at
// another of its addresses would otherwise lose it with that address's tab
// storage. A place that is no path of this server's pages is left out.
func samlRelayStateWithPlace(relayState, place string) string {
	if place == "" || len(place) > leafen.SAMLMaxRelayStateBytes/2 || strings.HasPrefix(place, "/auth/") ||
		strings.HasPrefix(place, "/api/") {
		return relayState
	}
	if checked, err := validateSAMLRelayState(place); err != nil || checked != place {
		return relayState
	}
	destination, err := url.Parse(relayState)
	if err != nil || destination.Path != "/auth/saml/callback" {
		return relayState
	}
	query := destination.Query()
	query.Set("place", place)
	destination.RawQuery = query.Encode()
	if len(destination.String()) > leafen.SAMLMaxRelayStateBytes {
		return relayState
	}
	return destination.String()
}

// samlAPIError answers a refused step of SAML's own: its settings, its
// metadata, a login's start.
func samlAPIError(event *core.RequestEvent, err error, stage string) error {
	if storageError, ok := leafen.AuthStorageAPIError(event, err, "enterprise_saml", stage); ok {
		return storageError
	}
	failure := samlFailure(err)
	return leafen.APIErrorWithCause(
		event, failure.Status, failure.Code, failure.Message, "enterprise_saml", stage, failure.Code, err,
	)
}

// samlSignInAsked is whom a login that came back from the identity provider
// is for, as far as it was read.
type samlSignInAsked struct{ OwnerID, Email string }

// samlSignInRefused answers a login that came back from the identity
// provider and is refused, and keeps the refusal in the log of logins, as a
// sign-in provider's and a password's is.
func samlSignInRefused(event *core.RequestEvent, asked samlSignInAsked, err error, stage string) error {
	failure := samlFailure(err)
	return leafen.RecordRejectedAuthAttemptWithCause(
		event, asked.OwnerID, asked.Email, leafen.AuthAuditMethodSAMLSignin, leafen.AuthAuditPhaseVerify,
		failure.Status, failure.Code, failure.Message, "enterprise_saml", stage, failure.Code, err,
	)
}

// samlFailure is what a refused step of a SAML login or its settings
// answers. What an account itself is refused for — it is deactivated, at its
// sign-in limit — is said as by every other way in (BrowserSessionFailure).
// One being deleted is gone to every way in, and each says so in its own
// words (internal/app/account_deleting_sign_in.go): here the completion is
// no good and the login starts again.
func samlFailure(err error) leafen.APIFailureSpec {
	failure := leafen.APIFailureSpec{
		Status: http.StatusServiceUnavailable, Code: leafen.ErrorCodeSAMLUnavailable, Message: "Couldn't process the SAML login.",
	}
	say := func(status int, code, message string) leafen.APIFailureSpec {
		failure.Status, failure.Code, failure.Message = status, code, message
		return failure
	}
	var refusal *samlRefusal
	var protocolErr *samlProtocolError
	switch {
	case errors.As(err, &refusal):
		return say(http.StatusBadRequest, refusal.code, refusal.message)
	case errors.Is(err, leafen.ErrSAMLConfigurationInvalid):
		return say(http.StatusBadRequest, leafen.ErrorCodeSAMLConfigurationInvalid, samlSettingsMessage(err))
	case errors.Is(err, errSAMLProviderNotFound):
		return say(http.StatusNotFound, leafen.ErrorCodeSAMLProviderNotFound, "SAML login provider not found.")
	case errors.Is(err, errSAMLAccountCreationOff):
		return say(http.StatusForbidden, leafen.ErrorCodeSAMLAccountCreationOff, "This SSO connection doesn't create accounts at SAML login.")
	case errors.Is(err, errSAMLIdentityDenied):
		return say(http.StatusForbidden, leafen.ErrorCodeSAMLIdentityDenied, "SAML login isn't available for this account.")
	case errors.Is(err, errSAMLCompletionInvalid), errors.Is(err, leafen.ErrAccountBeingDeleted):
		return say(http.StatusBadRequest, leafen.ErrorCodeSAMLCompletionInvalid, samlCompletionMessage(err))
	case errors.Is(err, errSAMLCompletionConsumed):
		return say(http.StatusConflict, leafen.ErrorCodeSAMLCompletionConsumed, "The SAML login completion was already used.")
	case errors.Is(err, leafen.ErrSAMLRequired):
		return say(http.StatusForbidden, leafen.ErrorCodeSAMLRequired, "This account logs in through its company's single sign-on.")
	case errors.Is(err, leafen.ErrAuthProviderChoiceOtherAccount):
		return say(http.StatusConflict, leafen.ErrorCodeAuthProviderChoiceOtherAccount, "Log in to the account that holds this address.")
	case errors.Is(err, leafen.ErrAuthSessionCapacity), errors.Is(err, leafen.ErrAdministratorAccountDisabled):
		// At the limit, its sign-in screen offers to end the least recently used sign-in.
		return leafen.BrowserSessionFailure(err)
	case errors.As(err, &protocolErr):
		return say(http.StatusBadRequest, samlProtocolFailureCode(err), "Couldn't verify the SAML login response.")
	}
	return failure
}

// samlSettingsMessage is refused SAML settings' words.
func samlSettingsMessage(err error) string {
	return leafen.RefusalMessage("Check the SAML settings.", leafen.RefusalReason(err))
}

// samlCompletionMessage is a refused login completion's words: a code that
// is wrong, ran out or is another app's is told the same.
func samlCompletionMessage(err error) string {
	reason := leafen.RefusalReason(err)
	if reason == "" {
		reason = "code isn't one a SAML login here sent back, or it ran out: log in again"
	}
	return leafen.RefusalMessage("Check the SAML login completion.", reason)
}
