package app

import (
	"context"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The general access row is independent of the paginated people roster. It
// reads the same inherited page grants that native authorization evaluates:
// those of the pages of the page's chain.
func populatePublicMutationWorkspaceAccess(
	ctx context.Context, app core.App, authorization pageAuthorization, ids []string, state *publicMutationState,
) error {
	_, err := authorizeWorkspace(app, authorization.Workspace.PrincipalID, state.WorkspaceID, permissionWorkspaceRead)
	if err != nil && !isPermissionDenied(err) {
		return err
	}
	state.WorkspaceSharingAllowed = err == nil
	if err := populatePublicMutationLinkAccess(ctx, app, authorization, ids, state); err != nil {
		return err
	}
	params := dbx.Params{"workspace": state.WorkspaceID}
	keys := make([]string, 0, len(ids))
	for i, id := range ids {
		key := fmt.Sprintf("ancestor%d", i)
		params[key] = id
		keys = append(keys, "{:"+key+"}")
	}
	rows := []struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
		Role   string `db:"role"`
		Hide   bool   `db:"hide_from_search"`
		Makes  bool   `db:"makes_pages"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]],[[page_id]],[[role]],[[hide_from_search]],[[makes_pages]] FROM {{leafen_page_permissions}}
 WHERE [[workspace_id]]={:workspace} AND [[principal_type]]='workspace' AND [[principal_id]]={:workspace}
 AND [[page_id]] IN (` + joinSQL(keys) + `)`).WithContext(ctx).Bind(params).All(&rows); err != nil {
		return err
	}
	best := pageAccessRoleNone
	for _, row := range rows {
		if row.PageID == state.PageID {
			state.WorkspacePermission = &publicMutationPermission{ID: row.ID, PrincipalType: publicMutationPrincipalWorkspace,
				PrincipalID: state.WorkspaceID, PrincipalLabel: state.WorkspaceName, Role: row.Role, HideFromSearch: row.Hide, CreatePages: row.Makes && sharePageMakingRole(row.Role)}
		} else if role := pageAccessRoleFromTeamspaceRole(row.Role); role > best {
			best = role
		}
	}
	// People's pages, its database's and its rows', are held by the
	// workspace's owners and read by its members by People's own rule
	// (people_database_access.go), which no share holds: their general
	// access says so, "<workspace>의 소유자 — 전체 허용" over "<workspace>의
	// 모든 사용자 — 읽기 허용" under a building on the share button. The
	// database's two rows are
	// fixed there; a person's page raises its members' role by a share of
	// its own and lowers it by unlinking from People's rule, after which its
	// own shares alone say who reads it (authorizePeopleDatabasePage).
	if _, _, people, err := peopleDatabasePageOf(app, authorization.Page); err != nil {
		return err
	} else if people {
		row := isDatabaseRowPageRecord(authorization.Page)
		lowered := false
		if row {
			if lowered, err = pageShareUnlinked(app, authorization.Page.Id); err != nil {
				return err
			}
		}
		if !lowered {
			best = max(best, pageAccessRoleView)
			// "고급" counts People's own page-level rule (people_database_page_rule.go).
			state.PageRuleCount++
		}
		state.WorkspaceOwnersHold = true
		state.GeneralAccessFixed = !row
	}
	state.WorkspaceInheritedRole = publicMutationRoleFor(best)
	if state.WorkspacePermission != nil {
		if role := pageAccessRoleFromTeamspaceRole(state.WorkspacePermission.Role); role > best {
			best = role
		}
	}
	if best == pageAccessRoleNone {
		return nil
	}
	// A single roster query identifies members who keep workspace access when
	// their individual share is removed, and whether the person managing the
	// window has the page as one of everyone. Guests and restricted members
	// retain no workspace grant (workspaceShareMemberSQL).
	params = dbx.Params{"workspace": state.WorkspaceID}
	keys = nil
	person := func(id string) {
		key := fmt.Sprintf("person%d", len(keys))
		params[key] = id
		keys = append(keys, "{:"+key+"}")
	}
	for _, permission := range state.Permissions {
		if permission.PrincipalType == publicMutationPrincipalUser {
			person(permission.PrincipalID)
		}
	}
	viewerID := ""
	if authorization.AccessRole >= pageAccessRoleFullAccess {
		viewerID = authorization.Workspace.PrincipalID
		person(viewerID)
	}
	if len(keys) == 0 {
		return nil
	}
	members := []string{}
	if err := app.DB().NewQuery(`SELECT [[membership]].[[user]] FROM {{leafen_organization_memberships}} [[membership]]
 JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[organization]]=[[membership]].[[organization]]
 WHERE [[workspace]].[[id]]={:workspace} AND [[membership]].[[status]]='active' AND [[membership]].[[user]] IN (` + joinSQL(keys) + `)
 AND ([[workspace]].[[workspace_owner]]=[[membership]].[[user]] OR ` + workspaceShareMemberSQL("{:workspace}", "[[membership]].[[user]]") + `)`).WithContext(ctx).Bind(params).Column(&members); err != nil {
		return err
	}
	known := map[string]bool{}
	for _, id := range members {
		known[id] = true
	}
	// Everyone in the workspace is named where it gives as much as another
	// group does, the person menus naming "<workspace>의 모든 사용자" over a
	// teamspace that gives the same (publicMutationOtherAccessFor).
	everyone := func(other *publicMutationOtherAccess) *publicMutationOtherAccess {
		if other == nil || pageAccessRoleFromTeamspaceRole(other.Role) <= best {
			return &publicMutationOtherAccess{Source: publicMutationOtherAccessWorkspace, Label: state.WorkspaceName, Role: publicMutationRoleFor(best)}
		}
		return other
	}
	for i, permission := range state.Permissions {
		if permission.PrincipalType == publicMutationPrincipalUser && known[permission.PrincipalID] {
			state.Permissions[i].OtherAccess = everyone(permission.OtherAccess)
		}
	}
	if viewerID != "" && known[viewerID] {
		state.ViewerAccess = everyone(state.ViewerAccess)
	}
	return nil
}
