package organization

import (
	"errors"
	"net/http"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func registerEnterpriseDLPRoutes(event *core.ServeEvent) {
	event.Router.GET(leafen.APIRoot+"/organizations/{organizationId}/dlp", getDLPPolicy)
	event.Router.PUT(leafen.APIRoot+"/organizations/{organizationId}/dlp", updateDLPPolicy).
		Bind(leafen.RouteBodyLimit(leafen.DLPMaxBodyBytes))
}

// getDLPPolicy answers the policy to whoever manages it, and to a
// compliance admin, who reads its rules without changing them: a refusal
// names a rule, and someone looking into one finds which.
func getDLPPolicy(event *core.RequestEvent) error {
	authorization, ok := authorizeDLP(event, true)
	if !ok {
		return nil
	}
	policy := leafen.DLPPolicyResponse{}
	if err := leafen.RunReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) (err error) {
		policy, err = loadOrganizationDLPPolicy(txApp, authorization.OrganizationID)
		if err == nil && policy.Enabled && policy.BlockPublicSharing {
			policy.PublicContentKept, err = leafen.PublicContentKeptByDLP(txApp, authorization.OrganizationID)
		}
		return err
	}); err != nil {
		return dlpManagementError(event, err, "policy-read")
	}
	return event.JSON(http.StatusOK, policy)
}

func updateDLPPolicy(event *core.RequestEvent) error {
	authorization, ok := authorizeDLP(event, false)
	if !ok {
		return nil
	}
	input := leafen.DLPPolicyInput{}
	if err := event.BindBody(&input); err != nil {
		return dlpManagementError(event, leafen.BodyRefusal(leafen.ErrDLPPolicyInvalid, "DLP policy", err), "policy-bind")
	}
	// A key's call asks its person only for a change that would be made
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, func(txApp core.App) error {
		change, err := saveOrganizationDLPPolicy(txApp, authorization, input)
		leafen.SayPublicContentOpened(event, change.PublicContentOpened)
		return err
	}); err != nil {
		return dlpManagementError(event, err, "policy-write")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	policy, err := saveOrganizationDLPPolicy(event.App, authorization, input)
	if err != nil {
		return dlpManagementError(event, err, "policy-write")
	}
	return event.JSON(http.StatusOK, policy)
}

// authorizeDLP admits who manages the policy and, to read it, a compliance
// admin; a member who is neither is told both roles read it.
func authorizeDLP(event *core.RequestEvent, read bool) (leafen.OrganizationAuthorization, bool) {
	user, ok := leafen.AuthenticatedUser(event)
	if !ok {
		_ = leafen.APIError(event, http.StatusUnauthorized, leafen.ErrorCodeUnauthorized, "Login required.")
		return leafen.OrganizationAuthorization{}, false
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	authorization, err := leafen.AuthorizeOrganization(event.App, user.Id, organizationID, leafen.PermissionOrganizationSecurityAdmin)
	if read && leafen.IsPermissionDenied(err) {
		var compliance error
		authorization, compliance = leafen.AuthorizeOrganization(event.App, user.Id, organizationID, leafen.PermissionOrganizationAuditLog)
		if leafen.IsPermissionDenied(compliance) {
			err = errors.Join(err, compliance)
		} else {
			err = compliance
		}
	}
	if leafen.IsPermissionDenied(err) {
		_ = leafen.OrganizationRefused(event, err)
		return leafen.OrganizationAuthorization{}, false
	}
	if err != nil {
		_ = leafen.APIErrorWithCause(
			event, http.StatusInternalServerError, leafen.ErrorCodeOrganizationAuthorityInvalid,
			"Couldn't check organization permission.", "enterprise_dlp", "management-authorization",
			leafen.ErrorCodeOrganizationAuthorityInvalid, err,
		)
		return leafen.OrganizationAuthorization{}, false
	}
	return authorization, true
}

func dlpManagementError(event *core.RequestEvent, err error, stage string) error {
	if storageError, ok := leafen.DLPStorageAPIError(event, err, stage); ok {
		return storageError
	}
	status := http.StatusServiceUnavailable
	code := leafen.ErrorCodeDLPUnavailable
	message := "Couldn't process the DLP policy."
	if errors.Is(err, leafen.ErrDLPPolicyInvalid) {
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeDLPPolicyInvalid,
			leafen.RefusalMessage("Check the DLP policy.", leafen.RefusalReason(err))
	} else if leafen.IsPermissionDenied(err) {
		status, code, message = leafen.OrganizationRefusal(err)
	}
	return leafen.APIErrorWithCause(event, status, code, message, "enterprise_dlp", stage, code, err)
}
