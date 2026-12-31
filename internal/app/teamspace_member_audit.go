package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a teamspace change's audit line says it changed, as a group's lines
// do (workspace_permission_group_audit.go): whom — by the name they had then,
// and by account, so a deleted account's name leaves the line
// (organization_audit_gone_people.go) — and their role before and after, or
// the teamspace's settings a save changed. Each line named the teamspace
// alone, one for someone made its owner and one for the same person made a
// member again (2026-12-28). A line kept before this is read as far as it
// goes (organization_audit_lines.go).

// teamspaceAuditBefore is what a change starts from, read before it is made.
type teamspaceAuditBefore struct {
	settings *storedTeamspaceSettings
	// principalType, principalID and name are whose place it changes; role is
	// the one they had, "" for none.
	principalType, principalID, name, role string
	teamspace                              *storedTeamspace
}

func readTeamspaceAuditBefore(app core.App, authority teamspaceAuthority, input teamspaceMutationInput) (teamspaceAuditBefore, error) {
	before := teamspaceAuditBefore{}
	switch input.Action {
	case teamspaceActionSetDefaults, teamspaceActionUpdateSettings:
		settings, err := loadTeamspaceSettings(app, authority)
		before.settings = &settings
		return before, err
	case teamspaceActionUpdate:
		teamspace, err := loadStoredTeamspace(app, authority.Workspace.WorkspaceID, input.TeamspaceID)
		if err != nil {
			// The change itself says what is wrong with it.
			return before, refusedUnlessStorage(nil, err)
		}
		before.teamspace = &teamspace
		return before, nil
	case teamspaceActionAddMember, teamspaceActionUpdateMember, teamspaceActionRemoveMember:
		before.principalType, before.principalID = input.PrincipalType, input.PrincipalID
	case teamspaceActionLeave:
		before.principalType, before.principalID = "user", authority.Workspace.PrincipalID
	default:
		return before, nil
	}
	member, err := loadActiveTeamspaceMember(app, input.TeamspaceID, before.principalType, before.principalID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return before, err
	}
	before.role = member.Role
	before.name, err = teamspacePrincipalAuditName(app, authority.Workspace.WorkspaceID, before.principalType, before.principalID)
	return before, err
}

// teamspacePrincipalAuditName is a person's name, or a group's.
func teamspacePrincipalAuditName(app core.App, workspaceID, principalType, principalID string) (string, error) {
	if principalType == "user" {
		return userDisplayName(app, principalID, true), nil
	}
	name := ""
	err := app.DB().NewQuery(`SELECT COALESCE(` + workspaceGroupNameSQL("{:workspaceId}", "{:id}") + `, '')`).
		Bind(dbx.Params{"workspaceId": workspaceID, "id": principalID}).Row(&name)
	return name, err
}

// addTeamspaceAudit puts what a change changed on its line's metadata.
func addTeamspaceAudit(
	app core.App, metadata map[string]any, authority teamspaceAuthority, before teamspaceAuditBefore,
	input teamspaceMutationInput, response teamspaceMutationResponse,
) error {
	if request := response.JoinRequest; input.Action == teamspaceActionRespond && request != nil {
		role := ""
		if response.Member != nil {
			role = response.Member.Role
		}
		metadata["answer"] = input.JoinResponse
		teamspaceMemberAuditMetadata(metadata, authority.Workspace.PrincipalID, "user", request.UserID, userDisplayName(app, request.UserID, true), "", role)
		return nil
	}
	if before.principalID != "" {
		role := ""
		if response.Member != nil {
			role = response.Member.Role
		}
		teamspaceMemberAuditMetadata(metadata, authority.Workspace.PrincipalID, before.principalType, before.principalID, before.name, before.role, role)
		return nil
	}
	if before.teamspace != nil && response.Teamspace != nil {
		metadata["changes"] = teamspaceAuditChanges(projectTeamspace(*before.teamspace), *response.Teamspace)
		return nil
	}
	return addTeamspaceSettingsAudit(app, metadata, before.settings, input.Action, response)
}

// teamspaceMemberAuditMetadata puts whose place changed on a line, and their
// role before and after, "" for none. self is that they changed their own:
// a workspace's owner makes themselves the owner of any teamspace
// (privilegedTeamspaceSelfMembership), and is told that the log keeps it.
func teamspaceMemberAuditMetadata(metadata map[string]any, actorID, principalType, principalID, name, from, to string) {
	metadata["member"] = name
	if principalType == "user" {
		metadata["memberId"] = principalID
		if principalID == actorID {
			metadata["self"] = true
		}
	}
	metadata["from"], metadata["to"] = from, to
}

// teamspaceAuditChanges are the settings a teamspace's save changed, before
// and after; its icon and description only that they changed.
func teamspaceAuditChanges(from, to teamspaceWireRecord) []map[string]any {
	changes := []map[string]any{}
	add := func(setting string, was, is any, changed bool) {
		if changed {
			changes = append(changes, map[string]any{"setting": setting, "from": was, "to": is})
		}
	}
	add("name", from.Name, to.Name, from.Name != to.Name)
	if from.Icon != to.Icon {
		changes = append(changes, map[string]any{"setting": "icon"})
	}
	if from.Description != to.Description {
		changes = append(changes, map[string]any{"setting": "description"})
	}
	add("access", from.Access, to.Access, from.Access != to.Access)
	add("memberPageRole", from.MemberPageRole, to.MemberPageRole, from.MemberPageRole != to.MemberPageRole)
	add("openPageRole", from.OpenPageRole, to.OpenPageRole, from.OpenPageRole != to.OpenPageRole)
	add("membersCanInvite", from.MembersCanInvite, to.MembersCanInvite, from.MembersCanInvite != to.MembersCanInvite)
	add("membersCanEditSidebar", from.MembersCanEditSidebar, to.MembersCanEditSidebar, from.MembersCanEditSidebar != to.MembersCanEditSidebar)
	add("disablePublishing", from.DisablePublishing, to.DisablePublishing, from.DisablePublishing != to.DisablePublishing)
	add("disableGuests", from.DisableGuests, to.DisableGuests, from.DisableGuests != to.DisableGuests)
	add("disableExport", from.DisableExport, to.DisableExport, from.DisableExport != to.DisableExport)
	return changes
}
