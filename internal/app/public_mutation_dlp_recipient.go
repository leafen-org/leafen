package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// enforcePublicMutationDLP checks a page's sharing change against its
// organization's DLP policy. Blocking external sharing keeps pages from
// people outside the organization, as the setting says: a share with one of
// its members — given directly, raised, or granted on their access request —
// goes through, as do shares with the workspace's groups and the apps it
// installed (2026-12-02: every share with a member was refused, and a
// member's access request couldn't be approved, while the policy was on).
func enforcePublicMutationDLP(app core.App, authorization pageAuthorization, input publicMutationInput, action string) error {
	organizationID := authorization.Workspace.Organization.OrganizationID
	if action == dlpOutboundExternalSharing {
		principalType, principalID := input.PrincipalType, input.PrincipalID
		if input.Action == publicMutationActionUpdatePermission {
			permission, err := loadPublicMutationPermission(app, storedPublicMutationState{
				WorkspaceID: authorization.Workspace.WorkspaceID, PageID: authorization.Page.Id,
			}, input.PermissionID)
			if errors.Is(err, sql.ErrNoRows) {
				return errPublicMutationNoSuchShare
			}
			if err != nil {
				return err
			}
			principalType, principalID = permission.PrincipalType, permission.PrincipalID
		}
		inside, err := sharePrincipalInsideOrganization(app, organizationID, authorization.Workspace.WorkspaceID, principalType, principalID)
		if err != nil || inside {
			return err
		}
	}
	return enforceOrganizationDLPOutbound(app, organizationID, action)
}

// sharePrincipalInsideOrganization reports whether a share's principal is
// inside the organization: an active member of it who isn't a guest — named
// directly, or by an address one of them verified — a group or the whole
// workspace, or an app the workspace installed. A guest and an address no
// member verified are outside.
func sharePrincipalInsideOrganization(app core.App, organizationID, workspaceID, principalType, principalID string) (bool, error) {
	userID := principalID
	switch principalType {
	case publicMutationPrincipalUser:
	case publicMutationPrincipalEmail:
		var err error
		if userID, err = sharingSecurityEmailMember(app, organizationID, workspaceID, principalID); err != nil || userID == "" {
			return false, err
		}
	default:
		return true, nil
	}
	membership, err := authorizeOrganization(app, userID, organizationID, permissionOrganizationActive)
	if err == nil {
		return membership.Role != organizationRoleGuest, nil
	}
	if !isPermissionDenied(err) {
		return false, err
	}
	var installed bool
	err = app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}}
			WHERE [[workspace_id]]={:workspaceId} AND [[user_id]]={:userId} AND [[removed_at]]=0)
	`).Bind(dbx.Params{"workspaceId": workspaceID, "userId": userID}).Row(&installed)
	return installed, err
}
