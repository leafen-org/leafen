package organization

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	leafen "leafen.org/leafen/internal/app"
)

// "워크스페이스 생성" in Identity → domain management, which lets an
// organization "사용자별 새 워크스페이스 생성 가능 여부 사용자 지정하기": the
// people with emails on the server's verified domains who are its members,
// or whose domain's single sign-on newcomers it lands in one of its
// workspaces (internal/app/sso_arrivals.go), create new workspaces only if
// it lets them; otherwise only its owners and admins may, the default.
// Leafen keeps the choice in the organization's workspace creation policy.
// A server administrator may always create workspaces.

// authorizeDomainWorkspaceCreation refuses someone a new workspace when an
// organization whose rule reaches them keeps workspace creation to its
// owners and admins (members with an admin role) and they are neither.
func domainWorkspaceCreation(app core.App, user *core.Record) error {
	administrator, err := leafen.IsAdministrator(app, user.Id)
	if err != nil || administrator {
		return err
	}
	var restricted int
	if err := app.DB().NewQuery(`
		WITH [[reaching]] ([[organization_id]]) AS (
			SELECT [[membership]].[[organization]] FROM {{leafen_organization_memberships}} [[membership]]
			WHERE [[membership]].[[user]] = {:userId} AND [[membership]].[[status]] = {:active}
			UNION
			SELECT [[workspace]].[[organization]] FROM {{leafen_workspace_sso_arrivals}} [[arrival]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[arrival]].[[workspace_id]]
			WHERE [[arrival]].[[domain]] IN (` + leafen.ManagedAccountDomainSQL("{:userId}") + `)
		)
		SELECT COUNT(*) FROM [[reaching]]
		JOIN {{leafen_organization_policy_state}} [[policy]] ON [[policy]].[[organization_id]] = [[reaching]].[[organization_id]]
		WHERE [[policy]].[[workspace_creation_policy]] = 'owners_admins'
			AND EXISTS (SELECT 1 FROM {{leafen_server_domains}} [[domain]] WHERE [[domain]].[[status]] = 'verified'
				AND [[domain]].[[domain]] IN (` + leafen.ManagedAccountDomainSQL("{:userId}") + `))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[membership]]
				WHERE [[membership]].[[organization]] = [[reaching]].[[organization_id]] AND [[membership]].[[user]] = {:userId}
					AND [[membership]].[[status]] = {:active}
					AND ([[membership]].[[role]] IN ({:owner}, {:admin}, {:securityAdmin}, {:billingAdmin})
						OR ([[membership]].[[role]] = {:member} AND (EXISTS (
							SELECT 1 FROM {{leafen_organization_admin_roles}} [[admin]]
							WHERE [[admin]].[[organization_id]] = [[membership]].[[organization]]
								AND [[admin]].[[user_id]] = [[membership]].[[user]])
							OR EXISTS (` + groupAdminRolesSQL(`[[named]].[[organization_id]] = [[membership]].[[organization]]
								AND [[seat]].[[user_id]] = [[membership]].[[user]]`) + `)))))
	`).Bind(dbx.Params{
		"userId": user.Id, "active": leafen.OrganizationMemberStatusActive,
		"owner": leafen.OrganizationRoleOwner, "admin": leafen.OrganizationRoleAdmin,
		"securityAdmin": leafen.OrganizationRoleSecurityAdmin, "billingAdmin": leafen.OrganizationRoleBillingAdmin,
		"member": leafen.OrganizationRoleMember,
	}).Row(&restricted); err != nil {
		return err
	}
	if restricted > 0 {
		return leafen.ErrWorkspaceCreationRestricted
	}
	return nil
}
