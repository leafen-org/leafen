package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspacePermissionGroupAuditLine is a workspace group's audit line, as the
// organization's own group lines are written (organizationSettingsAuditSubject):
// the group by the name it had then, which the log and its CSV show once it
// is renamed or gone (organizationAuditTargetNameSQL), the member it took or
// lost, and its name before and after a rename.
type workspacePermissionGroupAuditLine struct {
	organizationID, workspaceID, actorID, action string
	subjectType, subjectID, groupID, memberID    string
	from, to                                     string
	at                                           int64
}

func recordWorkspacePermissionGroupAudit(app core.App, line workspacePermissionGroupAuditLine) error {
	if line.organizationID == "" {
		return nil
	}
	name, err := workspacePermissionGroupAuditName(app, line.groupID)
	if err != nil {
		return err
	}
	metadata := map[string]any{}
	if line.to != "" {
		name = line.to
	}
	if name != "" {
		metadata["name"] = name
	}
	if line.memberID != "" {
		// By account too: the name goes from the line with the account
		// (organization_audit_gone_people.go).
		metadata["member"], metadata["memberId"] = userDisplayName(app, line.memberID, true), line.memberID
	}
	if line.from != "" && line.to != "" && line.from != line.to {
		metadata["from"], metadata["to"] = line.from, line.to
	}
	subjectType, subjectID := line.subjectType, line.subjectID
	if subjectType == "" {
		subjectType, subjectID = "permission_group", line.groupID
	}
	return insertOrganizationAuditEvent(app, organizationAuditEvent{
		OrganizationID: line.organizationID, WorkspaceID: line.workspaceID, ActorID: line.actorID,
		Action: line.action, TargetType: subjectType, TargetID: subjectID, Metadata: metadata, OccurredAt: line.at,
	})
}

// workspacePermissionGroupAuditName is a group's name, a deleted group's too.
func workspacePermissionGroupAuditName(app core.App, groupID string) (string, error) {
	name := ""
	err := app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_workspace_permission_groups}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": strings.TrimSpace(groupID)}).Row(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// workspacePermissionGroupChanged is what one change did to a group: the name
// it asked for, whether its icon changed, the people asked in and out of it,
// and those whose role in it changed.
type workspacePermissionGroupChanged struct {
	name                 string
	icon                 bool
	added, removed       []string
	owners, ownersNoMore []string
}

// recordWorkspacePermissionGroupChangeAudit writes a group change's lines: a
// rename or a new icon as the group's update, and each member it took or
// lost, and each owner, as a line of its own, as the organization's groups
// write theirs.
func recordWorkspacePermissionGroupChangeAudit(
	app core.App, access workspaceAuthorization, groupID string,
	before workspacePermissionGroupDetail, change workspacePermissionGroupChanged, now int64,
) error {
	line := workspacePermissionGroupAuditLine{
		organizationID: access.Organization.OrganizationID, workspaceID: access.WorkspaceID,
		actorID: access.PrincipalID, groupID: groupID, at: now,
	}
	name := change.name
	had := map[string]bool{}
	for _, member := range before.Members {
		had[member.UserID] = true
	}
	renamed := name != "" && name != before.Name
	wrote := false
	if renamed || change.icon {
		update := line
		update.action = "workspace.permission_group.update"
		if renamed {
			update.from, update.to = before.Name, name
		}
		if err := recordWorkspacePermissionGroupAudit(app, update); err != nil {
			return err
		}
		wrote = true
	}
	any := func(string) bool { return true }
	for _, told := range []struct {
		action   string
		users    []string
		happened func(string) bool
	}{
		{"workspace.permission_group.member_add", change.added, func(userID string) bool { return !had[userID] }},
		{"workspace.permission_group.member_remove", change.removed, func(userID string) bool { return had[userID] }},
		{"workspace.permission_group.owner_add", change.owners, any},
		{"workspace.permission_group.owner_remove", change.ownersNoMore, any},
	} {
		for _, userID := range told.users {
			if !told.happened(userID) {
				continue
			}
			member := line
			member.action, member.memberID = told.action, userID
			if err := recordWorkspacePermissionGroupAudit(app, member); err != nil {
				return err
			}
			wrote = true
		}
	}
	if wrote {
		return nil
	}
	line.action = "workspace.permission_group.update"
	return recordWorkspacePermissionGroupAudit(app, line)
}
