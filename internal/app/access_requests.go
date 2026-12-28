package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Requests: someone asks for access to a page they can't open or
// edit, for a guest added to a page or for a member added to the workspace,
// and someone who may grant it approves or declines. A page's request goes
// to the people with full access to it, in their inbox; a guest's or a
// member's to the workspace's owners, in their inbox and Settings → Requests. Approving
// grants through the owners that grant the same thing directly: a page's
// share and the workspace's membership.

var (
	errAccessRequestInvalid        = errors.New(errorCodeAccessRequestInvalid)
	errAccessRequestNotFound       = errors.New(errorCodeAccessRequestNotFound)
	errAccessRequestNotAllowed     = errors.New(errorCodeAccessRequestNotAllowed)
	errAccessRequestDecided        = errors.New(errorCodeAccessRequestDecided)
	errGuestInviteRequiresApproval = errors.New(errorCodeGuestInviteRequiresApproval)
	// Refusals of a request to add someone with codes of their own, so a
	// screen says why nothing was asked rather than that it failed.
	errAccessRequestEmailInvalid  = refuse(errAccessRequestInvalid, "email is one email address, at most %d characters", accessRequestEmailRunes)
	errAccessRequestAlreadyMember = refuse(errAccessRequestInvalid, "email is a member of the workspace already")
)

const (
	accessRequestKindPage       = "page"
	accessRequestKindGuest      = "guest"
	accessRequestKindMember     = "member"
	accessRequestKindMembership = "membership"

	accessRequestPending  = "pending"
	accessRequestApproved = "approved"
	accessRequestDeclined = "declined"
)

type storedAccessRequest struct {
	ID            string `db:"id"`
	WorkspaceID   string `db:"workspace_id"`
	Kind          string `db:"kind"`
	RequesterID   string `db:"requester_id"`
	PageID        string `db:"page_id"`
	PrincipalType string `db:"principal_type"`
	PrincipalID   string `db:"principal_id"`
	Role          string `db:"role"`
	Status        string `db:"status"`
	DecidedBy     string `db:"decided_by"`
	DecidedAt     int64  `db:"decided_at"`
	CreatedAt     int64  `db:"created_at"`
	UpdatedAt     int64  `db:"updated_at"`
	// why they ask, when they say (a membership request's "메시지 추가"); a guest's request, the note to the one invited
	Message     string `db:"message"`
	ContainerID string `db:"container_id"` // the database of the page asked for, where one alone is (database_share_requests.go)
}

const accessRequestColumns = `[[id]],[[workspace_id]],[[kind]],[[requester_id]],[[page_id]],[[principal_type]],
	[[principal_id]],[[role]],[[status]],[[decided_by]],[[decided_at]],[[created_at]],[[updated_at]],[[message]],[[container_id]]`

// accessRequestRoleVerb is what a role lets one do to a page, in a refusal's
// words.
func accessRequestRoleVerb(role pageAccessRole) string {
	switch {
	case role >= pageAccessRoleFullAccess:
		return "fully manage"
	case role >= pageAccessRoleEdit:
		return "edit"
	case role >= pageAccessRoleComment:
		return "comment on"
	}
	return "view"
}

func accessRequestRoleFromName(name string) pageAccessRole {
	switch name {
	case publicMutationRoleView:
		return pageAccessRoleView
	case publicMutationRoleComment:
		return pageAccessRoleComment
	case publicMutationRoleEdit:
		return pageAccessRoleEdit
	case publicMutationRoleFullAccess:
		return pageAccessRoleFullAccess
	}
	return pageAccessRoleNone
}

// authorizeRequestedPageRole is a person's role on a page asked for, as its
// Share menu decides it (authorizePublicMutationAccess): a database's page
// past reading by its own sharing authority — its database's page or its own
// shares — which reading a page as a page doesn't give. Without it a request
// for a database's page reached no one who could decide it, though the asker
// heard it was sent, and its Share menu didn't list it.
func authorizeRequestedPageRole(app core.App, principalID, pageID string, minimum pageAccessRole) (pageAuthorization, error) {
	if minimum > pageAccessRoleView {
		page, err := app.FindRecordById(pagesCollection, pageID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return pageAuthorization{}, err
		}
		if err == nil && isDatabaseRowPageRecord(page) {
			return authorizeRowPageRecord(app, principalID, page, minimum)
		}
	}
	return authorizePageAccessRole(app, principalID, pageID, minimum)
}

