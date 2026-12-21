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
	input := leafen.SAMLConfigurationInput{}
	if err := event.BindBody(&input); err != nil {
		return samlAPIError(event, leafen.BodyRefusal(leafen.ErrSAMLConfigurationInvalid, "SAML configuration", err), "configuration-bind")
	}
	// A key's call asks its person only for a change that would be made
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, func(txApp core.App) error {
		_, err := saveSAMLConfiguration(txApp, access, input)
		return err
	}); err != nil {
		return samlAPIError(event, err, "configuration-write")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	response, err := saveSAMLConfiguration(event.App, access, input)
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

func completeSAMLResponse(event *core.RequestEvent) error {
	if err := event.Request.ParseForm(); err != nil {
		return samlAPIError(event, newSAMLProtocolError(leafen.ErrorCodeSAMLResponseInvalid, "SAML form is invalid"), "acs-form")
	}
	decoded, err := preflightSAMLResponse(event.Request.Form.Get("SAMLResponse"))
	if err != nil {
		return samlAPIError(event, err, "acs-preflight")
	}
	envelope, err := readSAMLEnvelope(decoded)
	if err != nil {
		return samlAPIError(event, err, "acs-envelope")
	}
	responseContext, err := resolveSAMLResponseContext(event.App, envelope)
	if err != nil {
		return samlAPIError(event, err, "acs-correlation")
	}
	if responseContext.IDPInitiated {
		responseContext.RelayState, err = validateSAMLRelayState(event.Request.Form.Get("RelayState"))
		if err != nil {
			return samlAPIError(event, err, "acs-relay-state")
		}
	}
	config, err := loadSAMLProviderConfig(event.App, responseContext.Provider)
	if err != nil {
		return samlAPIError(event, err, "acs-configuration")
	}
	serviceProvider, err := newSAMLServiceProvider(event.App, event.Request, config, true)
	if err != nil {
		return samlAPIError(event, err, "acs-provider-build")
	}
	assertion, err := parseVerifiedSAMLResponse(serviceProvider, decoded, responseContext.RequestIDs)
	if err != nil {
		return samlAPIError(event, err, "acs-signature-validation")
	}
	if err := validateVerifiedSAMLAssertion(assertion, envelope.Assertion.ID); err != nil {
		return samlAPIError(event, err, "acs-assertion-validation")
	}
	responseContext.Back = serviceProvider.AcsURL.String()
	code, relayState, err := acceptSAMLAssertion(
		event.App, responseContext, assertion, envelope.Assertion.ID,
	)
	if err != nil {
		return samlAPIError(event, err, "acs-durable-acceptance")
	}
	keepSAMLServiceOrigin(event.App, config, serviceProvider.AcsURL.String())
	// A sign-in an app started goes back to that app.
	destination, err := samlCompletionRedirect(relayState, code)
	if responseContext.AppReturn != "" {
		destination, err = leafen.AuthAppReturnDestination(responseContext.AppReturn, "samlCompletion", code)
	}
	if err != nil {
		return samlAPIError(event, err, "acs-completion-redirect")
	}
	return event.Redirect(http.StatusSeeOther, destination)
}

func exchangeSAMLCompletion(event *core.RequestEvent) error {
	input := leafen.SAMLExchangeInput{}
	if err := event.BindBody(&input); err != nil {
		return samlAPIError(event, leafen.BodyRefusal(errSAMLCompletionInvalid, "login completion", err), "exchange-bind")
	}
	// One without its code is told so (api_missing_input.go).
	if strings.TrimSpace(input.Code) == "" {
		return leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeSAMLCompletionInvalid,
			"Check code: the completion code the SAML login page sent back.")
	}
	// One waiting on its person's choice was asked for here first, with none.
	if input.Choice == "" && !leafen.LoginStartedHere(event.Request, strings.TrimSpace(input.Code)) {
		return leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeSAMLCompletionInvalid, leafen.LoginElsewhere)
	}
	ask, answered, err := samlExchangeAskOf(event, input)
	if answered {
		return err
	}
	response, choice, joined, err := consumeSAMLCompletion(event.App, ask, leafen.BrowserSessionMetadataFromEvent(event))
	switch {
	case err != nil:
		return samlAPIError(event, err, "exchange-consume")
	case choice != nil:
		return event.JSON(http.StatusAccepted, choice)
	case joined:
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

func samlAPIError(event *core.RequestEvent, err error, stage string) error {
	if storageError, ok := leafen.AuthStorageAPIError(event, err, "enterprise_saml", stage); ok {
		return storageError
	}
	status := http.StatusServiceUnavailable
	code := leafen.ErrorCodeSAMLUnavailable
	message := "Couldn't process the SAML login."
	var refusal *samlRefusal
	switch {
	case errors.As(err, &refusal):
		status, code, message = http.StatusBadRequest, refusal.code, refusal.message
	case errors.Is(err, leafen.ErrSAMLConfigurationInvalid):
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeSAMLConfigurationInvalid, samlSettingsMessage(err)
	case errors.Is(err, errSAMLProviderNotFound):
		status, code, message = http.StatusNotFound, leafen.ErrorCodeSAMLProviderNotFound, "SAML login provider not found."
	case errors.Is(err, errSAMLAccountCreationOff):
		status, code, message = http.StatusForbidden, leafen.ErrorCodeSAMLAccountCreationOff, "This SSO connection doesn't create accounts at SAML login."
	case errors.Is(err, errSAMLIdentityDenied):
		status, code, message = http.StatusForbidden, leafen.ErrorCodeSAMLIdentityDenied, "SAML login isn't available for this account."
	case errors.Is(err, errSAMLCompletionInvalid):
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeSAMLCompletionInvalid, samlCompletionMessage(err)
	case errors.Is(err, errSAMLCompletionConsumed):
		status, code, message = http.StatusConflict, leafen.ErrorCodeSAMLCompletionConsumed, "The SAML login completion was already used."
	case errors.Is(err, leafen.ErrSAMLRequired):
		status, code, message = http.StatusForbidden, leafen.ErrorCodeSAMLRequired, "This account logs in through its company's single sign-on."
	case errors.Is(err, leafen.ErrAuthProviderChoiceOtherAccount):
		status, code, message = http.StatusConflict, leafen.ErrorCodeAuthProviderChoiceOtherAccount, "Log in to the account that holds this address."
	default:
		var protocolErr *samlProtocolError
		if protocolCode := samlProtocolFailureCode(err); errors.As(err, &protocolErr) {
			status, code, message = http.StatusBadRequest, protocolCode, "Couldn't verify the SAML login response."
		}
	}
	return leafen.APIErrorWithCause(
		event, status, code, message, "enterprise_saml", stage, code, err,
	)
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
