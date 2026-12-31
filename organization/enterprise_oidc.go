package organization

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The routes of an SSO connection's OIDC login: its settings, a trial of
// them, and what an address change asks of its provider. The login itself is
// the core's (internal/app/auth_provider_http.go).

func registerEnterpriseOIDCRoutes(event *core.ServeEvent) {
	event.Router.PUT(leafen.APIRoot+"/admin/sso/connections/{connectionId}/oidc", updateOIDCConfiguration)
	event.Router.POST(leafen.APIRoot+"/admin/sso/connections/{connectionId}/oidc/return", setOIDCReturn)
	event.Router.POST(leafen.APIRoot+"/admin/sso/connections/{connectionId}/oidc/trials", beginOIDCTrialRoute)
	event.Router.GET(leafen.APIRoot+"/admin/sso/connections/{connectionId}/oidc/trials/{trialId}", readOIDCTrialRoute)
}

func updateOIDCConfiguration(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	// Which settings the request sent is read beside them: what it left out
	// stays as the login has it (enterprise_oidc_config.go).
	input, sent := leafen.OIDCConfigurationInput{}, oidcSentFields{}
	err := leafen.RereadableRequestBody(event)
	if err == nil {
		err = errors.Join(event.BindBody(&input), event.BindBody(&sent))
	}
	if err != nil {
		return oidcAPIError(event, ssoRefused(leafen.ErrorCodeOIDCConfigurationInvalid,
			leafen.RefusalMessage("Check the OIDC settings.", leafen.BodyRefusalReason("OIDC configuration", err))), "configuration-bind")
	}
	request := oidcRequest{input: input, sent: sent}
	current, next, err := oidcSettingsToSave(event.App, access, request)
	if err != nil {
		return oidcAPIError(event, err, "configuration-read")
	}
	// An issuer given, or turned on, is asked for its settings below and says
	// who logs in from then on: an agent that read what came from outside asks
	// first (internal/app/outside_settings.go).
	if next.Issuer != "" && (next.Issuer != current.Issuer || next.Enabled && current.Enabled != 1) {
		if held, err := leafen.HeldBeforeServerUses(event, next.Issuer); held {
			return err
		}
	}
	// A provider is turned on only once its issuer answers with usable
	// settings, and kept as the provider itself writes it. It answers in its
	// own time; kept after it is the one connection.
	leafen.GiveTurnsBack(event.Request)
	asked := oidcIssuerAsked{typed: next.Issuer}
	if asked.saved, err = leafen.OIDCIssuerToSave(event.Request.Context(), current, next.Issuer, next.Enabled, next.ServerNetwork); err != nil {
		code := leafen.ErrorCodeAuthProviderUnavailable
		if err.Error() == leafen.ErrorCodeAuthProviderResponseInvalid {
			code = leafen.ErrorCodeAuthProviderResponseInvalid
		}
		return leafen.APIError(event, http.StatusUnprocessableEntity, code, "Couldn't find usable OpenID settings at this issuer.")
	}
	// A key's call asks its person only for a change that would be made
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, func(txApp core.App) error {
		_, err := saveOIDCConfiguration(txApp, access, request, asked)
		return err
	}); err != nil {
		return oidcAPIError(event, err, "configuration-write")
	}
	if held, err := leafen.AskBeforeActing(event); held {
		return err
	}
	saved, err := saveOIDCConfiguration(event.App, access, request, asked)
	if err != nil {
		return oidcAPIError(event, err, "configuration-write")
	}
	response := publicOIDCProviderResponse(saved)
	fillOIDCReturn(event, saved.ID, &response)
	return event.JSON(http.StatusOK, response)
}

// oidcReturnAddress is the address the connection's provider sends people
// back to, which its administrators register there: the same before the
// first save as after it.
func oidcReturnAddress(event *core.RequestEvent, connectionID string, provider *leafen.OIDCProviderResponse) string {
	id := leafen.OIDCProviderIDFor(connectionID)
	if provider != nil {
		id = provider.ID
	}
	return leafen.AuthProviderRedirectURI(leafen.AuthProviderReturnOrigin(event), id)
}

