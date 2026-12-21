package organization

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func registerEnterpriseSCIMRoutes(event *core.ServeEvent, operations *scimOperationRunner) {
	takeSCIMTextValues()
	serveProtocol := func(request *core.RequestEvent) error {
		return serveEnterpriseSCIM(request, operations)
	}
	event.Router.PUT(leafen.APIRoot+"/admin/sso/connections/{connectionId}/scim", updateSCIMConfiguration).
		Bind(leafen.RouteBodyLimit(leafen.SCIMMaxBodyBytes))
	event.Router.POST(leafen.APIRoot+"/admin/sso/connections/{connectionId}/scim/tokens", createSCIMTokenRoute).
		Bind(leafen.RouteBodyLimit(leafen.SCIMMaxBodyBytes))
	event.Router.DELETE(leafen.APIRoot+"/admin/sso/connections/{connectionId}/scim/tokens/{tokenId}", revokeSCIMTokenRoute)
	event.Router.GET(leafen.APIRoot+"/scim/v2/{path...}", serveProtocol)
	event.Router.POST(leafen.APIRoot+"/scim/v2/{path...}", serveProtocol).
		Bind(leafen.RouteBodyLimit(leafen.SCIMMaxBodyBytes))
	event.Router.PUT(leafen.APIRoot+"/scim/v2/{path...}", serveProtocol).
		Bind(leafen.RouteBodyLimit(leafen.SCIMMaxBodyBytes))
	event.Router.PATCH(leafen.APIRoot+"/scim/v2/{path...}", serveProtocol).
		Bind(leafen.RouteBodyLimit(leafen.SCIMMaxBodyBytes))
	event.Router.DELETE(leafen.APIRoot+"/scim/v2/{path...}", serveProtocol)
}

func updateSCIMConfiguration(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	input := leafen.SCIMConfigurationInput{}
	if err := event.BindBody(&input); err != nil {
		return scimManagementError(event, leafen.BodyRefusal(errConnectionDomainNotVerified, "SCIM configuration", err), "configuration-bind")
	}
	// A key's call asks its person only for a change that would be made
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, func(txApp core.App) error {
		_, err := saveSCIMConfiguration(txApp, access, input)
		return err
	}); err != nil {
		return scimManagementError(event, err, "configuration-write")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	response, err := saveSCIMConfiguration(event.App, access, input)
	if err != nil {
		return scimManagementError(event, err, "configuration-write")
	}
	return event.JSON(http.StatusOK, response)
}

func createSCIMTokenRoute(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	input := leafen.SCIMTokenCreateInput{}
	if err := event.BindBody(&input); err != nil {
		return scimManagementError(event, leafen.BodyRefusal(errConnectionDomainNotVerified, "SCIM token", err), "token-bind")
	}
	response, err := createSCIMToken(event.App, access, input)
	if err != nil {
		return scimManagementError(event, err, "token-create")
	}
	return event.JSON(http.StatusCreated, response)
}

func revokeSCIMTokenRoute(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	tokenID := strings.TrimSpace(event.Request.PathValue("tokenId"))
	revoke := func(txApp core.App) error { return revokeSCIMToken(txApp, access, tokenID) }
	// The identity provider holding it is shut out at once, as the screen's
	// confirmation says: a key's call asks its person once it would be revoked.
	err := leafen.RehearseBeforeAsking(event, revoke)
	if err == nil {
		if asked, askErr := leafen.AskBeforeActing(event); asked {
			return askErr
		}
		err = revoke(event.App)
	}
	if err != nil {
		return scimManagementError(event, err, "token-revoke")
	}
	return event.NoContent(http.StatusNoContent)
}

func scimManagementError(event *core.RequestEvent, err error, stage string) error {
	status := http.StatusServiceUnavailable
	code := leafen.ErrorCodeSCIMUnavailable
	message := "Couldn't process the SCIM settings."
	switch {
	case errors.Is(err, errConnectionDomainNotVerified):
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeSCIMConfigurationInvalid,
			leafen.RefusalMessage("Check the SCIM settings.", leafen.RefusalReason(err))
	case errors.Is(err, sql.ErrNoRows):
		status, code, message = http.StatusNotFound, leafen.ErrorCodeSCIMTokenNotFound, "SCIM token not found."
	}
	return leafen.APIErrorWithCause(event, status, code, message, "enterprise_scim", stage, code, err)
}
