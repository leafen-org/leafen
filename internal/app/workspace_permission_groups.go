package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's groups in 설정 → 사람 → 그룹: the people of the workspace
// read them, and its owners and its members but the restricted make one with
// an icon, a name and its first members ("새 그룹 생성"): a member's is theirs
// to keep, with them in it (workspace_group_owners.go). They are the same
// permission groups pages and teamspaces are shared with, so a new one
// changes the organization's policy generation as the admin API's does. The
// company's groups the workspace's people are on are listed beside them,
// kept where the company keeps them (workspace_groups.go).

type workspacePermissionGroupItem struct {
	ID          string `json:"id" db:"id"`
	Name        string `json:"name" db:"name"`
	Icon        string `json:"icon" db:"icon"`
	MemberCount int    `json:"memberCount" db:"member_count"`
	CreatedAt   int64  `json:"createdAt" db:"created_at"`
	// Source is where the group is kept: "workspace" for one its people
	// made, "company" for a company group, which no one changes here.
	Source string `json:"source" db:"source"`
}

// A group as the list shows it: with its owners, by user ID, and how many
// teamspaces it is in that the reader sees — the 그룹 소유자 and 연결된
// 팀스페이스 columns — and the marks by its name: whether the reader is in
// it ("그룹 멤버") and whether it
// holds a restricted member ("제한됨"), the latter not told to a restricted
// reader, who is not shown who else is restricted.
type workspacePermissionGroupListItem struct {
	ID                  string   `json:"id" db:"id"`
	Name                string   `json:"name" db:"name"`
	Icon                string   `json:"icon" db:"icon"`
	MemberCount         int      `json:"memberCount" db:"member_count"`
	CreatedAt           int64    `json:"createdAt" db:"created_at"`
	Source              string   `json:"source" db:"source"`
	TeamspaceCount      int      `json:"teamspaceCount" db:"teamspace_count"`
	ReaderMember        bool     `json:"readerMember" db:"reader_member"`
	HasRestrictedMember bool     `json:"hasRestrictedMember" db:"has_restricted_member"`
	Owners              []string `json:"owners" db:"-"`
}

type workspacePermissionGroupList struct {
	Groups []workspacePermissionGroupListItem `json:"groups"`
}

type workspacePermissionGroupCreateInput struct {
	Name      string   `json:"name"`
	Icon      string   `json:"icon"`
	MemberIDs []string `json:"memberIds"`
}

// errorCodeWorkspaceGroupNameTaken: another group of the workspace has the
// name, which its making and renaming windows say in words.
const errorCodeWorkspaceGroupNameTaken = "LEAFEN_WORKSPACE_GROUP_NAME_TAKEN"

// errorCodeWorkspaceGroupCompanyKept: the group is the company's, changed by
// its directory or a server administrator (workspace_groups.go).
const errorCodeWorkspaceGroupCompanyKept = "LEAFEN_WORKSPACE_GROUP_COMPANY_KEPT"

var (
	errWorkspacePermissionGroupConflict = errors.New("workspace permission group name taken")
	errWorkspacePermissionGroupMember   = errors.New("workspace permission group member outside the workspace")
	errWorkspacePermissionGroupIcon     = errors.New("workspace permission group icon is not the workspace's picture")
)

func registerWorkspacePermissionGroupRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/workspaces/{workspaceId}/groups", readWorkspacePermissionGroups)
	event.Router.POST(apiRoot+"/workspaces/{workspaceId}/groups", createWorkspacePermissionGroup)
}

func readWorkspacePermissionGroups(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	if workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the workspace.", queryPathProblem))
	}
	access, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceRead)
	if err != nil {
		if isPermissionDenied(err) {
			return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
		}
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed,
			"Couldn't load the groups.", "workspace_permission_groups", "authorize", errorCodeWorkspaceMemberListFailed, err)
	}
	groups, err := loadWorkspacePermissionGroups(event.App, access)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed,
			"Couldn't load the groups.", "workspace_permission_groups", "read", errorCodeWorkspaceMemberListFailed, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, workspacePermissionGroupList{Groups: groups})
}