// pageAccessRoleOf is the widest role the person has on the page now, an operation holding it aside (page_access_hold.go).
func pageAccessRoleOf(app core.App, principalID, pageID string) (pageAccessRole, error) {
	for _, role := range []pageAccessRole{pageAccessRoleFullAccess, pageAccessRoleEdit, pageAccessRoleComment, pageAccessRoleView} {
		_, err := pageAccessDespiteHold(authorizeRequestedPageRole(app, principalID, pageID, role))
		if err == nil {
			return role, nil
		}
		if !isPermissionDenied(err) {
			return pageAccessRoleNone, err
		}
	}
	return pageAccessRoleNone, nil
}

// workspaceRoleOf is the person's role in the workspace, or "" when they are
// not one of its members.
func workspaceRoleOf(app core.App, principalID, workspaceID string) (string, error) {
	authorization, err := authorizeWorkspace(app, principalID, workspaceID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return authorization.Role, nil
}

func workspaceSharingPolicy(app core.App, workspaceID string) (storedOrganizationSharingSecurityPolicy, error) {
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return storedOrganizationSharingSecurityPolicy{}, errAccessRequestNotFound
	}
	if err != nil {
		return storedOrganizationSharingSecurityPolicy{}, err
	}
	if workspace.GetString("deletion_job_id") != "" {
		return storedOrganizationSharingSecurityPolicy{}, errAccessRequestNotFound
	}
	return loadEnforcedSharingSecurityPolicy(app, workspace.GetString("organization"))
}

// sharePrincipalIsWorkspaceMember reports whether a share's principal is
// already one of the workspace's members, so the share brings no guest.
func sharePrincipalIsWorkspaceMember(app core.App, organizationID, workspaceID, principalType, principalID string) (bool, error) {
	userID := ""
	switch principalType {
	case publicMutationPrincipalUser:
		userID = principalID
	case publicMutationPrincipalEmail:
		var err error
		if organizationID != "" {
			userID, err = sharingSecurityEmailMember(app, organizationID, workspaceID, principalID)
		} else {
			userID, err = pageShareEmailAccount(app, workspaceID, principalID)
		}
		if err != nil {
			return false, err
		}
	default:
		return true, nil
	}
	if userID == "" {
		return false, nil
	}
	role, err := workspaceRoleOf(app, userID, workspaceID)
	return role != "", err
}

// enforceGuestInvitePolicy refuses a share that brings a guest from someone
// who isn't the workspace's owner while the organization lets only owners
// invite guests; they ask an owner instead where they may (guestInviteRefusal).
func enforceGuestInvitePolicy(app core.App, authorization pageAuthorization, input publicMutationInput) error {
	if input.Action != publicMutationActionGrantPermission || authorization.Workspace.Role == workspaceRoleOwner {
		return nil
	}
	organizationID := authorization.Workspace.Organization.OrganizationID
	policy, err := loadEnforcedSharingSecurityPolicy(app, organizationID)
	if err != nil || policy.GuestInvites != sharingSecurityGuestInvitesOwners {
		return err
	}
	member, err := sharePrincipalIsWorkspaceMember(
		app, organizationID, authorization.Workspace.WorkspaceID, input.PrincipalType, input.PrincipalID,
	)
	if err != nil || member {
		return err
	}
	return guestInviteRefusal(policy)
}

type accessRequestApprovalKey struct{}

// withApprovedGuestInvite marks a share an owner approved, which the guest
// invite policy then lets through.
func withApprovedGuestInvite(ctx context.Context) context.Context {
	return context.WithValue(ctx, accessRequestApprovalKey{}, true)
}

func approvedGuestInvite(ctx context.Context) bool {
	approved, _ := ctx.Value(accessRequestApprovalKey{}).(bool)
	return approved
}

