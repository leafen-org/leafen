package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace has as many owners as its owners make: choosing
// "워크스페이스 소유자" on a member's row makes them an owner at once, with no
// question, and the owner who chose it stays one; another owner lowers them
// back the same way. The workspace still names one owner, whose account
// keeps its data (workspace_owner); the others are members marked as owners
// here (migration 910), the mark going with their membership. Every owner
// has the owner's role in the workspace — its settings, its people, its
// teamspaces (decideWorkspaceAccess) — while the organization's own work,
// its security, audit log, key policies and admin roles, stays with the
// organization's owner and the admin roles it gives. The workspace keeps
// at least one owner: the owner it names steps down only while another
// owner is there, who then becomes the owner it names; they leave or are
// removed the same way (passWorkspaceFromLeavingOwner).

var (
	errWorkspaceOwnerMemberTarget = errors.New("workspace owner member target is not a workspace member")
	errWorkspaceKeepsAnOwner      = errors.New("workspace keeps an owner")
)

// workspaceOwnerMemberSQL is an SQL expression, true when the user the second
// expression names owns, as a member, the workspace the first names.
func workspaceOwnerMemberSQL(workspaceExpression, userExpression string) string {
	return "EXISTS (SELECT 1 FROM {{leafen_workspace_owner_members}} [[owner_member]]" +
		" WHERE [[owner_member]].[[workspace_id]] = " + workspaceExpression +
		" AND [[owner_member]].[[user_id]] = " + userExpression + ")"
}

// workspaceMemberOwns is whether a member owns the workspace beside the owner it names.
func workspaceMemberOwns(app core.App, workspaceID, userID string) (bool, error) {
	var owns bool
	err := app.DB().NewQuery(`SELECT ` + workspaceOwnerMemberSQL("{:workspaceId}", "{:userId}")).
		Bind(dbx.Params{"workspaceId": workspaceID, "userId": userID}).Row(&owns)
	return owns, err
}

// workspaceOwnerMembers are the members who own the workspace beside the
// owner it names, the first made first.
func workspaceOwnerMembers(app core.App, workspaceID string) ([]string, error) {
	owners := []string{}
	err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_workspace_owner_members}}
		WHERE [[workspace_id]] = {:workspaceId} ORDER BY [[created_at]], [[user_id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID}).Column(&owners)
	return owners, err
}

type workspaceOwnerMemberInput struct {
	Owner bool `json:"owner"`
}

// setWorkspaceOwnerMember makes a member of the workspace an owner, or an
// owner a member: PUT /workspaces/{workspaceId}/members/{userId}/owner with
// {"owner": true|false}. Only an owner does it. A restricted member made an
// owner is no longer restricted. The owner the workspace names, made a
// member, hands it on (passWorkspaceFromLeavingOwner).
func setWorkspaceOwnerMember(event *core.RequestEvent, roomInvalidator workspaceRoomInvalidator) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	memberID := strings.TrimSpace(event.Request.PathValue("userId"))
	var input workspaceOwnerMemberInput
	if err := event.BindBody(&input); err != nil || workspaceID == "" || memberID == "" ||
		len(workspaceID) > maxWorkspacePermissionIdentifierLength || len(memberID) > maxWorkspacePermissionIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Check the member details: owner is true or false.")
	}
	changed := false
	change := func(txApp core.App) error {
		authorization, err := authorizeWorkspace(txApp, user.Id, workspaceID, permissionWorkspaceOwner)
		if err != nil {
			return err
		}
		if memberID == authorization.WorkspaceOwnerID {
			if input.Owner {
				return nil
			}
			changed, err = passWorkspaceFromLeavingOwner(txApp, authorization.PrincipalID, workspaceID, memberID)
			return err
		}
		changed, err = markWorkspaceOwnerMember(txApp, authorization, memberID, input.Owner, time.Now().UTC().UnixMilli())
		return err
	}
	// A key's call asks its person only for a change that would be made
	// (user_key_acting_ask.go).
	err := rehearseBeforeAsking(event, change)
	if err == nil {
		if asked, err := askBeforeActing(event); asked {
			return err
		}
		err = event.App.RunInTransaction(change)
	}
	switch {
	case isPermissionDenied(err):
		return workspaceOwnersOnly(event, user.Id, workspaceID, "Only the workspace's owners change who owns it.", workspaceNotFound(event))
	case errors.Is(err, errWorkspaceOwnerMemberTarget):
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceMemberNotFound, "This person isn't a member of the workspace.")
	case errors.Is(err, errWorkspaceKeepsAnOwner):
		return apiError(event, http.StatusConflict, errorCodeWorkspaceMemberConflict,
			"The workspace keeps at least one owner: make someone else an owner first.")
	case err != nil:
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMemberMutationFailed, "Couldn't change who owns the workspace.", err)
	}
	if changed {
		if err := invalidateWorkspaceMembershipRooms(roomInvalidator, workspaceID); err != nil {
			event.App.Logger().Warn("workspace rooms not closed after an owner change", "workspace", workspaceID, "error", err)
		}
	}
	return event.JSON(http.StatusOK, map[string]any{"workspaceId": workspaceID, "userId": memberID, "owner": input.Owner, "changed": changed})
}

