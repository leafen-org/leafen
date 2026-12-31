package app

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who keeps a group of a workspace, asked here by everything that makes,
// changes or deletes one. The workspace's owners keep every group and say who
// owns one. A member who owns a group — the one who made it, or one a
// workspace owner named — keeps that group alone: its name and icon, who is
// in it, and deleting it. Whoever owns a group is one of its people, so what
// those they add get by it is no more than they have by it themselves. A
// group the workspace's owners made has no owner, and a company group never
// one, so no member adds anyone to what is shared with those. A restricted
// member makes and keeps none, not even one they owned before, and a guest
// isn't let this far.

const (
	workspaceGroupRoleOwner  = "owner"
	workspaceGroupRoleMember = "member"
)

var (
	errWorkspaceGroupNotTheirs    = errors.New("workspace group is kept by its owners and the workspace's")
	errWorkspaceGroupRestricted   = errors.New("restricted member keeps no workspace group")
	errWorkspaceGroupOwnersNaming = errors.New("only a workspace owner says who owns a group")
)

// workspaceGroupOwnerRefusal is a refusal of people named as a group's owners, saying why.
type workspaceGroupOwnerRefusal struct{ problem string }

func (refusal workspaceGroupOwnerRefusal) Error() string { return refusal.problem }

// authorizeWorkspaceGroups lets in whoever may make a group in the workspace.
func authorizeWorkspaceGroups(app core.App, principalID, workspaceID string) (workspaceAuthorization, error) {
	access, err := authorizeWorkspace(app, principalID, workspaceID, permissionWorkspaceRead)
	if err != nil || access.Role == workspaceRoleOwner {
		return access, err
	}
	if access.Restricted {
		return access, errWorkspaceGroupRestricted
	}
	return access, workspaceMoveFence(app, workspaceID, pageAccessRoleEdit)
}

// authorizeWorkspaceGroup lets in whoever keeps the group: the workspace's
// owners, or a member who owns it.
func authorizeWorkspaceGroup(app core.App, principalID, workspaceID, groupID string) (workspaceAuthorization, workspacePermissionGroupDetail, error) {
	access, err := authorizeWorkspaceGroups(app, principalID, workspaceID)
	if err != nil {
		return access, workspacePermissionGroupDetail{}, err
	}
	detail, err := loadWorkspacePermissionGroupDetail(app, workspaceID, groupID)
	switch {
	case err != nil:
		return access, detail, err
	case detail.Source == workspaceGroupSourceCompany:
		return access, detail, errWorkspaceGroupCompanyKept
	case !detail.keptBy(access):
		return access, detail, errWorkspaceGroupNotTheirs
	}
	return access, detail, nil
}

// keptBy says whether the reader keeps the group, as its window offers and authorizeWorkspaceGroup allows.
func (detail workspacePermissionGroupDetail) keptBy(access workspaceAuthorization) bool {
	return detail.Source != workspaceGroupSourceCompany && (access.Role == workspaceRoleOwner ||
		!access.Restricted && detail.roleOf(access.PrincipalID) == workspaceGroupRoleOwner)
}

func (detail workspacePermissionGroupDetail) roleOf(userID string) string {
	for _, member := range detail.Members {
		if member.UserID == userID {
			return member.Role
		}
	}
	return ""
}

// workspaceGroupKeepRefusal answers someone who sees the group but doesn't keep it; false for another error.
func workspaceGroupKeepRefusal(event *core.RequestEvent, err error) (bool, error) {
	message := ""
	var denied *permissionError
	switch {
	case errors.Is(err, errWorkspaceGroupNotTheirs):
		message = "This group is kept by its owners and the workspace's owners."
	case errors.Is(err, errWorkspaceGroupRestricted):
		message = "Restricted members make and keep no groups."
	case errors.Is(err, errWorkspaceGroupOwnersNaming):
		message = "Only a workspace owner says who owns a group."
	case errors.As(err, &denied) && denied.reason == permissionReasonWorkspaceMoved:
		message = "This workspace is moving to another server, or moved there, and takes no changes here."
	default:
		return false, nil
	}
	return true, apiError(event, http.StatusForbidden, errorCodePermissionDenied, message)
}

// setWorkspaceGroupOwners makes people of the group its owners, and owners
// members again, for a workspace owner, once those the same change adds are
// in and those it takes out are gone. It answers whose role changed.
func setWorkspaceGroupOwners(
	app core.App, access workspaceAuthorization, groupID string, owners, members []string, now int64,
) (made, unmade []string, err error) {
	if len(owners)+len(members) == 0 {
		return nil, nil, nil
	}
	if access.Role != workspaceRoleOwner {
		return nil, nil, errWorkspaceGroupOwnersNaming
	}
	group, err := loadWorkspacePermissionGroupDetail(app, access.WorkspaceID, groupID)
	if err != nil {
		return nil, nil, err
	}
	restricted, err := workspaceRestrictedMembers(app, access.WorkspaceID)
	if err != nil {
		return nil, nil, err
	}
	for _, userID := range owners {
		switch {
		case slices.Contains(members, userID):
			return nil, nil, workspaceGroupOwnerRefusal{"addOwners and removeOwners both name " + userID}
		case group.roleOf(userID) == "":
			return nil, nil, workspaceGroupOwnerRefusal{"addOwners names " + userID + ", who isn't in the group; add them to it first, or in the same call"}
		case restricted[userID]:
			return nil, nil, workspaceGroupOwnerRefusal{"addOwners names " + userID + ", a restricted member, who keeps no group"}
		}
	}
	for _, change := range []struct {
		users []string
		role  string
		done  *[]string
	}{{owners, workspaceGroupRoleOwner, &made}, {members, workspaceGroupRoleMember, &unmade}} {
		for _, userID := range change.users {
			if held := group.roleOf(userID); held == "" || held == change.role {
				continue
			}
			if _, err := app.DB().NewQuery(`
				UPDATE {{leafen_workspace_permission_group_members}}
				SET [[role]] = {:role}, [[revision]] = [[revision]] + 1, [[updated_at]] = {:now}, [[updated_by]] = {:actor}
				WHERE [[group_id]] = {:groupId} AND [[user_id]] = {:userId}
			`).Bind(dbx.Params{
				"role": change.role, "now": now, "actor": access.PrincipalID, "groupId": groupID, "userId": strings.TrimSpace(userID),
			}).Execute(); err != nil {
				return nil, nil, err
			}
			*change.done = append(*change.done, userID)
		}
	}
	return made, unmade, nil
}