func requestPageAccess(app core.App, requesterID, pageID, roleName string) (accessRequestResponse, error) {
	wanted := accessRequestRoleFromName(roleName)
	if requesterID == "" || pageID == "" {
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "the page ID in the path is empty")
	}
	if wanted == pageAccessRoleNone || wanted == pageAccessRoleFullAccess {
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "role is view, comment or edit, not %q", roleName)
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return accessRequestResponse{}, errAccessRequestNotFound
	}
	if err != nil {
		return accessRequestResponse{}, err
	}
	if page.GetBool("notion_import_staging") { // one in the trash is asked for as any page (page_login_wall.go)
		return accessRequestResponse{}, errAccessRequestNotFound
	}
	workspaceID := page.GetString("workspace")
	current, err := pageAccessRoleOf(app, requesterID, pageID)
	if err != nil {
		return accessRequestResponse{}, err
	}
	if current >= wanted {
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "you can %s this page already", accessRequestRoleVerb(current))
	}
	role, err := workspaceRoleOf(app, requesterID, workspaceID)
	if err != nil {
		return accessRequestResponse{}, err
	}
	if role == "" {
		// Someone outside the workspace asks only while it takes such requests.
		policy, err := workspaceSharingPolicy(app, workspaceID)
		if err != nil {
			return accessRequestResponse{}, err
		}
		if policy.PageAccessRequests == 0 {
			return accessRequestResponse{}, errAccessRequestNotAllowed
		}
	}
	stored, fresh, err := upsertAccessRequest(app, storedAccessRequest{
		WorkspaceID: workspaceID, Kind: accessRequestKindPage, RequesterID: requesterID, PageID: pageID, Role: roleName,
	})
	if err != nil {
		return accessRequestResponse{}, err
	}
	// Asked again, a request no one was told of — one for a database's page
	// before its deciders were found — is told now.
	if !fresh {
		var told int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_notifications}} WHERE [[page_id]]={:page} AND [[activity_key]]={:key}`).
			Bind(dbx.Params{"page": pageID, "key": "access-request:" + stored.ID}).Row(&told); err != nil {
			return accessRequestResponse{}, err
		}
		fresh = told == 0
	}
	if fresh {
		if err := notifyPageAccessRequest(app, page, stored); err != nil {
			return accessRequestResponse{}, err
		}
	}
	return accessRequestResponseFor(app, stored, requesterID)
}

// requestGuestInvite asks the workspace's owners to let someone onto a page,
// or — asked from the share window of a database in it (DatabaseID), as that
// window's own shares are — to its database alone. An account asked for is one
// the person asking could share with, were they let to: anyone else is refused
// here, as their own share would be, and named to no one.
func requestGuestInvite(
	ctx context.Context, app core.App, requesterID, pageID string, input accessRequestGuestInput,
) (accessRequestResponse, error) {
	input.DatabaseID = strings.TrimSpace(input.DatabaseID)
	input.PrincipalType = strings.TrimSpace(input.PrincipalType)
	input.PrincipalID = strings.TrimSpace(input.PrincipalID)
	if input.PrincipalType == publicMutationPrincipalEmail {
		input.PrincipalID = normalizePageShareEmail(input.PrincipalID)
	}
	switch {
	case requesterID == "" || pageID == "":
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "the page ID in the path is empty")
	case input.PrincipalType != publicMutationPrincipalUser && input.PrincipalType != publicMutationPrincipalEmail:
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "principalType is user or email, not %q", input.PrincipalType)
	case input.PrincipalID == "" || len(input.PrincipalID) > accessRequestEmailRunes:
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "principalId names the person or address, 1–%d characters", accessRequestEmailRunes)
	case accessRequestRoleFromName(input.Role) == pageAccessRoleNone:
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "role is view, comment, edit or full_access, not %q", input.Role)
	}
	if input.PrincipalType == publicMutationPrincipalEmail {
		if _, ok := normalizeWorkspaceMemberEmail(input.PrincipalID); !ok {
			return accessRequestResponse{}, refuse(errAccessRequestInvalid, "principalId isn't an email address")
		}
	}
	message, ok := accessRequestMessage(input.Message)
	if !ok {
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "message is text of at most %d characters", accessRequestMessageRunes)
	}
	authorization, err := authorizeGuestInviteRequester(app, requesterID, pageID, input.DatabaseID)
	if err != nil {
		return accessRequestResponse{}, err
	}
	organizationID := authorization.Workspace.Organization.OrganizationID
	policy, err := loadEnforcedSharingSecurityPolicy(app, organizationID)
	if err != nil {
		return accessRequestResponse{}, err
	}
	// A restricted member the policy wants an owner's approval for is asked
	// for as a guest is (restricted_member_policy.go).
	restrictedApproval, err := restrictedShareNeedsApproval(app, authorization, input.PrincipalType, input.PrincipalID)
	if err != nil {
		return accessRequestResponse{}, err
	}
	// An owner, or anyone while members may invite guests, shares directly.
	if err := guestInviteRequestAllowed(authorization, policy, restrictedApproval); err != nil {
		return accessRequestResponse{}, err
	}
	member, err := sharePrincipalIsWorkspaceMember(
		app, organizationID, authorization.Workspace.WorkspaceID, input.PrincipalType, input.PrincipalID,
	)
	if err != nil {
		return accessRequestResponse{}, err
	}
	if member && !restrictedApproval {
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "principalId is a member of the workspace: share the page with them instead of asking")
	}
	if input.PrincipalType == publicMutationPrincipalUser {
		if _, err := accountShareBringsGuest(ctx, app, authorization, input.PrincipalID); err != nil {
			return accessRequestResponse{}, err
		}
	}
	stored, err := askGuestInvite(app, authorization.Page, storedAccessRequest{
		WorkspaceID: authorization.Workspace.WorkspaceID, Kind: accessRequestKindGuest, RequesterID: requesterID,
		PageID: pageID, ContainerID: input.DatabaseID,
		PrincipalType: input.PrincipalType, PrincipalID: input.PrincipalID, Role: input.Role, Message: message,
	})
	if err != nil {
		return accessRequestResponse{}, err
	}
	return accessRequestResponseFor(app, stored, requesterID)
}

// pageAccessRequestApprovers are the people with full access to the page — its private owner, people
// its shares give full access, the workspace's and teamspaces' owners who reach it — while an operation
// holds it too (page_access_hold.go), who decide once it is let go.
func pageAccessRequestApprovers(app core.App, page *core.Record, requesterID string) ([]string, error) {
	workspaceID := page.GetString("workspace")
	candidates := map[string]struct{}{}
	add := func(id string) {
		if id != "" && id != requesterID {
			candidates[id] = struct{}{}
		}
	}
	add(page.GetString(privatePageOwnerField))
	if workspace, err := app.FindRecordById(workspacesCollection, workspaceID); err == nil {
		add(workspacePermissionOwnerID(workspace))
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	ids := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[user_id]] FROM {{leafen_workspace_owner_members}} WHERE [[workspace_id]]={:workspaceId}
		UNION SELECT [[principal_id]] FROM {{leafen_teamspace_members}}
			WHERE [[workspace_id]]={:workspaceId} AND [[principal_type]]='user' AND [[role]]='owner'
		UNION SELECT [[principal_id]] FROM {{leafen_page_permissions}}
			WHERE [[page_id]]={:pageId} AND [[principal_type]]='user' AND [[role]]='full_access'
	`).Bind(dbx.Params{"workspaceId": workspaceID, "pageId": page.Id}).Column(&ids); err != nil {
		return nil, err
	}
	for _, id := range ids {
		add(id)
	}
	approvers := []string{}
	for id := range candidates {
		if _, err := pageAccessDespiteHold(authorizeRequestedPageRole(app, id, page.Id, pageAccessRoleFullAccess)); err == nil {
			approvers = append(approvers, id)
		} else if !isPermissionDenied(err) {
			return nil, err
		}
	}
	sort.Strings(approvers)
	return approvers, nil
}

