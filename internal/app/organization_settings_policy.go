package app

import (
	"errors"
	"fmt"
)

var errOrganizationSettingsInvalid = errors.New(errorCodeOrganizationSettingsInvalid)

// The settings moved since they were read: a change sent at a revision
// they've left, or a snapshot's next page after a change. Each says where
// they are read again (organizationSettingsError); one code answers both.
var (
	errOrganizationSettingsMoved      = errors.New(errorCodeOrganizationSettingsConflict)
	errOrganizationSettingsPagesMoved = fmt.Errorf("%w: pages", errOrganizationSettingsMoved)
)

func organizationSettingsRequirement(action string) (organizationPermissionRequirement, error) {
	switch action {
	case organizationSettingsActionGroupCreate,
		organizationSettingsActionGroupUpdate,
		organizationSettingsActionGroupDelete,
		organizationSettingsActionGroupMemberAdd,
		organizationSettingsActionGroupMemberRemove,
		organizationSettingsActionMemberDeactivate,
		organizationSettingsActionMemberReactivate,
		organizationSettingsActionMemberRemove:
		return permissionOrganizationPeopleAdmin, nil
	// Workspace creation is Identity's, beside the verified domains it
	// applies to (organization_workspace_creation.go).
	case organizationSettingsActionWorkspaceCreationPolicy:
		return permissionOrganizationIdentityAdmin, nil
	// How long the updates feed is kept is the audit log's people's
	// (activity_retention.go).
	case organizationSettingsActionFeedRetention:
		return permissionOrganizationAuditLog, nil
	// How long page analytics are kept is the owner's: a shorter time deletes
	// what is past it, and an analytics viewer views.
	case organizationSettingsActionAnalyticsRetention,
		organizationSettingsActionMemberRole,
		organizationSettingsActionRename,
		organizationSettingsActionOwnerTransfer,
		organizationSettingsActionAdminRoleAdd,
		organizationSettingsActionAdminRoleRemove,
		organizationSettingsActionAdminGroupAdd,
		organizationSettingsActionAdminGroupRemove:
		return permissionOrganizationOwner, nil
	default:
		return permissionOrganizationActive, errOrganizationSettingsInvalid
	}
}

// organizationSettingsCanManageTarget: the owner manages everyone else; a
// people admin manages members without admin roles, and guests.
func organizationSettingsCanManageTarget(
	authorization organizationAuthorization, targetRole string, targetAdminRoles []string,
) bool {
	if authorization.Role == organizationRoleOwner {
		return targetRole != organizationRoleOwner
	}
	return authorization.allows(permissionOrganizationPeopleAdmin) &&
		((targetRole == organizationRoleMember && len(targetAdminRoles) == 0) || targetRole == organizationRoleGuest)
}

func applyOrganizationSettingsMemberCapabilities(
	member *organizationSettingsMember, authorization organizationAuthorization,
) {
	isSelf := member.UserID == authorization.PrincipalID
	isOwner := member.UserID == authorization.OwnerID || member.Role == organizationRoleOwner
	member.CanManageLifecycle = !isSelf && !isOwner &&
		organizationSettingsCanManageTarget(authorization, member.Role, member.AdminRoles)
	member.CanManageRole = !isSelf && !isOwner && member.Status == organizationMemberStatusActive &&
		authorization.Role == organizationRoleOwner
	// Admin roles are the organization module's to give.
	member.CanManageAdminRoles = member.CanManageRole && member.Role == organizationRoleMember &&
		organizationPolicy.AdminRoles != nil
	member.CanTransferOwnership = member.CanManageRole
}
