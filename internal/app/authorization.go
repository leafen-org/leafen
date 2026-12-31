package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	workspaceRoleOwner = "owner"

	errorCodePermissionDenied = "LEAFEN_PERMISSION_DENIED"
	// permissionReasonWorkspaceMoved is a change refused because the
	// workspace moved to another server.
	permissionReasonWorkspaceMoved = "workspaceMoved"
)

type permissionRequirement int

const (
	permissionWorkspaceRead permissionRequirement = iota
	permissionWorkspaceWrite
	permissionWorkspaceOwner
)

type permissionError struct {
	code string
	// reason tells one kind of refusal from the others where a screen
	// answers it apart (guestMFARequired); the code stays permission denied.
	reason string
}

func (e *permissionError) Error() string {
	return e.code
}

type workspaceAuthorization struct {
	Workspace        *core.Record
	Organization     organizationAuthorization
	PrincipalID      string
	WorkspaceID      string
	OwnerID          string
	WorkspaceOwnerID string
	Role             string
	// Restricted is a member who sees only the teamspaces they were added
	// to and the pages shared with them (workspace_restricted_members.go).
	Restricted bool
}

type pageAuthorization struct {
	Workspace  workspaceAuthorization
	Page       *core.Record
	AccessRole pageAccessRole
	// Source is how the role came, where the decision names it (page_access_source.go).
	Source pageAccessSource
	// DatabaseOnly is the database of the page its own shares alone admit
	// the person to, the page itself closed to them (database_share_access.go).
	DatabaseOnly string
	// ContentOnly says a database's own share gives its edit as content edit:
	// its rows, their values and pages, not its views, properties or name
	// (database_share_access.go).
	ContentOnly bool
	// MakesPages says the person changes a database by a share that lets its
	// readers make pages in it: new items alone (share_page_making.go).
	MakesPages bool
	// HeldBy is the held way back that leaves the page open to read alone,
	// AccessRole then no wider than to view; roleApart is the person's role
	// apart from it (undo_hold_reading.go).
	HeldBy    string
	roleApart pageAccessRole
}

type storedPermissionRole struct {
	Role       string `db:"role"`
	Restricted bool   `db:"restricted"`
	// Owner is a member who owns the workspace beside the owner it names (workspace_owner_members.go).
	Owner bool `db:"owner"`
}

type storedWorkspaceSetAuthorization struct {
	ID               string `db:"id"`
	OrganizationID   string `db:"organization_id"`
	OwnerID          string `db:"owner_id"`
	WorkspaceOwnerID string `db:"workspace_owner_id"`
	Role             string `db:"role"`
	Owner            bool   `db:"owner"`
}

type storedPageSetAuthorization struct {
	ID string `db:"id"`
}

func permissionDenied() error {
	return &permissionError{code: errorCodePermissionDenied}
}

func isPermissionDenied(err error) bool {
	var denied *permissionError
	return errors.As(err, &denied) && denied.code == errorCodePermissionDenied
}

func authorizeWorkspace(
	app core.App,
	principalID string,
	workspaceID string,
	requirement permissionRequirement,
) (workspaceAuthorization, error) {
	return authorizeWorkspaceWithDeletionFence(app, principalID, workspaceID, requirement, "")
}

func authorizeWorkspaceDeletion(
	app core.App,
	principalID string,
	workspaceID string,
	deletionJobID string,
) (workspaceAuthorization, error) {
	if deletionJobID == "" {
		return workspaceAuthorization{}, permissionDenied()
	}
	return authorizeWorkspaceWithDeletionFence(
		app, principalID, workspaceID, permissionWorkspaceOwner, deletionJobID,
	)
}

func authorizeWorkspaceWithDeletionFence(
	app core.App,
	principalID string,
	workspaceID string,
	requirement permissionRequirement,
	allowedDeletionJobID string,
) (workspaceAuthorization, error) {
	return remembered(app, workspaceAccessMemoKey{
		principalID: principalID, workspaceID: workspaceID, allowedDeletionJobID: allowedDeletionJobID, requirement: requirement,
	}, func() (workspaceAuthorization, error) {
		return decideWorkspaceAccess(app, principalID, workspaceID, requirement, allowedDeletionJobID)
	})
}

