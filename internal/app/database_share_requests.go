package app

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database in a page is asked for on its own: its address, or a linked
// view's whose source it is, asks those with full access to the database —
// its page's, or its own shares' — for it alone, and approving it shares the
// database with the person who asked, the page staying closed to them
// (database_share_access.go). The request keeps its page and names the
// database (container_id); everyone reads it under the database's name and
// address.

// databaseAskedAt is the database of a page an address asks for alone: a
// database of its own sources inside the page; none for the page's own
// address, a full-page database, which is its page, or anything else in it.
func databaseAskedAt(app core.App, address, pageID string) (string, error) {
	if address == "" || address == pageID {
		return "", nil
	}
	found, err := databaseAddressRecord(app, address)
	if err != nil || found.ID == "" || found.PageID != pageID {
		return "", err
	}
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if err != nil || page.GetString("kind") == pageKindDatabase || isDatabaseRowPageRecord(page) {
		return "", err
	}
	held, err := pageHoldsDatabase(app, pageID, found.ID)
	if err != nil || !held {
		return "", err
	}
	return found.ID, nil
}

// authorizeRequestDecider authorizes someone who may decide a page's
// request: full access to the page, or to the database the request asks for.
func authorizeRequestDecider(app core.App, principalID string, request storedAccessRequest) (pageAuthorization, error) {
	if request.ContainerID == "" {
		return authorizeRequestedPageRole(app, principalID, request.PageID, pageAccessRoleFullAccess)
	}
	return authorizeInlineDatabase(app, principalID, request.PageID, request.ContainerID, pageAccessRoleFullAccess)
}

// databaseRoleOf is the widest role someone has on a database of a page now:
// the page's, or its own shares'.
func databaseRoleOf(app core.App, principalID, pageID, containerID string) (pageAccessRole, error) {
	authorization, err := pageAccessDespiteHold(authorizeInlineDatabase(app, principalID, pageID, containerID, pageAccessRoleView))
	if isPermissionDenied(err) {
		return pageAccessRoleNone, nil
	}
	return authorization.AccessRole, err
}

// requestDatabaseAccess asks for a database of a page alone, as
// requestPageAccess asks for a page.
func requestDatabaseAccess(app core.App, requesterID, pageID, containerID, roleName string) (accessRequestResponse, error) {
	wanted := accessRequestRoleFromName(roleName)
	if wanted == pageAccessRoleNone || wanted == pageAccessRoleFullAccess {
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "role is view, comment or edit, not %q", roleName)
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && page.GetBool("notion_import_staging") {
		return accessRequestResponse{}, errAccessRequestNotFound
	}
	if err != nil {
		return accessRequestResponse{}, err
	}
	current, err := databaseRoleOf(app, requesterID, pageID, containerID)
	if err != nil {
		return accessRequestResponse{}, err
	}
	if current >= wanted {
		return accessRequestResponse{}, refuse(errAccessRequestInvalid, "you can %s this database already", accessRequestRoleVerb(current))
	}
	workspaceID := page.GetString("workspace")
	if role, err := workspaceRoleOf(app, requesterID, workspaceID); err != nil {
		return accessRequestResponse{}, err
	} else if role == "" {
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
		WorkspaceID: workspaceID, Kind: accessRequestKindPage, RequesterID: requesterID, PageID: pageID,
		Role: roleName, ContainerID: containerID,
	})
	if err != nil {
		return accessRequestResponse{}, err
	}
	if fresh {
		if err := notifyDatabaseAccessRequest(app, page, stored); err != nil {
			return accessRequestResponse{}, err
		}
	}
	return accessRequestResponseFor(app, stored, requesterID)
}