// fillOIDCReturn fills in what the administrators see after an address
// change: the return address the provider still has, and whether they said
// the new one is added.
func fillOIDCReturn(event *core.RequestEvent, id string, provider *leafen.OIDCProviderResponse) {
	if provider == nil {
		return
	}
	provider.RegisteredRedirectURI, provider.RedirectAdded = leafen.ProjectKeptReturn(event.App, id, provider.ClientID,
		leafen.AuthProviderRedirectURI(leafen.AuthProviderReturnOrigin(event), id))
}

// setOIDCReturn is an administrator saying the provider has the new return
// address, or taking it back when it refused it.
func setOIDCReturn(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	input := leafen.SAMLServiceReturnInput{}
	if err := event.BindBody(&input); err != nil {
		return oidcAPIError(event, ssoRefused(leafen.ErrorCodeOIDCConfigurationInvalid,
			leafen.RefusalMessage("Check the OIDC settings.", leafen.BodyRefusalReason("redirect URI change", err))), "return-bind")
	}
	provider, err := leafen.OIDCProviderOfConnection(event.App, access.ConnectionID)
	if err != nil {
		return oidcAPIError(event, err, "return-provider")
	}
	current := leafen.AuthProviderRedirectURI(leafen.AuthProviderReturnOrigin(event), provider.ID)
	err = event.App.RunInTransaction(func(txApp core.App) error {
		changed, err := leafen.SetKeptReturnAdded(txApp, provider.ID, current, input.Added)
		if err != nil || !changed {
			return err
		}
		return recordConnectionAudit(txApp, access.ConnectionID, access.PrincipalID,
			"organization.oidc.return_address", "oidc_provider", provider.ID, nil)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return leafen.APIError(event, http.StatusNotFound, leafen.ErrorCodeOIDCNotSetUp, "No earlier redirect URI is kept for this connection's OIDC login.")
	}
	if err != nil {
		return oidcAPIError(event, err, "return-write")
	}
	return getSSOManagementSnapshot(event)
}

func beginOIDCTrialRoute(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	started, err := leafen.BeginOIDCTrial(event, access.ConnectionID)
	if err != nil {
		return oidcAPIError(event, err, "trial-start")
	}
	return event.JSON(http.StatusCreated, started)
}

func readOIDCTrialRoute(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	trial, err := leafen.OIDCTrialOf(event.App, access.ConnectionID, strings.TrimSpace(event.Request.PathValue("trialId")))
	if err != nil {
		return oidcAPIError(event, err, "trial-read")
	}
	return event.JSON(http.StatusOK, trial)
}

func oidcAPIError(event *core.RequestEvent, err error, stage string) error {
	status, code, message := http.StatusServiceUnavailable, leafen.ErrorCodeSAMLUnavailable, "Couldn't change the server's login settings."
	var refusal *samlRefusal
	switch {
	case errors.As(err, &refusal):
		status, code, message = http.StatusBadRequest, refusal.code, refusal.message
	case errors.Is(err, errOIDCAnyoneAdministratorsOnly):
		status, code, message = http.StatusForbidden, leafen.ErrorCodeOIDCAnyoneAdministratorsOnly,
			"An OIDC login that takes whoever its provider vouches for is the server administrators' to set up and change."
	case errors.Is(err, leafen.ErrAuthProviderNotFound):
		status, code, message = http.StatusNotFound, leafen.ErrorCodeOIDCNotSetUp,
			"This connection has no OIDC login with its client secret yet: PUT /admin/sso/connections/{connectionId}/oidc sets it up, on or off."
	case errors.Is(err, leafen.ErrOIDCTrialNotFound):
		status, code, message = http.StatusNotFound, leafen.ErrorCodeOIDCTrialNotFound, "This trial isn't the connection's, or it ran out: start another."
	case errors.Is(err, leafen.ErrAuthProviderResponseInvalid):
		status, code, message = http.StatusUnprocessableEntity, leafen.ErrorCodeAuthProviderResponseInvalid,
			"Couldn't find usable OpenID settings at this issuer."
	case errors.Is(err, leafen.ErrAuthProviderUnavailable):
		status, code, message = http.StatusServiceUnavailable, leafen.ErrorCodeAuthProviderUnavailable, "Couldn't connect to the login provider."
	}
	return leafen.APIErrorWithCause(event, status, code, message, "enterprise_oidc", stage, code, err)
}