// lowerWorkspaceOwner makes one of the workspace's owners a member, for a
// change that lowers them further (lowerWorkspaceMember): the owner it names
// hands it on, one beside them loses the mark. It leaves anyone else as they are.
func lowerWorkspaceOwner(app core.App, authorization workspaceAuthorization, userID string, now int64) error {
	if userID == authorization.WorkspaceOwnerID {
		_, err := passWorkspaceFromLeavingOwner(app, authorization.PrincipalID, authorization.WorkspaceID, userID)
		return err
	}
	owns, err := workspaceMemberOwns(app, authorization.WorkspaceID, userID)
	if err == nil && owns {
		_, err = markWorkspaceOwnerMember(app, authorization, userID, false, now)
	}
	return err
}

// markWorkspaceOwnerMember marks a member an owner of the workspace, or takes
// the mark off, and says whether that changed anything.
func markWorkspaceOwnerMember(app core.App, authorization workspaceAuthorization, memberID string, owner bool, now int64) (bool, error) {
	workspaceID := authorization.WorkspaceID
	var member int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_workspace_memberships}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:userId} AND [[role]] = 'member'`).
		Bind(dbx.Params{"workspaceId": workspaceID, "userId": memberID}).Row(&member); err != nil {
		return false, err
	}
	if member != 1 {
		return false, errWorkspaceOwnerMemberTarget
	}
	params := dbx.Params{"workspaceId": workspaceID, "userId": memberID, "actorId": authorization.PrincipalID, "now": now}
	query := `INSERT INTO {{leafen_workspace_owner_members}} ([[workspace_id]],[[user_id]],[[assigned_by]],[[created_at]])
		VALUES ({:workspaceId},{:userId},{:actorId},{:now}) ON CONFLICT DO NOTHING`
	if !owner {
		query = `DELETE FROM {{leafen_workspace_owner_members}} WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:userId}`
	}
	result, err := app.DB().NewQuery(query).Bind(params).Execute()
	if err != nil {
		return false, err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return false, err
	}
	// An owner is no restricted member.
	if owner {
		if _, err := setWorkspaceMemberRestricted(app, workspaceID, memberID, authorization.PrincipalID, false, now); err != nil {
			return false, err
		}
	}
	if _, err := advanceWorkspacePermissionCursor(app, workspaceID, now); err != nil {
		return false, err
	}
	noteWorkspaceSetChanges(memberID)
	appsChangedWithWorkspacePeople(app, workspaceID)
	// People's Membership Type reads owner, or member again.
	notePeopleMembershipChanged(app, workspaceID, authorization.PrincipalID, memberID)
	action := "workspace_owner.add"
	if !owner {
		action = "workspace_owner.remove"
	}
	return true, recordOrganizationAuditEvent(app, organizationAuditEvent{
		OrganizationID: authorization.Workspace.GetString("organization"), WorkspaceID: workspaceID,
		ActorID: authorization.PrincipalID, Action: action, TargetType: "workspace_owner", TargetID: memberID, OccurredAt: now,
	})
}

// passWorkspaceFromLeavingOwner is the one place an owner's leaving is
// decided: every owner goes alike, the last one excepted (with another
// owner there, an owner's row offers "워크스페이스에서 제거", whose last
// question removes them by name, and the workspace's first owner's own row
// "워크스페이스 나가기" asks only to give up their access). When the person
// going — stepping down, leaving, removed by another owner, or taken
// out of the organization — is the owner the workspace names, it passes
// first to the owner made first among the others, and they are a member
// until their membership goes too; with no other owner it stays theirs
// (errWorkspaceKeepsAnOwner). Anyone else passes nothing. It says whether
// the workspace passed.
func passWorkspaceFromLeavingOwner(app core.App, actorID, workspaceID, leavingID string) (bool, error) {
	named, err := loadWorkspacePermissionOwner(app, workspaceID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && named != leavingID {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	owners, err := workspaceOwnerMembers(app, workspaceID)
	if err != nil {
		return false, err
	}
	if len(owners) == 0 {
		return false, errWorkspaceKeepsAnOwner
	}
	_, err = transferWorkspaceOwnershipInTransaction(app, administratorWorkspaceOwnershipTransfer{
		ActorID: actorID, PreviousOwnerID: leavingID, OwnerID: owners[0],
		WorkspaceID: workspaceID, RequestID: "owner-passes-" + securityRandomID(),
	})
	return err == nil, err
}

// workspaceOwnedAloneSQL is true of a workspace, the alias naming it, that
// no member owns beside the owner it names: theirs to keep, as its last
// owner, when they would go (passWorkspaceFromLeavingOwner).
func workspaceOwnedAloneSQL(workspaceAlias string) string {
	return "NOT EXISTS (SELECT 1 FROM {{leafen_workspace_owner_members}} [[other_owner]]" +
		" WHERE [[other_owner]].[[workspace_id]] = " + workspaceAlias + ".[[id]])"
}

// workspaceOwnersSQL lists, as user_id, everyone who owns the workspace the
// expression names: the owner it names and the members owning it beside
// them. Notices and answers "to the owners" go to all of them alike.
func workspaceOwnersSQL(workspaceExpression string) string {
	return "SELECT [[named_owner]].[[workspace_owner]] AS [[user_id]] FROM {{leafen_workspaces}} [[named_owner]]" +
		" WHERE [[named_owner]].[[id]] = " + workspaceExpression + " AND [[named_owner]].[[workspace_owner]] != ''" +
		" UNION SELECT [[marked_owner]].[[user_id]] FROM {{leafen_workspace_owner_members}} [[marked_owner]]" +
		" WHERE [[marked_owner]].[[workspace_id]] = " + workspaceExpression
}
