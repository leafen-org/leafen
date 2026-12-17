package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceContentBrowseKept is how long one line of a workspace owner's look
// through their workspace's pages or files stands for their looking: the
// list opened again, another tab of their settings and back, or read again
// in that time says nothing the line doesn't. What they open, take over,
// download, trash or delete is kept every time.
const workspaceContentBrowseKept = time.Hour

// recordWorkspaceContentBrowse keeps a workspace owner's look through their
// workspace's pages or files (the action) in their organization's audit log,
// unless a line of the same look by them stands from the last hour
// (2026-12-12: each time the owner's usage settings showed the top of a
// list, another line went into the log the organization's admins read).
func recordWorkspaceContentBrowse(app core.App, workspace administratorContentWorkspace, actorID, action string) error {
	if workspace.OrganizationID == "" {
		return nil
	}
	var kept bool
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_organization_audit_events}}
		WHERE [[organization_id]] = {:organizationId} AND [[action]] = {:action} AND [[subject_type]] = 'workspace'
			AND [[created]] > {:since} AND [[subject_id]] = {:workspaceId} AND [[actor_id]] = {:actorId})`).Bind(dbx.Params{
		"organizationId": workspace.OrganizationID, "action": workspaceContentAuditPrefix + action,
		"since": time.Now().Add(-workspaceContentBrowseKept).UnixMilli(), "workspaceId": workspace.ID, "actorId": actorID,
	}).Row(&kept); err != nil || kept {
		return err
	}
	return recordWorkspaceContentEvent(app, workspace, actorID, action, "workspace", workspace.ID, workspace.Name)
}