// notifyPageAccessRequest tells the page's approvers in their inbox that
// access was requested.
func notifyPageAccessRequest(app core.App, page *core.Record, request storedAccessRequest) error {
	approvers, err := pageAccessRequestApprovers(app, page, request.RequesterID)
	if err != nil || len(approvers) == 0 {
		return err
	}
	target, err := pageNotificationTarget(app, page.Id)
	if err != nil {
		return err
	}
	stableID := func(parts ...string) string {
		digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
		return hex.EncodeToString(digest[:16])
	}
	now := time.Now().UTC().UnixMilli()
	projections := make([]productNotificationProjection, 0, len(approvers))
	for _, userID := range approvers {
		projections = append(projections, productNotificationProjection{
			ID: stableID("access-request", request.ID, userID), EventID: stableID("access-request-event", request.ID),
			WorkspaceID: request.WorkspaceID, UserID: userID, ActivityKey: "access-request:" + request.ID,
			Kind: "access_request", PageID: page.Id, ActorID: request.RequesterID, Title: page.GetString("title"),
			Preview: request.Role, Target: target, OccurredAt: now, Personal: true,
		})
	}
	// Every approver is told, a hundred at a time.
	for start := 0; start < len(projections); start += databaseRowNotificationBatch {
		if _, err := upsertProductNotifications(context.Background(), app, projections[start:min(start+databaseRowNotificationBatch, len(projections))], now); err != nil {
			return err
		}
	}
	tellPageAccessRequest(page, request, approvers)
	return nil
}

