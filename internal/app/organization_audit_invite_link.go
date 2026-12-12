package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The workspace invite link's lines in the organization's audit log: the
// link turned on or off and made anew.
const (
	workspaceInviteLinkAuditEnable  = "workspace.invite_link.enable"
	workspaceInviteLinkAuditDisable = "workspace.invite_link.disable"
	workspaceInviteLinkAuditReset   = "workspace.invite_link.reset"
)

// workspaceInviteLinkAuditAction is the line a change of the link writes:
// turned on, turned off, or a new link while it stays on; "" for a change
// that leaves it as it was (turned on while on, off while off).
func workspaceInviteLinkAuditAction(wasEnabled, enabled, rotate bool) string {
	switch {
	case enabled && !wasEnabled:
		return workspaceInviteLinkAuditEnable
	case !enabled && wasEnabled:
		return workspaceInviteLinkAuditDisable
	case enabled && rotate:
		return workspaceInviteLinkAuditReset
	}
	return ""
}

// recordWorkspaceInviteLinkAudit keeps, in the workspace's organization's
// audit log, the owner's change of its invite link — never the link's key —
// in the transaction that makes it.
func recordWorkspaceInviteLinkAudit(app core.App, workspaceID, ownerID, action string, at int64) error {
	if action == "" {
		return nil
	}
	organizationID := ""
	err := app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}`).
		Bind(dbx.Params{"workspaceId": workspaceID}).Row(&organizationID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && organizationID == "" {
		return nil
	}
	if err != nil {
		return err
	}
	return insertOrganizationAuditEvent(app, organizationAuditEvent{
		ID:             organizationAuditEventID(organizationID, action, workspaceID, at),
		OrganizationID: organizationID, WorkspaceID: workspaceID, ActorID: ownerID,
		Action: action, TargetType: "workspace", TargetID: workspaceID,
		Metadata: map[string]any{}, OccurredAt: at,
	})
}
