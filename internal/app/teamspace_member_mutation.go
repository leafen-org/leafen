package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A teamspace's members: adding one, a role changed and taking one out,
// with the owner count those keep.

func upsertTeamspaceMember(
	app core.App, authority teamspaceAuthority, teamspaceID, principalType, principalID, role string, now int64,
) (*teamspaceMemberWire, error) {
	if ok, err := validTeamspacePrincipal(app, authority, principalType, principalID); err != nil {
		return nil, errors.Join(err, errTeamspaceInvalid)
	} else if !ok {
		return nil, teamspaceRefused("principalId names no %s of the workspace", map[string]string{"user": "member", "group": "group"}[principalType])
	}
	row := storedTeamspaceMember{}
	err := app.DB().NewQuery(`
		INSERT INTO {{leafen_teamspace_members}}
			([[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],[[workspace_member_id]],
			 [[role]],[[revision]],[[deleted_at]],[[created_by]],[[created_at]],[[updated_at]])
		VALUES ({:id},{:workspaceId},{:teamspaceId},{:principalType},{:principalId},{:memberId},
			{:role},1,0,{:actorId},{:now},{:now})
		ON CONFLICT ([[teamspace_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
			[[role]]=excluded.[[role]],[[page_role]]='',[[revision]]=[[revision]]+1,[[deleted_at]]=0,[[updated_at]]=excluded.[[updated_at]]
		RETURNING [[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],
			[[workspace_member_id]],[[role]],[[page_role]],[[revision]],[[created_by]],[[created_at]],[[updated_at]]
	`).Bind(dbx.Params{
		"id": security.RandomString(15), "workspaceId": authority.Workspace.WorkspaceID,
		"teamspaceId": teamspaceID, "principalType": principalType, "principalId": principalID,
		"memberId": principalID, "role": role, "actorId": authority.Workspace.PrincipalID, "now": now,
	}).One(&row)
	if err == nil && principalType == "user" {
		err = settleMetJoinRequests(app, teamspaceID, authority.Workspace.PrincipalID, now)
	}
	value := projectTeamspaceMember(row)
	return &value, err
}