// notifyDatabaseAccessRequest tells those with full access to the database
// in their inbox, naming it and opening it alone.
func notifyDatabaseAccessRequest(app core.App, page *core.Record, request storedAccessRequest) error {
	candidates, err := pageAccessRequestApprovers(app, page, request.RequesterID)
	if err != nil {
		return err
	}
	shared := []string{}
	if err := app.DB().NewQuery(`SELECT [[principal_id]] FROM {{leafen_database_shares}}
		WHERE [[container_id]]={:containerId} AND [[page_id]]={:pageId} AND [[principal_type]]='user' AND [[role]]='full_access'`).
		Bind(dbx.Params{"containerId": request.ContainerID, "pageId": page.Id}).Column(&shared); err != nil {
		return err
	}
	seen := map[string]bool{request.RequesterID: true}
	approvers := []string{}
	for _, id := range append(candidates, shared...) {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, err := pageAccessDespiteHold(authorizeRequestDecider(app, id, request)); err == nil {
			approvers = append(approvers, id)
		} else if !isPermissionDenied(err) {
			return err
		}
	}
	sort.Strings(approvers)
	if len(approvers) == 0 {
		return nil
	}
	now := time.Now().UTC().UnixMilli()
	projections := make([]productNotificationProjection, 0, len(approvers))
	for _, userID := range approvers {
		names, err := databaseContainerNamesFor(app, readerCloser(app, userID), []string{request.ContainerID})
		if err != nil {
			return err
		}
		projections = append(projections, productNotificationProjection{
			ID: stableNotificationID("access-request", request.ID, userID), EventID: stableNotificationID("access-request-event", request.ID),
			WorkspaceID: request.WorkspaceID, UserID: userID, ActivityKey: "access-request:" + request.ID,
			Kind: "access_request", PageID: page.Id, ActorID: request.RequesterID, Title: names[request.ContainerID].Title,
			Preview: request.Role, Target: pagePathPrefix + request.ContainerID, OccurredAt: now, Personal: true,
		})
	}
	// Every approver is told, a hundred at a time.
	for start := 0; start < len(projections); start += databaseRowNotificationBatch {
		if _, err := upsertProductNotifications(context.Background(), app, projections[start:min(start+databaseRowNotificationBatch, len(projections))], now); err != nil {
			return err
		}
	}
	// The other services tell every approver the same.
	names, err := databaseContainerNamesFor(app, namedForEveryone, []string{request.ContainerID})
	if err != nil {
		return err
	}
	tellAccessRequest(request, pageLinkKindDatabase, names[request.ContainerID].Title, pagePathPrefix+request.ContainerID, approvers)
	return nil
}

// grantAccessRequestOrDatabase grants an approved request: a page's,
// a member's or a guest's as grantAccessRequest does, and one for a database
// by its own share, to the person who asked as a page is shared with them
// (pageSharePrincipal), by the rules a page's share is given by
// (grantDatabaseShare) — raised to the role given where they have less,
// never lowered. A guest's asked for from the database's share window shares
// the database as that window would have, by the person who asked.
func grantAccessRequestOrDatabase(ctx context.Context, app core.App, deciderID string, request storedAccessRequest) error {
	if request.ContainerID == "" || request.Kind != accessRequestKindPage && request.Kind != accessRequestKindGuest {
		return grantAccessRequest(ctx, app, deciderID, request)
	}
	if request.Kind == accessRequestKindGuest {
		asker, err := authorizeRequestDecider(app, request.RequesterID, request)
		if err != nil {
			return err
		}
		return grantDatabaseShare(withApprovedGuestInvite(ctx), app, asker, request.ContainerID, publicMutationInput{
			Action: publicMutationActionGrantPermission, PrincipalType: request.PrincipalType, PrincipalID: request.PrincipalID,
			Role: request.Role, InviteMessage: request.Message,
		}, time.Now().UTC())
	}
	decider, err := authorizeRequestDecider(app, deciderID, request)
	if err != nil {
		return err
	}
	if shared, err := databaseShareRole(app, request.WorkspaceID, request.PageID, request.ContainerID, request.RequesterID); err != nil ||
		shared >= accessRequestRoleFromName(request.Role) {
		return err
	}
	principalType, principalID, err := pageSharePrincipal(app, request.WorkspaceID, request.RequesterID)
	if err != nil {
		return err
	}
	input := publicMutationInput{
		Action: publicMutationActionGrantPermission, PrincipalType: principalType, PrincipalID: principalID, Role: request.Role,
	}
	return grantDatabaseShare(withSharedAccount(ctx, request.RequesterID), app, decider, request.ContainerID, input, time.Now().UTC())
}

// accessRequestDatabaseNamed names a database's request where its reader is
// told what it asks for: the database's name as they have it, and its
// address in place of its page's.
func accessRequestDatabaseNamed(app core.App, viewerID string, request storedAccessRequest, response *accessRequestResponse) error {
	response.PageID = request.ContainerID
	names, err := databaseContainerNamesFor(app, readerCloser(app, viewerID), []string{request.ContainerID})
	if err == nil {
		response.PageTitle = names[request.ContainerID].Title
	}
	return err
}
