package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person leaving a workspace, or taken out of it: what its log says, and
// who may not leave by themselves. The owner it names hands it on first
// (passWorkspaceFromLeavingOwner).

// recordWorkspaceMemberRemovalAudit puts a member taken out of a workspace on
// its organization's audit log: who took them out and whom. One who leaves
// by themselves is there as having left, a line of its own.
func recordWorkspaceMemberRemovalAudit(app core.App, organizationID, actorID, workspaceID, userID string) error {
	action := "workspace_member.remove"
	if actorID == userID {
		action = "workspace_member.leave"
	}
	return recordOrganizationAuditEvent(app, organizationAuditEvent{
		OrganizationID: organizationID, WorkspaceID: workspaceID, ActorID: actorID,
		Action: action, TargetType: "workspace_member", TargetID: userID,
	})
}

// workspaceMemberProvisionedBySCIM says whether an identity provider's
// directory decides that this person belongs to the workspace: one an
// enabled directory sends, whose organization names this workspace for
// their email domain's single sign-on newcomers (sso_arrivals.go), would
// only be put back by leaving, so they ask an administrator instead. People
// the provider does not manage, such as the owner who set the organization
// up, leave like anywhere else.
func workspaceMemberProvisionedBySCIM(app core.App, workspaceID, userID string) (bool, error) {
	var managed int
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_sso_people}} [[person]]
		JOIN {{leafen_scim_settings}} [[setting]] ON [[setting]].[[connection_id]] = [[person]].[[connection_id]]
			AND [[setting]].[[enabled]] = 1
		JOIN {{users}} [[user]] ON [[user]].[[id]] = [[person]].[[user_id]]
		JOIN {{leafen_workspace_sso_arrivals}} [[arrival]] ON [[arrival]].[[workspace_id]] = {:workspaceId}
			AND [[arrival]].[[domain]] = lower(substr([[user]].[[email]], instr([[user]].[[email]], '@') + 1))
		WHERE [[person]].[[user_id]] = {:userId} AND [[person]].[[active]] = 1`).
		Bind(dbx.Params{"workspaceId": workspaceID, "userId": userID}).Row(&managed)
	return managed > 0, err
}
