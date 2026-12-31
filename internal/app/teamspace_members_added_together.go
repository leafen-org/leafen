package app

import (
	"context"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// addTeamspaceMembersTogether adds people to a teamspace as members, as the
// actor's add_member change adds one (executeTeamspaceMutation): the same
// check of who may add them, those already in it left as they are, the
// teamspace's revision moved, the workspace's permission cursor moved, an
// audit line for each person added, and the screens told — but in one
// change for them all. Leafen lets an app's people into its teamspaces this
// way (joinAppTeamspaces): one request each through the app account's key,
// three hundred people given an app back held the administrator's request
// some seven seconds on a small server. It says who was added.
func addTeamspaceMembersTogether(app core.App, actorID, workspaceID, teamspaceID string, userIDs []string) ([]string, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	people, err := json.Marshal(userIDs)
	if err != nil {
		return nil, err
	}
	release := acquireProductOperationLock(teamspaceMutationLockNamespace, workspaceID)
	defer release()
	added := []string{}
	receiptID := ""
	err = app.RunInTransaction(func(txApp core.App) error {
		added = added[:0]
		input := teamspaceMutationInput{RequestID: "members-together-" + security.RandomString(20), Action: teamspaceActionAddMember,
			TeamspaceID: teamspaceID, PrincipalType: "user", PrincipalID: userIDs[0], MemberRole: teamspaceMemberRoleMember}
		authority, teamspace, decision, err := authorizeTeamspaceInvited(txApp, actorID, workspaceID, teamspaceID, false, false)
		if err != nil {
			return err
		}
		if err := authorizeTeamspaceMemberAction(txApp, authority, teamspace, decision, input); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		// Who the teamspace may take (validTeamspacePrincipal): the
		// workspace's owner or a member, whose account isn't going.
		rows := []storedTeamspaceMember{}
		if err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_teamspace_members}}
				([[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],[[workspace_member_id]],
				 [[role]],[[revision]],[[deleted_at]],[[created_by]],[[created_at]],[[updated_at]])
			SELECT substr(lower(hex(randomblob(8))),1,15),{:workspaceId},{:teamspaceId},'user',[[person]].[[value]],[[person]].[[value]],
				{:role},1,0,{:actorId},{:now},{:now}
			FROM json_each({:people}) [[person]]
			WHERE ([[person]].[[value]] = {:owner} OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[membership]]
					WHERE [[membership]].[[workspace_id]] = {:workspaceId} AND [[membership]].[[user_id]] = [[person]].[[value]]
						AND [[membership]].[[role]] = 'member'))
				AND ` + accountTakesNewPlacesSQL("[[person]].[[value]]") + `
				AND NOT EXISTS (SELECT 1 FROM {{leafen_teamspace_members}} [[seat]]
					WHERE [[seat]].[[teamspace_id]] = {:teamspaceId} AND [[seat]].[[principal_type]] = 'user'
						AND [[seat]].[[principal_id]] = [[person]].[[value]] AND [[seat]].[[deleted_at]] = 0)
			ON CONFLICT ([[teamspace_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
				[[role]]=excluded.[[role]],[[page_role]]='',[[revision]]=[[revision]]+1,[[deleted_at]]=0,[[updated_at]]=excluded.[[updated_at]]
			RETURNING [[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],
				[[workspace_member_id]],[[role]],[[page_role]],[[revision]],[[created_by]],[[created_at]],[[updated_at]]
		`).Bind(dbx.Params{
			"workspaceId": workspaceID, "teamspaceId": teamspaceID, "people": string(people), "role": teamspaceMemberRoleMember,
			"actorId": actorID, "owner": authority.Workspace.WorkspaceOwnerID, "now": now,
		}).All(&rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if err := settleMetJoinRequests(txApp, teamspaceID, actorID, now); err != nil {
			return err
		}
		if err := bumpTeamspaceRevision(txApp, &teamspace); err != nil {
			return err
		}
		requestHash, err := teamspaceMutationRequestHash(workspaceID, input)
		if err != nil {
			return err
		}
		for _, row := range rows {
			added = append(added, row.PrincipalID)
		}
		// None of them had a place before.
		auditOf := func(personID string, response teamspaceMutationResponse) map[string]any {
			input.PrincipalID = personID
			metadata := teamspaceMutationAuditMetadata(input, response)
			teamspaceMemberAuditMetadata(metadata, actorID, "user", personID, userDisplayName(txApp, personID, true), "", teamspaceMemberRoleMember)
			return metadata
		}
		response := memberMutationResponse(teamspace, pointer(projectTeamspaceMember(rows[0])))
		response.Action = teamspaceActionAddMember
		if receiptID, err = keepTeamspaceMutationTurn(txApp, authority, input.RequestID, requestHash, &response,
			auditOf(rows[0].PrincipalID, response), now); err != nil {
			return err
		}
		// The others' lines beside the one the receipt keeps.
		for _, row := range rows[1:] {
			if err := insertOrganizationAuditEvent(txApp, organizationAuditEvent{
				ID: security.RandomString(15), OrganizationID: authority.Workspace.Organization.OrganizationID,
				WorkspaceID: workspaceID, ActorID: actorID, Action: "teamspace." + teamspaceActionAddMember,
				TargetType: "teamspace", TargetID: teamspaceID, Metadata: auditOf(row.PrincipalID, response), OccurredAt: now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || receiptID == "" {
		return nil, err
	}
	rooms, _ := app.Store().Get(workspaceRoomsStoreKey).(workspaceRoomInvalidator)
	// One not settled now stays pending, as an add_member change leaves it.
	_, _ = settleTeamspacePublication(context.Background(), app, rooms, receiptID)
	return added, nil
}