func loadWorkspacePermissionGroups(app core.App, access workspaceAuthorization) ([]workspacePermissionGroupListItem, error) {
	groups := []workspacePermissionGroupListItem{}
	err := app.DB().NewQuery(`
		WITH [[effective_members]]([[teamspace_id]], [[user_id]]) AS (` + teamspaceEffectiveMembersSQL() + `),
			[[headcount]] AS MATERIALIZED (` + workspaceGroupHeadcountsSQL("{:workspaceId}") + `)
		SELECT [[group]].[[id]], [[group]].[[name]], [[group]].[[icon]], [[group]].[[created_at]], [[group]].[[source]],
			COALESCE([[headcount]].[[people]], 0) AS [[member_count]],
			(SELECT COUNT(*) FROM {{leafen_teamspaces}} [[teamspace]]
				WHERE ` + workspacePermissionGroupTeamspacesWhere("[[group]].[[id]]") + `) AS [[teamspace_count]],
			[[group]].[[id]] IN (` + workspaceGroupsOfSQL("{:workspaceId}", "{:readerId}") + `) AS [[reader_member]],
			NOT {:restricted} AND [[group]].[[id]] IN (SELECT [[held]].[[group_id]] FROM (` +
		workspaceGroupSeatsSQL("{:workspaceId}", func(_, user string) string {
			return workspaceRestrictedMemberSQL("{:workspaceId}", user)
		}) + `) [[held]]) AS [[has_restricted_member]]
		FROM (` + workspaceGroupRowsSQL("{:workspaceId}", everyWorkspaceGroup) + `) [[group]]
		LEFT JOIN [[headcount]] ON [[headcount]].[[group_id]] = [[group]].[[id]]
		ORDER BY [[group]].[[normalized_name]], [[group]].[[id]]
	`).Bind(workspacePermissionGroupReaderParams(access, nil)).All(&groups)
	if err != nil || len(groups) == 0 {
		return groups, err
	}
	owners := []struct {
		GroupID string `db:"group_id"`
		UserID  string `db:"user_id"`
	}{}
	err = app.DB().NewQuery(`
		SELECT [[member]].[[group_id]], [[member]].[[user_id]]
		FROM {{leafen_workspace_permission_group_members}} [[member]]
		JOIN {{leafen_workspace_permission_groups}} [[group]] ON [[group]].[[id]] = [[member]].[[group_id]]
		WHERE [[group]].[[workspace_id]] = {:workspaceId} AND [[group]].[[deleted_at]] IS NULL AND [[member]].[[role]] = 'owner'
		ORDER BY [[member]].[[created_at]], [[member]].[[user_id]]
	`).Bind(dbx.Params{"workspaceId": access.WorkspaceID}).All(&owners)
	byGroup := map[string][]string{}
	for _, owner := range owners {
		byGroup[owner.GroupID] = append(byGroup[owner.GroupID], owner.UserID)
	}
	for index := range groups {
		groups[index].Owners = byGroup[groups[index].ID]
		if groups[index].Owners == nil {
			groups[index].Owners = []string{}
		}
	}
	return groups, err
}

func createWorkspacePermissionGroup(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	var input workspacePermissionGroupCreateInput
	body, err := io.ReadAll(io.LimitReader(event.Request.Body, 64<<10))
	if err == nil {
		err = json.Unmarshal(body, &input)
	}
	if err != nil || workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the group.",
			firstNonempty(requestBodyProblem("group", err), queryPathProblem)))
	}
	name := strings.TrimSpace(input.Name)
	members := uniqueTrimmed(input.MemberIDs)
	icon, iconOK := normalizeWorkspacePermissionGroupIcon(input.Icon)
	if name == "" || len([]rune(name)) > 200 || !iconOK {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the group's name and members.",
			firstNonempty(workspaceGroupNameProblem(name), workspaceGroupIconProblem)))
	}
	access, err := authorizeWorkspaceGroups(event.App, user.Id, workspaceID)
	if err != nil {
		if refused, answer := workspaceGroupKeepRefusal(event, err); refused {
			return answer
		}
		if isPermissionDenied(err) {
			return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
		}
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceMemberMutationFailed,
			"Couldn't make the group.", "workspace_permission_groups", "authorize", errorCodeWorkspaceMemberMutationFailed, err)
	}
	group, err := insertWorkspacePermissionGroup(event.App, access, name, icon, members)
	if refused, answer := workspaceGroupKeepRefusal(event, err); refused {
		return answer
	}
	switch {
	case isPermissionDenied(err):
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	case errors.Is(err, errWorkspacePermissionGroupConflict):
		return apiError(event, http.StatusConflict, errorCodeWorkspaceGroupNameTaken, "Another group of the workspace has this name.")
	case errors.Is(err, errWorkspacePermissionGroupMember):
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, workspacePermissionGroupMemberRefusal("memberIds", err))
	case errors.Is(err, errWorkspacePermissionGroupIcon):
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the group's icon.", workspaceGroupIconProblem))
	case err != nil:
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceMemberMutationFailed,
			"Couldn't make the group.", "workspace_permission_groups", "create", errorCodeWorkspaceMemberMutationFailed, err)
	}
	return event.JSON(http.StatusCreated, group)
}