func decideWorkspaceAccess(
	app core.App,
	principalID string,
	workspaceID string,
	requirement permissionRequirement,
	allowedDeletionJobID string,
) (workspaceAuthorization, error) {
	workspace, err := findRecordRemembered(app, workspacesCollection, workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return workspaceAuthorization{}, permissionDenied()
	}
	if err != nil {
		return workspaceAuthorization{}, err
	}
	if fence := workspace.GetString("deletion_job_id"); fence != allowedDeletionJobID {
		return workspaceAuthorization{}, permissionDenied()
	}
	// A workspace moving or moved to another server takes no changes; its
	// owner may still delete or export it (workspace_move_fence.go).
	if requirement == permissionWorkspaceWrite {
		if err := workspaceMoveFence(app, workspaceID, pageAccessRoleEdit); err != nil {
			return workspaceAuthorization{}, err
		}
	}

	authorization := workspaceAuthorization{
		Workspace:        workspace,
		PrincipalID:      principalID,
		WorkspaceID:      workspace.Id,
		OwnerID:          workspace.GetString("owner"),
		WorkspaceOwnerID: workspacePermissionOwnerID(workspace),
	}
	organizationID := workspace.GetString("organization")
	if authorization.OwnerID == "" || organizationID == "" {
		return workspaceAuthorization{}, permissionDenied()
	}
	// A workspace belongs to the organization its organization field names; its
	// owner is where its data is kept, not who owns the organization now
	// (2026-11-05: passing the organization on had locked every workspace,
	// because both had to name the same person).
	organization, err := authorizeOrganization(app, principalID, organizationID, permissionOrganizationActive)
	if err != nil {
		if isPermissionDenied(err) || err == nil {
			return workspaceAuthorization{}, permissionDenied()
		}
		return workspaceAuthorization{}, err
	}
	authorization.Organization = organization
	if authorization.WorkspaceOwnerID == principalID {
		authorization.Role = workspaceRoleOwner
		return authorization, nil
	}

	roles := []storedPermissionRole{}
	err = app.DB().NewQuery(`
		SELECT [[role]], ` + workspaceRestrictedMemberSQL("{:workspaceId}", "{:userId}") + ` AS [[restricted]],
			` + workspaceOwnerMemberSQL("{:workspaceId}", "{:userId}") + ` AS [[owner]]
		FROM {{leafen_workspace_memberships}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:userId}
		LIMIT 2
	`).Bind(dbx.Params{"workspaceId": workspace.Id, "userId": principalID}).All(&roles)
	if err != nil {
		return workspaceAuthorization{}, err
	}
	if len(roles) != 1 || roles[0].Role != workspaceRoleMember {
		return workspaceAuthorization{}, permissionDenied()
	}
	// A member who owns the workspace beside the owner it names is its owner too.
	if roles[0].Owner {
		authorization.Role = workspaceRoleOwner
		return authorization, nil
	}
	if requirement == permissionWorkspaceOwner {
		return workspaceAuthorization{}, permissionDenied()
	}
	authorization.Role = workspaceRoleMember
	authorization.Restricted = roles[0].Restricted
	return authorization, nil
}

func authorizeWorkspaceSet(
	app core.App,
	principalID string,
	workspaceIDs []string,
	requirement permissionRequirement,
) error {
	if len(workspaceIDs) == 0 {
		return permissionDenied()
	}
	// However many workspaces, as one JSON list.
	encoded, err := json.Marshal(workspaceIDs)
	if err != nil {
		return err
	}
	params := dbx.Params{"principalId": principalID, "workspaceIds": string(encoded)}
	rows := []storedWorkspaceSetAuthorization{}
	query := strings.ReplaceAll(`
		SELECT [[workspace]].[[id]], [[workspace]].[[organization]] AS [[organization_id]],
			[[workspace]].[[owner]] AS [[owner_id]],
			__WORKSPACE_PERMISSION_OWNER__ AS [[workspace_owner_id]],
			COALESCE([[membership]].[[role]], '') AS [[role]],
			`+workspaceOwnerMemberSQL("[[workspace]].[[id]]", "{:principalId}")+` AS [[owner]]
		FROM {{leafen_workspaces}} [[workspace]]
		LEFT JOIN {{leafen_workspace_memberships}} [[membership]]
			ON [[membership]].[[workspace_id]] = [[workspace]].[[id]]
			AND [[membership]].[[user_id]] = {:principalId}
			AND [[membership]].[[role]] = 'member'
		WHERE [[workspace]].[[id]] IN (SELECT [[value]] FROM json_each({:workspaceIds}))
			AND [[workspace]].[[deletion_job_id]] = ''
			AND (__WORKSPACE_PERMISSION_OWNER__ = {:principalId} OR [[membership]].[[user_id]] IS NOT NULL)
	`, "__WORKSPACE_PERMISSION_OWNER__", workspacePermissionOwnerSQL(app, "[[workspace]]"))
	if err := app.DB().NewQuery(query).Bind(params).All(&rows); err != nil {
		return err
	}
	if len(rows) != len(workspaceIDs) {
		return permissionDenied()
	}
	organizationIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		organizationIDs = append(organizationIDs, row.OrganizationID)
	}
	organizations, err := authorizeOrganizationSet(app, principalID, organizationIDs, permissionOrganizationActive)
	if err != nil {
		return err
	}
	seen := map[string]struct{}{}
	for _, row := range rows {
		_, organizationOK := organizations[row.OrganizationID]
		if row.ID == "" || row.OwnerID == "" || !organizationOK {
			return permissionDenied()
		}
		if _, exists := seen[row.ID]; exists {
			return permissionDenied()
		}
		seen[row.ID] = struct{}{}
		if row.WorkspaceOwnerID == principalID || row.Owner && row.Role == workspaceRoleMember {
			continue
		}
		if requirement == permissionWorkspaceOwner || row.Role != workspaceRoleMember {
			return permissionDenied()
		}
	}
	return nil
}

