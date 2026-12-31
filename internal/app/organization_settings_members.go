package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// errOrganizationMemberOwnsWorkspaces is a member removed or made a guest
// who owns workspaces of the organization still, with no other owner.
var errOrganizationMemberOwnsWorkspaces = organizationSettingsRefused(
	"the member owns workspaces of the organization: pass them to someone else first")

// refuseOrganizationMemberOwningAlone refuses to take out of the
// organization the owner a workspace names while no one else owns it; a
// workspace with another owner passes to them instead, as an owner's
// removal from it does (passWorkspaceFromLeavingOwner).
func refuseOrganizationMemberOwningAlone(app core.App, authorization organizationAuthorization, userID string) error {
	var owned int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_workspaces}} [[workspace]]
		WHERE [[organization]]={:organizationId} AND [[workspace_owner]]={:userId} AND [[deletion_job_id]]=''
			AND ` + workspaceOwnedAloneSQL("[[workspace]]")).Bind(dbx.Params{
		"organizationId": authorization.OrganizationID, "userId": userID,
	}).Row(&owned); err != nil {
		return err
	}
	if owned > 0 {
		return errOrganizationMemberOwnsWorkspaces
	}
	return nil
}

func mutateOrganizationMember(
	app core.App, authorization organizationAuthorization,
	input organizationSettingsMutationInput, byCompany bool,
) ([]organizationSettingsMember, string, []string, error) {
	target, err := app.FindRecordById(organizationMembershipsCollection, strings.TrimSpace(input.TargetID))
	if err != nil || target.GetString("organization") != authorization.OrganizationID {
		return nil, "", nil, errors.Join(organizationSettingsRefused("targetId names no member of this organization; its settings list the members"), err)
	}
	targetRole := target.GetString("role")
	targetStatus := target.GetString("status")
	if !validOrganizationRole(targetRole) ||
		(targetRole == organizationRoleOwner) != (target.GetString("user") == authorization.OwnerID) {
		return nil, "", nil, errors.New(errorCodeOrganizationSettingsStateInvalid)
	}
	targetAdminRoles, err := loadOrganizationMemberAdminRoles(app, authorization.OrganizationID, target.GetString("user"), targetRole)
	if err != nil {
		return nil, "", nil, err
	}
	if input.Action != organizationSettingsActionOwnerTransfer &&
		(target.GetString("user") == authorization.PrincipalID ||
			!organizationSettingsCanManageTarget(authorization, targetRole, targetAdminRoles)) {
		return nil, "", nil, permissionDenied()
	}
	var revocations []string
	switch input.Action {
	case organizationSettingsActionMemberDeactivate:
		// The durable deactivated state remains readable and can be explicitly reactivated.
		if targetStatus != organizationMemberStatusDeactivated {
			target.Set("status", organizationMemberStatusDeactivated)
			if err := app.Save(target); err != nil {
				return nil, "", nil, err
			}
		}
	case organizationSettingsActionMemberReactivate:
		if targetStatus != organizationMemberStatusActive {
			target.Set("status", organizationMemberStatusActive)
			if err := app.Save(target); err != nil {
				return nil, "", nil, err
			}
		}
	case organizationSettingsActionMemberRole:
		role := strings.ToLower(strings.TrimSpace(input.Value))
		if !validOrganizationSettingsAssignableRole(role) {
			return nil, "", nil, organizationSettingsRefused("value is the role to give, %s or %s", organizationRoleMember, organizationRoleGuest)
		}
		if targetStatus != organizationMemberStatusActive {
			return nil, "", nil, organizationSettingsRefused("the member is deactivated: reactivate them before changing their role")
		}
		if targetRole != role {
			if role == organizationRoleGuest {
				if revocations, err = takeOrganizationMemberOutOfWorkspaces(app, authorization, target.GetString("user"), workspaceLeftDemoted); err != nil {
					return nil, "", nil, err
				}
				// Made a guest by an administrator's word, not by a page shared with them (guest_words.go):
				// someone from outside, whose organization it may be, says it of no one.
				if byCompany {
					if _, err := keepGuestWord(app, authorization.OrganizationID, target.GetString("user"), authorization.PrincipalID, time.Now().UTC().UnixMilli()); err != nil {
						return nil, "", nil, err
					}
				}
			}
			target.Set("role", role)
			if err := app.Save(target); err != nil {
				return nil, "", nil, err
			}
		}
	case organizationSettingsActionMemberRemove:
		if err := refuseOrganizationMemberOwningAlone(app, authorization, target.GetString("user")); err != nil {
			return nil, "", nil, err
		}
		if revocations, err = clearOrganizationPlaces(app, authorization, target.GetString("user")); err != nil {
			return nil, "", nil, err
		}
		if err := app.Delete(target); err != nil {
			return nil, "", nil, err
		}
		return []organizationSettingsMember{}, target.Id, revocations, nil
	case organizationSettingsActionOwnerTransfer:
		if authorization.Role != organizationRoleOwner || targetRole == organizationRoleOwner ||
			targetStatus != organizationMemberStatusActive || target.GetString("user") == authorization.PrincipalID {
			return nil, "", nil, organizationSettingsRefused("the organization passes from its owner to another active member")
		}
		previous, err := app.FindFirstRecordByFilter(
			organizationMembershipsCollection,
			"organization = {:organization} && user = {:user}",
			dbx.Params{"organization": authorization.OrganizationID, "user": authorization.PrincipalID},
		)
		if err != nil {
			return nil, "", nil, err
		}
		// The previous owner stays a member who manages people, as the admin
		// they became before admin roles; the new owner needs no admin role.
		previous.Set("role", organizationRoleMember)
		target.Set("role", organizationRoleOwner)
		if err := app.Save(previous); err != nil {
			return nil, "", nil, err
		}
		if err := addOrganizationAdminRole(
			app, authorization.OrganizationID, authorization.PrincipalID, organizationAdminRolePeople, authorization.PrincipalID,
		); err != nil {
			return nil, "", nil, err
		}
		if err := app.Save(target); err != nil {
			return nil, "", nil, err
		}
		organization, err := app.FindRecordById(organizationsCollection, authorization.OrganizationID)
		if err != nil {
			return nil, "", nil, err
		}
		organization.Set("owner", target.GetString("user"))
		if err := app.Save(organization); err != nil {
			return nil, "", nil, err
		}
		if err := keepOrganizationPassedOn(context.Background(), app, authorization.OrganizationID); err != nil {
			return nil, "", nil, err
		}
	case organizationSettingsActionAdminRoleAdd, organizationSettingsActionAdminRoleRemove:
		// The owner gives admin roles to active members, never to a guest —
		// with the organization module, which keeps them.
		role := strings.ToLower(strings.TrimSpace(input.Value))
		if organizationPolicy.AdminRoles == nil || authorization.Role != organizationRoleOwner || !validOrganizationAdminRole(role) ||
			targetRole != organizationRoleMember || targetStatus != organizationMemberStatusActive {
			return nil, "", nil, organizationSettingsRefused("the owner gives an admin role (%s) to an active member, never a guest",
				strings.Join(organizationAdminRoles, ", "))
		}
		if input.Action == organizationSettingsActionAdminRoleAdd {
			err = addOrganizationAdminRole(app, authorization.OrganizationID, target.GetString("user"), role, authorization.PrincipalID)
		} else {
			err = removeOrganizationAdminRole(app, authorization.OrganizationID, target.GetString("user"), role)
		}
		if err != nil {
			return nil, "", nil, err
		}
	default:
		return nil, "", nil, organizationSettingsRefused("action %q isn't a member change", input.Action)
	}
	members, err := loadOrganizationSettingsMembersByIDs(app, authorization, []string{target.Id})
	return members, "", revocations, err
}

// takeOrganizationMemberOutOfWorkspaces takes a person turned guest, or
// removed, out of the organization's workspaces, as a guest is in none: each
// membership goes as a workspace owner's removal of it does, the workspace's
// rooms invalidated by the jobs it returns, while the pages shared with them
// stay shared, those its page rules name one turned guest on too
// (workspace_left_members.go). A workspace they own alone keeps them a member until it passes
// to someone else; one with another owner passes to them.
func takeOrganizationMemberOutOfWorkspaces(app core.App, authorization organizationAuthorization, userID, way string) ([]string, error) {
	if err := refuseOrganizationMemberOwningAlone(app, authorization, userID); err != nil {
		return nil, err
	}
	// The workspaces they name pass to their other owners as they go (passWorkspaceFromLeavingOwner).
	workspaceIDs := []string{}
	if err := app.DB().NewQuery(`SELECT [[membership]].[[workspace_id]] FROM {{leafen_workspace_memberships}} AS [[membership]]
		JOIN {{leafen_workspaces}} AS [[workspace]] ON [[workspace]].[[id]]=[[membership]].[[workspace_id]]
		WHERE [[workspace]].[[organization]]={:organizationId} AND [[membership]].[[user_id]]={:userId}
			AND [[membership]].[[role]]={:role}
		UNION SELECT [[id]] FROM {{leafen_workspaces}}
		WHERE [[organization]]={:organizationId} AND [[workspace_owner]]={:userId} AND [[deletion_job_id]]=''
		ORDER BY 1`).Bind(dbx.Params{
		"organizationId": authorization.OrganizationID, "userId": userID, "role": workspaceRoleMember,
	}).Column(&workspaceIDs); err != nil {
		return nil, err
	}
	jobs := []string{}
	for _, workspaceID := range workspaceIDs {
		admission, err := revokeWorkspaceMembershipInTransaction(app, authorization.PrincipalID, workspaceID, userID, way)
		if err != nil {
			return nil, err
		}
		if admission.Job.ID != "" {
			jobs = append(jobs, admission.Job.ID)
		}
	}
	return jobs, nil
}

// validOrganizationSettingsAssignableRole is a member or a guest; the owner
// uses the transfer lifecycle and admin roles their own actions.
func validOrganizationSettingsAssignableRole(role string) bool {
	return role == organizationRoleMember || role == organizationRoleGuest
}

// loadOrganizationMemberAdminRoles is one person's admin roles.
func loadOrganizationMemberAdminRoles(app core.App, organizationID, userID, role string) ([]string, error) {
	assigned, err := loadOrganizationAdminRoles(app, userID, []string{organizationID})
	if err != nil {
		return nil, err
	}
	return effectiveOrganizationAdminRoles(role, assigned[organizationID]), nil
}

// organizationMemberTwoStepSQL says whether a member has turned 2-step
// verification on (a confirmed authenticator, as accountTwoStepOn reads it),
// for the organization's people list: its administrators see who has, as the
// sign-in rule may ask it of them, and the server's user list says it too.
const organizationMemberTwoStepSQL = `EXISTS(SELECT 1 FROM {{leafen_auth_mfa_factors}} [[factor]]
			WHERE [[factor]].[[owner_id]]=[[membership]].[[user]] AND [[factor]].[[verified_at]]>0) AS [[two_step]]`

// loadOrganizationSettingsMembersByIDs reads the members ids name, as the
// settings list them, in the order ids gives (a window's order).
func loadOrganizationSettingsMembersByIDs(
	app core.App, authorization organizationAuthorization, ids []string,
) ([]organizationSettingsMember, error) {
	if len(ids) == 0 {
		return []organizationSettingsMember{}, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"organizationId": authorization.OrganizationID, "ids": string(encoded)}
	rows := []storedOrganizationSettingsMember{}
	err = app.DB().NewQuery(`SELECT [[membership]].[[id]], [[membership]].[[user]] AS [[user_id]],
		[[user]].[[name]] AS [[display_name]], [[user]].[[email]], [[user]].[[profile_avatar]] AS [[avatar]],
		[[membership]].[[role]], [[membership]].[[status]], [[membership]].[[created]] AS [[created_at]],
		[[membership]].[[updated]] AS [[updated_at]], EXISTS(SELECT 1 FROM {{leafen_workspaces}} [[workspace]]
			WHERE [[workspace]].[[organization]]=[[membership]].[[organization]]
				AND [[workspace]].[[workspace_owner]]=[[membership]].[[user]]
				AND [[workspace]].[[deletion_job_id]]='' AND ` + workspaceOwnedAloneSQL("[[workspace]]") + `) AS [[owns_content]], ` + organizationMemberTwoStepSQL + `,
			NOT ` + accountMayActSQL("[[membership]].[[user]]") + ` AS [[suspended]]
		FROM {{leafen_organization_memberships}} [[membership]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user]]
		WHERE [[membership]].[[organization]]={:organizationId}
			AND [[membership]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).Bind(params).All(&rows)
	if errors.Is(err, sql.ErrNoRows) {
		return []organizationSettingsMember{}, nil
	}
	if err != nil {
		return nil, err
	}
	adminRoles, err := loadOrganizationMembersAdminRoles(app, authorization.OrganizationID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]storedOrganizationSettingsMember, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	members := make([]organizationSettingsMember, 0, len(rows))
	for _, id := range ids {
		row, found := byID[id]
		if !found {
			continue
		}
		member := organizationSettingsMember{
			ID: row.ID, UserID: row.UserID, DisplayName: row.DisplayName, Email: row.Email,
			Avatar: row.Avatar, Role: row.Role, Status: row.Status,
			AdminRoles:                  effectiveOrganizationAdminRoles(row.Role, adminRoles[row.UserID].all()),
			GroupAdminRoles:             adminRoles[row.UserID].byGroupAlone(row.Role),
			RequiresContentReassignment: row.OwnsContent == 1, TwoStep: row.TwoStep == 1, Suspended: row.Suspended,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		applyOrganizationSettingsMemberCapabilities(&member, authorization)
		members = append(members, member)
	}
	return members, nil
}