func uniqueTrimmed(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func insertWorkspacePermissionGroup(
	app core.App,
	access workspaceAuthorization,
	name, icon string,
	memberIDs []string,
) (workspacePermissionGroupItem, error) {
	actorID, owner := access.PrincipalID, ""
	if access.Role != workspaceRoleOwner {
		// A member keeps the group they make, and is in it from the first.
		owner = actorID
		memberIDs = uniqueTrimmed(append([]string{owner}, memberIDs...))
	}
	release := acquireProductOperationLock(notionAdminSpaceGroupMutationLockNamespace, access.WorkspaceID)
	defer release()
	now := time.Now().UTC().UnixMilli()
	group := workspacePermissionGroupItem{ID: core.GenerateDefaultRandomId(), Name: name, Icon: icon, MemberCount: len(memberIDs), CreatedAt: now,
		Source: workspaceGroupSourceWorkspace}
	err := app.RunInTransaction(func(txApp core.App) error {
		if _, err := authorizeWorkspaceGroups(txApp, actorID, access.WorkspaceID); err != nil {
			return err
		}
		if err := refuseTakenWorkspaceGroupName(txApp, access.WorkspaceID, name, ""); err != nil {
			return err
		}
		if err := workspacePermissionGroupOutsiders(txApp, access.WorkspaceID, memberIDs); err != nil {
			return err
		}
		if !checkHeldIconFile(txApp, access.WorkspaceID, actorID, icon) {
			return errWorkspacePermissionGroupIcon
		}
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_workspace_permission_groups}} (
				[[id]], [[workspace_id]], [[name]], [[icon]], [[normalized_name]], [[revision]],
				[[created_at]], [[updated_at]], [[created_by]], [[updated_by]]
			) VALUES ({:id}, {:workspaceId}, {:name}, {:icon}, {:normalizedName}, 1, {:now}, {:now}, {:actor}, {:actor})
		`).Bind(dbx.Params{
			"id": group.ID, "workspaceId": access.WorkspaceID, "name": name, "icon": icon,
			"normalizedName": strings.ToLower(name), "now": now, "actor": actorID,
		}).Execute(); err != nil {
			return notionAdminSpaceGroupStorageError(err)
		}
		if err := settleHeldIconFiles(txApp, access.WorkspaceID, icon); err != nil {
			return err
		}
		for _, memberID := range memberIDs {
			role := workspaceGroupRoleMember
			if memberID == owner {
				role = workspaceGroupRoleOwner
			}
			if _, err := txApp.DB().NewQuery(`
				INSERT INTO {{leafen_workspace_permission_group_members}} (
					[[group_id]], [[user_id]], [[role]], [[revision]], [[created_at]], [[updated_at]], [[updated_by]]
				) VALUES ({:groupId}, {:userId}, {:role}, 1, {:now}, {:now}, {:actor})
			`).Bind(dbx.Params{"groupId": group.ID, "userId": memberID, "role": role, "now": now, "actor": actorID}).Execute(); err != nil {
				return err
			}
		}
		if access.Organization.OrganizationID == "" {
			return nil
		}
		if err := bumpOrganizationPolicy(txApp, access.Organization.OrganizationID, now); err != nil {
			return err
		}
		line := workspacePermissionGroupAuditLine{
			organizationID: access.Organization.OrganizationID, workspaceID: access.WorkspaceID, actorID: actorID,
			action: "workspace.permission_group.create", groupID: group.ID, at: now,
		}
		if err := recordWorkspacePermissionGroupAudit(txApp, line); err != nil {
			return err
		}
		// The members it was made with are each a line of their own, as a
		// member added later is (recordWorkspacePermissionGroupChangeAudit),
		// and so is its owner: the log says who came into the group and who
		// keeps it, not only that it was made.
		member := line
		member.action = "workspace.permission_group.member_add"
		for _, member.memberID = range memberIDs {
			if err := recordWorkspacePermissionGroupAudit(txApp, member); err != nil {
				return err
			}
		}
		if owner == "" {
			return nil
		}
		member.action, member.memberID = "workspace.permission_group.owner_add", owner
		return recordWorkspacePermissionGroupAudit(txApp, member)
	})
	if errors.Is(err, errNotionAdminSpaceGroupConflict) {
		err = errWorkspacePermissionGroupConflict
	}
	return group, err
}