func changeTeamspaceMember(
	app core.App, authority teamspaceAuthority, teamspace storedTeamspace, input teamspaceMutationInput, now int64,
) (teamspaceMutationResponse, error) {
	response := baseTeamspaceMutationResponse(teamspace)
	pageRole, err := teamspaceMemberStoredPageRole(teamspace, input)
	if err != nil {
		return response, err
	}
	if input.Action != teamspaceActionRemoveMember {
		current, err := loadActiveTeamspaceMember(app, teamspace.ID, input.PrincipalType, input.PrincipalID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return response, err
		}
		if refusal := teamspaceUpdateNonMemberRefusal(app, authority, teamspace, input, err); refusal != nil {
			return response, refusal
		}
		// A restricted member joins only where the workspace's policy lets the person adding them.
		if input.Action == teamspaceActionAddMember && errors.Is(err, sql.ErrNoRows) {
			memberships, memberErr := loadActorTeamspaceMembers(app, authority, []string{teamspace.ID})
			if memberErr != nil {
				return response, memberErr
			}
			owner := false
			for _, membership := range memberships {
				owner = owner || membership.Role == teamspaceMemberRoleOwner
			}
			if err := enforceRestrictedMemberTeamspaceAdd(app, authority, owner, input.PrincipalType, input.PrincipalID); err != nil {
				return response, err
			}
		}
		if err == nil && current.Role == teamspaceMemberRoleOwner && input.MemberRole != teamspaceMemberRoleOwner {
			owners, countErr := countTeamspaceOwners(app, teamspace.ID)
			if countErr != nil {
				return response, countErr
			}
			if owners < 2 {
				return response, errTeamspaceLastOwner
			}
		}
		// A role change starts the member over; their own role on the pages goes back on with it.
		member, err := upsertTeamspaceMember(app, authority, teamspace.ID, input.PrincipalType, input.PrincipalID, input.MemberRole, now)
		if err == nil {
			err = setTeamspaceMemberPageRole(app, member, pageRole)
		}
		response.Member = member
		return response, err
	}
	// Everyone in the workspace stays in its default teamspaces; taking a
	// row out would only look like it. A restricted member is in one by
	// their row alone (lowerWorkspaceMember), and goes with it.
	if settings, err := loadTeamspaceSettings(app, authority); err != nil {
		return response, err
	} else if settings.isDefault(teamspace.ID) {
		alone, err := false, error(nil)
		if input.PrincipalType == "user" {
			alone, err = workspaceMemberRestricted(app, authority.Workspace.WorkspaceID, input.PrincipalID)
		}
		if err != nil {
			return response, err
		}
		if !alone {
			return response, errTeamspaceDefaultMember
		}
	}
	owners, err := countTeamspaceOwners(app, teamspace.ID)
	if err != nil {
		return response, err
	}
	if current, err := loadActiveTeamspaceMember(app, teamspace.ID, input.PrincipalType, input.PrincipalID); err == nil &&
		current.Role == teamspaceMemberRoleOwner && owners < 2 {
		return response, errTeamspaceLastOwner
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return response, err
	}
	if input.PrincipalType == "group" {
		if err := noteTakenOutWithGroups(app, teamspace.WorkspaceID, teamspace.ID, authority.Workspace.PrincipalID,
			[]string{input.PrincipalID}, nil, now); err != nil {
			return response, err
		}
	}
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_teamspace_members}} SET [[deleted_at]]={:now},[[revision]]=[[revision]]+1,[[updated_at]]={:now},
			[[taken_out_at]]=CASE WHEN {:kind}='group' OR {:id}={:actor} THEN [[taken_out_at]] ELSE {:now} END
		WHERE [[teamspace_id]]={:teamspaceId} AND [[principal_type]]={:kind} AND [[principal_id]]={:id}
			AND [[deleted_at]]=0 AND ([[role]]!='owner' OR {:owners}>1)
	`).Bind(dbx.Params{
		"now": now, "teamspaceId": teamspace.ID, "kind": input.PrincipalType,
		"id": input.PrincipalID, "owners": owners, "actor": authority.Workspace.PrincipalID,
	}).Execute()
	if err != nil {
		return response, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return response, errTeamspaceConflict
	}
	return response, nil
}

func loadActiveTeamspaceMember(
	app core.App, teamspaceID, principalType, principalID string,
) (storedTeamspaceMember, error) {
	row := storedTeamspaceMember{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],
			[[workspace_member_id]],[[role]],[[page_role]],[[revision]],[[created_by]],[[created_at]],[[updated_at]]
		FROM {{leafen_teamspace_members}}
		WHERE [[teamspace_id]]={:teamspaceId} AND [[principal_type]]={:kind}
			AND [[principal_id]]={:id} AND [[deleted_at]]=0
	`).Bind(dbx.Params{"teamspaceId": teamspaceID, "kind": principalType, "id": principalID}).One(&row)
	return row, err
}

func countTeamspaceOwners(app core.App, teamspaceID string) (int, error) {
	var owners int
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_teamspace_members}}
		WHERE [[teamspace_id]]={:teamspaceId} AND [[role]]='owner' AND [[deleted_at]]=0
	`).Bind(dbx.Params{"teamspaceId": teamspaceID}).Row(&owners)
	return owners, err
}

// teamspaceMutationAuditMetadata is what a teamspace change's audit event
// keeps beside its action: the request and the revision it left, and for a
// member's change whom it changed, to which role and, where they have one,
// their own role on the teamspace's pages.
func teamspaceMutationAuditMetadata(input teamspaceMutationInput, response teamspaceMutationResponse) map[string]any {
	metadata := map[string]any{"requestId": input.RequestID, "revision": response.Revision}
	switch input.Action {
	case teamspaceActionAddMember, teamspaceActionUpdateMember, teamspaceActionRemoveMember:
		metadata["principalType"], metadata["principalId"] = input.PrincipalType, input.PrincipalID
		if input.Action != teamspaceActionRemoveMember {
			metadata["memberRole"] = input.MemberRole
		}
		if response.Member != nil && response.Member.PageRole != "" {
			metadata["pageRole"] = response.Member.PageRole
		}
	}
	return metadata
}