func authorizePage(
	app core.App,
	principalID string,
	pageID string,
	requirement permissionRequirement,
) (pageAuthorization, error) {
	return authorizePageAccessRole(
		app, principalID, pageID,
		pageAccessRoleForWorkspaceRequirement(requirement),
	)
}

func authorizePageSet(
	app core.App,
	principalID string,
	workspaceID string,
	pageIDs []string,
	requirement permissionRequirement,
) (workspaceAuthorization, error) {
	if len(pageIDs) == 0 {
		return workspaceAuthorization{}, permissionDenied()
	}
	authorization, err := authorizeWorkspace(app, principalID, workspaceID, requirement)
	if isPermissionDenied(err) && requirement != permissionWorkspaceOwner {
		// Someone the pages are shared with opens them without being a member
		// of their workspace, as with one page; each page is judged below.
		authorization, err = authorizePageSetGrantWorkspace(app, principalID, workspaceID)
	}
	if err != nil {
		return workspaceAuthorization{}, err
	}

	params := dbx.Params{
		"ownerId":     authorization.OwnerID,
		"workspaceId": authorization.WorkspaceID,
	}
	placeholders := make([]string, 0, len(pageIDs))
	seen := make(map[string]struct{}, len(pageIDs))
	for _, pageID := range pageIDs {
		if _, exists := seen[pageID]; exists {
			continue
		}
		seen[pageID] = struct{}{}
		key := fmt.Sprintf("page%d", len(placeholders))
		params[key] = pageID
		placeholders = append(placeholders, "{:"+key+"}")
	}
	rows := []storedPageSetAuthorization{}
	err = app.DB().NewQuery(`
		SELECT [[id]]
		FROM {{leafen_pages}}
		WHERE [[workspace]] = {:workspaceId}
			AND [[owner]] = {:ownerId}
			AND [[notion_import_staging]] = 0
			AND [[id]] IN (` + joinSQL(placeholders) + `)
	`).Bind(params).All(&rows)
	if err != nil {
		return workspaceAuthorization{}, err
	}
	if len(rows) != len(placeholders) {
		return workspaceAuthorization{}, permissionDenied()
	}
	hidden, err := pageDuplicationSetTargetHidden(app, pageIDs, requirement == permissionWorkspaceRead)
	if err != nil {
		return workspaceAuthorization{}, err
	}
	if hidden {
		return workspaceAuthorization{}, permissionDenied()
	}
	fenced, err := pagePermanentDeleteSetFenceActive(app, pageIDs)
	if err != nil {
		return workspaceAuthorization{}, err
	}
	if fenced {
		return workspaceAuthorization{}, permissionDenied()
	}
	if requirement != permissionWorkspaceRead {
		fenced, err := pageDuplicationSetHeldFenceActive(app, pageIDs)
		if err != nil {
			return workspaceAuthorization{}, err
		}
		if fenced {
			return workspaceAuthorization{}, permissionDenied()
		}
	}
	fenced, err = blockMoveHoldsClose(app, pageIDs, requirement)
	if err != nil {
		return workspaceAuthorization{}, err
	}
	if fenced {
		return workspaceAuthorization{}, permissionDenied()
	}
	minimum := pageAccessRoleForWorkspaceRequirement(requirement)
	for pageID := range seen {
		page, err := authorizePageAccessRole(app, principalID, pageID, minimum)
		if err != nil || page.Workspace.WorkspaceID != authorization.WorkspaceID {
			if err == nil || isPermissionDenied(err) {
				return workspaceAuthorization{}, permissionDenied()
			}
			return workspaceAuthorization{}, err
		}
	}
	return authorization, nil
}

// pagePermanentDeleteFenceActive says a deletion's fence — its 30 days, or a
// job taking it away — is on the page or a page above it (page_life.go).
func pagePermanentDeleteFenceActive(app core.App, pageID string) (bool, error) {
	life, err := readPageLife(app, pageID)
	return life.fenced(), err
}

// pagePermanentDeleteSetFenceActive says any of the pages is gone, as one
// read sees them: a deletion's fence on it or above it, or its record gone
// since the set was read (page_life.go).
func pagePermanentDeleteSetFenceActive(app core.App, pageIDs []string) (bool, error) {
	lives, err := readPageLives(app, pageIDs, false)
	if err != nil {
		return false, err
	}
	for _, pageID := range pageIDs {
		if lives[pageID].gone() {
			return true, nil
		}
	}
	return false, nil
}