func grantAccessRequest(ctx context.Context, app core.App, deciderID string, request storedAccessRequest) error {
	switch request.Kind {
	case accessRequestKindMembership:
		_, err := admitWorkspaceMember(app, workspaceMemberAdmissionRequest{
			ActorID: deciderID, WorkspaceID: request.WorkspaceID, UserID: request.RequesterID,
		})
		return err
	case accessRequestKindMember:
		_, err := admitWorkspaceMember(app, workspaceMemberAdmissionRequest{
			ActorID: deciderID, WorkspaceID: request.WorkspaceID, Email: request.PrincipalID, ResolveByEmail: true,
		})
		return err
	case accessRequestKindGuest:
		// The person who asked shares, as they would have themselves.
		return grantAccessRequestShare(withApprovedGuestInvite(ctx), app, request.RequesterID, request,
			request.PrincipalType, request.PrincipalID)
	}
	// The page is shared with the person who asked as with anyone given it,
	// their account named as it asked (pageSharePrincipal).
	ctx = withSharedAccount(ctx, request.RequesterID)
	principalType, principalID, err := pageSharePrincipal(app, request.WorkspaceID, request.RequesterID)
	if err != nil {
		return err
	}
	// One already shared with the person, by account or by one of their
	// addresses, is raised to what they asked for rather than joined by a
	// second share; one already at least that stays.
	existing, found, err := existingAccessRequestShare(app, request)
	if err != nil {
		return err
	}
	if found {
		if publicMutationRoleRank(existing.Role) >= publicMutationRoleRank(request.Role) {
			return nil
		}
		return raiseAccessRequestShare(ctx, app, deciderID, request, existing.ID)
	}
	return grantAccessRequestShare(ctx, app, deciderID, request, principalType, principalID)
}

func publicMutationRoleRank(role string) int {
	switch role {
	case publicMutationRoleView:
		return 1
	case publicMutationRoleComment:
		return 2
	case publicMutationRoleEdit:
		return 3
	case publicMutationRoleFullAccess:
		return 4
	}
	return 0
}

type accessRequestShare struct {
	ID   string `db:"id"`
	Role string `db:"role"`
}

// existingAccessRequestShare is the page's direct share with the person who
// asked — by account, or by one of their confirmed addresses — at its
// highest role.
func existingAccessRequestShare(app core.App, request storedAccessRequest) (accessRequestShare, bool, error) {
	// Only an address that names them there opens a share by it to them: one
	// by an address nobody proved, raised, would still open to no one.
	addresses, err := accountEmailsIn(app, request.RequesterID, request.WorkspaceID)
	if err != nil {
		return accessRequestShare{}, false, err
	}
	normalized := make([]string, 0, len(addresses))
	for _, address := range addresses {
		if value := normalizePageShareEmail(address); value != "" {
			normalized = append(normalized, value)
		}
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return accessRequestShare{}, false, err
	}
	shares := []accessRequestShare{}
	if err := app.DB().NewQuery(`SELECT [[id]],[[role]] FROM {{leafen_page_permissions}}
		WHERE [[page_id]]={:pageId} AND (
			([[principal_type]]='user' AND [[principal_id]]={:userId})
			OR ([[principal_type]]='email' AND lower(trim([[principal_id]])) IN (SELECT [[value]] FROM json_each({:emails}))))
		ORDER BY [[id]]`).Bind(dbx.Params{
		"pageId": request.PageID, "userId": request.RequesterID, "emails": string(encoded),
	}).All(&shares); err != nil {
		return accessRequestShare{}, false, err
	}
	if len(shares) == 0 {
		return accessRequestShare{}, false, nil
	}
	best := shares[0]
	for _, share := range shares[1:] {
		if publicMutationRoleRank(share.Role) > publicMutationRoleRank(best.Role) {
			best = share
		}
	}
	return best, true, nil
}

func raiseAccessRequestShare(
	ctx context.Context, app core.App, actorID string, request storedAccessRequest, permissionID string,
) error {
	revision := 0
	stored, err := loadStoredPublicMutationState(app, request.PageID)
	if err == nil {
		revision = stored.Revision
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, _, err = executePublicMutationTransaction(ctx, app, actorID, request.PageID, publicMutationInput{
		RequestID: "access-request-" + request.ID, ExpectedRevision: revision,
		Action: publicMutationActionUpdatePermission, PermissionID: permissionID, Role: request.Role,
	})
	return err
}

func grantAccessRequestShare(
	ctx context.Context, app core.App, actorID string, request storedAccessRequest, principalType, principalID string,
) error {
	// A guest's request keeps the note written to the one invited, who gets
	// it with the share as if it had needed no approval.
	inviteMessage := ""
	if request.Kind == accessRequestKindGuest {
		inviteMessage = request.Message
	}
	revision := 0
	stored, err := loadStoredPublicMutationState(app, request.PageID)
	if err == nil {
		revision = stored.Revision
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, _, err = executePublicMutationTransaction(ctx, app, actorID, request.PageID, publicMutationInput{
		RequestID: "access-request-" + request.ID, ExpectedRevision: revision,
		Action: publicMutationActionGrantPermission, PrincipalType: principalType, PrincipalID: principalID,
		Role: request.Role, InviteMessage: inviteMessage,
	})
	return err
}
