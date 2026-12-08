package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database in a page opened alone has a share window of its own, as
// Notion's (seen 2026-12-06 in Chrome, two tabs at two times): the people it
// is shared with on its own, each with a role to change or take away; its
// page's people as one row, "〈page〉에 초대된 사용자 · 사용자 N명", the widest
// role among them; and how its page is open, which it is too. Its invite
// offers the page's roles and shares it with the person, a group of theirs or
// their email (database_share_access.go). The page's share window routes
// answer it, asked for the database (?database=<its ID>); its people are the
// database's own shares, and nothing of the page's sharing changes from it.

// readPublicMutationStateOrDatabase answers a page's share window, or its
// database's when the window asks for one.
func readPublicMutationStateOrDatabase(event *core.RequestEvent) error {
	if containerID := strings.TrimSpace(event.Request.URL.Query().Get("database")); containerID != "" {
		return readDatabaseShareWindow(event, containerID)
	}
	return readPublicMutationManagementState(event)
}

// mutatePublicVisibilityOrDatabase changes a page's sharing, or its
// database's when the window asks for one.
func mutatePublicVisibilityOrDatabase(event *core.RequestEvent) error {
	if containerID := strings.TrimSpace(event.Request.URL.Query().Get("database")); containerID != "" {
		return mutateDatabaseShare(event, containerID)
	}
	return mutatePublicVisibility(event)
}

func readDatabaseShareWindow(event *core.RequestEvent, containerID string) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	summary := event.Request.URL.Query().Get("summary") == "1"
	app := withAccessMemo(event.App)
	authorization, err := authorizeInlineDatabase(app, user.Id, pageID, containerID, pageAccessRoleView)
	if err != nil {
		return publicMutationRouteError(event, err, "state-authorization")
	}
	state, err := readDatabaseShareState(event.Request.Context(), app, authorization, containerID, !summary)
	if err != nil {
		return publicMutationRouteError(event, err, "state-read")
	}
	return event.JSON(http.StatusOK, publicMutationStateResponse{State: state})
}

// readDatabaseShareState is a database's share window: its own shares, its
// page's people as one row, how its page is open, and who may be invited.
func readDatabaseShareState(
	ctx context.Context, app core.App, authorization pageAuthorization, containerID string, includePrincipals bool,
) (publicMutationState, error) {
	pageID, workspaceID := authorization.Page.Id, authorization.Workspace.WorkspaceID
	revision, err := databaseShareRevision(app, containerID)
	if err != nil {
		return publicMutationState{}, err
	}
	state := publicMutationState{
		PageID: pageID, WorkspaceID: workspaceID, Permissions: []publicMutationPermission{}, Revision: revision,
		PrincipalOptions: []publicMutationPrincipalOption{}, AgentGrantScope: agentGrantScopeFullAccess,
		// How the database is open is how its page is: it changes there.
		GeneralAccessFixed: true,
	}
	manages := authorization.AccessRole >= pageAccessRoleFullAccess
	if err := populatePublicMutationPrincipalDirectory(ctx, app, authorization, "", includePrincipals && manages, &state); err != nil {
		return publicMutationState{}, err
	}
	options, err := sharingSecurityShareOptions(app, authorization.Workspace.Organization.OrganizationID)
	if err != nil {
		return publicMutationState{}, err
	}
	teamspaceSecurity, err := teamspacePageSecurity(app, pageID)
	if err != nil {
		return publicMutationState{}, err
	}
	// Its page is published from the page's own window; it says nothing of it.
	state.PublishingAllowed = options.Publishing && !teamspaceSecurity.DisablePublishing
	state.GuestsAllowed = options.Guests && !teamspaceSecurity.DisableGuests
	state.ExternalEmailAllowed = options.ExternalEmail && !teamspaceSecurity.DisableGuests
	if state.Permissions, err = loadDatabaseSharePermissions(ctx, app, workspaceID, pageID, containerID); err != nil {
		return publicMutationState{}, err
	}
	// Its "게시" tab publishes it alone (database_share_publish.go).
	if err := publicDatabaseSiteState(app, pageID, containerID, &state); err != nil {
		return publicMutationState{}, err
	}
	// Its page's people, and how it is open, for whoever reads the page.
	if authorization.DatabaseOnly == "" {
		page, err := authorizePage(app, authorization.Workspace.PrincipalID, pageID, permissionWorkspaceRead)
		if err != nil {
			return publicMutationState{}, err
		}
		page.AccessRole = max(page.AccessRole, min(authorization.AccessRole, pageAccessRoleEdit))
		holder, err := readPublicMutationState(ctx, app, page, "", "", true, false)
		if err != nil {
			return publicMutationState{}, err
		}
		state.WorkspaceName, state.Teamspace = holder.WorkspaceName, holder.Teamspace
		state.WorkspacePermission, state.WorkspaceInheritedRole = holder.WorkspacePermission, holder.WorkspaceInheritedRole
		state.WorkspaceOwnersHold, state.InheritedWebLink = holder.WorkspaceOwnersHold, holder.InheritedWebLink
		if state.AccessOwner.PrincipalID == "" {
			state.AccessOwner = holder.AccessOwner
		}
		if group, ok := databasePageShareGroup(app, page.Page, holder, authorization.Workspace.PrincipalID); ok {
			state.InheritedGroups = []publicMutationInheritedGroup{group}
		}
		if state.WebSharingEnabled = holder.WebSharingEnabled; state.WebSharingEnabled && holder.ShareLink != nil {
			state.InheritedWebLink = &publicMutationInheritedWebLink{
				PageID: pageID, PageTitle: pageResponseTitle(page.Page), Role: holder.ShareLink.Role, ExpiresAt: holder.ShareLink.ExpiresAt,
			}
			state.WebSharingEnabled = false
		}
	}
	state.ViewerRole = publicMutationRoleFor(authorization.AccessRole)
	if authorization.ContentOnly {
		state.ViewerRole = publicMutationRoleContentEdit
	}
	if _, state.ViewerGuest, err = publicMutationReaderSeesPeople(app, authorization); err != nil {
		return publicMutationState{}, err
	}
	state.CanManage = manages
	if !manages {
		return state, redactPublicMutationStateForReader(app, authorization, &state)
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return publicMutationState{}, err
	}
	state.EmailSends = notificationEmailConfigured(settings)
	return state, nil
}

// pageResponseTitle is a page's title as its share window's rows name it.
func pageResponseTitle(page *core.Record) string {
	return strings.TrimSpace(page.GetString("title"))
}

// loadDatabaseSharePermissions are a database's own shares as its share
// window's rows, the first made first.
func loadDatabaseSharePermissions(
	ctx context.Context, app core.App, workspaceID, pageID, containerID string,
) ([]publicMutationPermission, error) {
	stored := []storedPublicMutationPermission{}
	if err := app.DB().NewQuery(`
		SELECT [[permission]].[[id]],[[permission]].[[principal_type]],[[permission]].[[principal_id]],
			` + publicMutationPrincipalColumnsSQL + `,
			[[permission]].[[role]],[[permission]].[[created_at]], '' AS [[rule]], 0 AS [[rule_creator]],
			'' AS [[signup_seal]], '' AS [[invite_mail]]
		FROM {{leafen_database_shares}} [[permission]]
		` + publicMutationPrincipalJoinsSQL + `
		WHERE [[permission]].[[workspace_id]]={:workspaceId} AND [[permission]].[[page_id]]={:pageId}
			AND [[permission]].[[container_id]]={:containerId}
		ORDER BY [[permission]].[[created_at]],[[permission]].[[id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{
		"workspaceId": workspaceID, "pageId": pageID, "containerId": containerID, "limit": publicMutationPermissionWindow,
	}).All(&stored); err != nil {
		return nil, err
	}
	permissions := make([]publicMutationPermission, 0, len(stored))
	for _, permission := range stored {
		permissions = append(permissions, publicMutationPermission{
			ID: permission.ID, PrincipalType: permission.PrincipalType,
			PrincipalID: permission.PrincipalID, PrincipalLabel: permission.PrincipalLabel,
			PrincipalEmail: permission.PrincipalEmail, PrincipalUserID: permission.PrincipalUser, Role: permission.Role,
			Guest: permission.Guest, Restricted: permission.Restricted,
		})
	}
	return permissions, nil
}

// databasePageShareGroup is the row its page's people make in a database's
// share window: the page's own shares, those above it and its owner, but for
// whoever reads it, under the page's title, at the widest of their roles.
func databasePageShareGroup(
	app core.App, page *core.Record, holder publicMutationState, readerID string,
) (publicMutationInheritedGroup, bool) {
	group := publicMutationInheritedGroup{PageID: page.Id, PageTitle: pageResponseTitle(page), People: []publicMutationInheritedPerson{}}
	seen := map[string]bool{readerID: true}
	add := func(person publicMutationInheritedPerson) {
		key := person.PrincipalType + "\x00" + person.PrincipalID
		if person.UserID != "" {
			key = person.UserID
		}
		if seen[key] || seen[person.PrincipalID] {
			return
		}
		seen[key] = true
		group.People = append(group.People, person)
		if shareRoleRank(person.Role) > shareRoleRank(group.Role) {
			group.Role = person.Role
		}
	}
	if owner := holder.AccessOwner; owner.PrincipalID != "" {
		add(publicMutationInheritedPerson{
			PrincipalType: publicMutationPrincipalUser, PrincipalID: owner.PrincipalID, UserID: owner.PrincipalID,
			Label: owner.Label, Email: owner.Email, Role: firstNonEmpty(owner.Role, publicMutationRoleFullAccess),
		})
	}
	for _, permission := range holder.Permissions {
		add(publicMutationInheritedPerson{
			PrincipalType: permission.PrincipalType, PrincipalID: permission.PrincipalID, UserID: permission.PrincipalUserID,
			Label: permission.PrincipalLabel, Email: permission.PrincipalEmail, Role: permission.Role,
			Guest: permission.Guest, Restricted: permission.Restricted,
		})
	}
	for _, above := range holder.InheritedGroups {
		for _, person := range above.People {
			person.FromTitle = firstNonEmpty(person.FromTitle, above.PageTitle)
			add(person)
		}
	}
	group.Count = len(group.People)
	return group, group.Count > 0
}

// shareRoleRank orders a share's roles, the widest last: a database's own
// content edit between comment and edit (database_share_access.go).
func shareRoleRank(role string) int {
	return slices.Index([]string{publicMutationRoleView, publicMutationRoleComment, publicMutationRoleContentEdit, publicMutationRoleEdit,
		publicMutationRoleFullAccess}, role) + 1
}

// mutateDatabaseShare gives a database's share to someone, changes its role
// or takes it away, for someone with full access to the database; the
// answer is its share window as it is now.
func mutateDatabaseShare(event *core.RequestEvent, containerID string) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := publicMutationInput{}
	if err := event.BindBody(&input); err != nil {
		return publicMutationRouteError(event, bodyRefusal(errPublicMutationInvalid, "sharing change", err), "mutation-input")
	}
	normalizePublicMutationInput(&input)
	// The page's window's checks hold for its database's: one input, one set of
	// refusals, its own content edit checked as the edit it gives its content.
	role := input.Role
	if role == publicMutationRoleContentEdit {
		input.Role = publicMutationRoleEdit
	}
	if err := validatePublicMutationInput(input); err != nil {
		return publicMutationRouteError(event, err, "mutation-input")
	}
	input.Role = role
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	now := time.Now().UTC()
	var state publicMutationState
	err := event.App.RunInTransaction(func(txApp core.App) error {
		app := withAccessMemo(txApp)
		authorization, err := authorizeInlineDatabase(app, user.Id, pageID, containerID, pageAccessRoleFullAccess)
		if err != nil {
			return err
		}
		// A change made from the window as it was read: one read before another's change is told so.
		held, err := databaseShareRevision(app, containerID)
		if err != nil {
			return err
		}
		if held != input.ExpectedRevision {
			return errPublicMutationRevisionConflict
		}
		if err := applyDatabaseShare(app, authorization, containerID, input, now); err != nil {
			return err
		}
		// Read afresh: the change moves what was decided before it.
		state, err = readDatabaseShareState(event.Request.Context(), withAccessMemo(txApp), authorization, containerID, false)
		return err
	})
	if err != nil {
		return publicMutationRouteError(event, err, "mutation")
	}
	return event.JSON(http.StatusOK, publicMutationResponse{State: state, Operation: publicMutationOperation{
		ID: securityRandomID(), RequestID: input.RequestID, Action: input.Action, Status: publicMutationOperationCompleted,
		CreatedAt: now.UnixMilli(), UpdatedAt: now.UnixMilli(),
	}})
}

var errDatabaseShareNotFound = errors.New("database share not found")

// errDatabaseShareRole refuses a role a database's share can't give.
var errDatabaseShareRole = publicMutationRefused("role is view, comment, content_edit, edit or full_access")

// applyDatabaseShare makes one change of a database's own shares. Whom a
// share is given to is checked in the grant's own branch: no other change
// names anyone, and the operation list reads a check where it sits, so one
// made for every change would tell an agent a site's publish needs a person.
func applyDatabaseShare(app core.App, authorization pageAuthorization, containerID string, input publicMutationInput, now time.Time) error {
	role := input.Role
	params := dbx.Params{
		"id": input.PermissionID, "containerId": containerID, "pageId": authorization.Page.Id,
		"workspaceId": authorization.Workspace.WorkspaceID, "role": role, "now": now.UnixMilli(),
	}
	switch input.Action {
	case publicMutationActionPublishSite, publicMutationActionUnpublishSite:
		return applyDatabasePublish(app, authorization, containerID, input, now)
	case publicMutationActionGrantPermission:
		switch {
		case shareRoleRank(role) == 0:
			return errDatabaseShareRole
		case !databaseSharePrincipal(input.PrincipalType):
			return publicMutationFieldRefused(publicMutationFieldPrincipalType,
				"principalType is user, email or group: a database is shared with a person, a group or an email, not %q", input.PrincipalType)
		}
		return grantDatabaseShare(app, authorization, containerID, input, now)
	case publicMutationActionUpdatePermission:
		if shareRoleRank(role) == 0 {
			return errDatabaseShareRole
		}
		result, err := app.DB().NewQuery(`UPDATE {{leafen_database_shares}} SET [[role]]={:role},[[updated_at]]=MAX([[created_at]],{:now})
			WHERE [[id]]={:id} AND [[container_id]]={:containerId} AND [[page_id]]={:pageId}`).Bind(params).Execute()
		return databaseShareChanged(result, err)
	case publicMutationActionRemovePermission:
		result, err := app.DB().NewQuery(`DELETE FROM {{leafen_database_shares}}
			WHERE [[id]]={:id} AND [[container_id]]={:containerId} AND [[page_id]]={:pageId}`).Bind(params).Execute()
		return databaseShareChanged(result, err)
	default:
		return publicMutationRefused("a database's own sharing gives, changes or takes away a share, or publishes it")
	}
}

// databaseSharePrincipal tells whom a database's own share names: a person,
// a group or an email.
func databaseSharePrincipal(principalType string) bool {
	return principalType == publicMutationPrincipalUser || principalType == publicMutationPrincipalEmail ||
		principalType == publicMutationPrincipalGroup
}

func databaseShareChanged(result interface{ RowsAffected() (int64, error) }, err error) error {
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return errors.Join(err, errPublicMutationNotFound)
	}
	return nil
}

// grantDatabaseShare shares a database with a person, a group or an email,
// taking someone from outside in as a guest as a page's share does; sharing
// again changes the share it has. Whom it names its callers have checked: a
// change's input says someone of those three kinds (validatePublicMutationInput,
// databaseSharePrincipal), and an access request's grant names its requester.
func grantDatabaseShare(app core.App, authorization pageAuthorization, containerID string, input publicMutationInput, now time.Time) error {
	switch input.PrincipalType {
	case publicMutationPrincipalUser:
		if err := admitAccountShareGuest(app, authorization, input.PrincipalID); err != nil {
			return err
		}
	case publicMutationPrincipalEmail:
		input.PrincipalID = normalizePageShareEmail(input.PrincipalID)
		if err := admitEmailShareGuest(
			app, authorization.Workspace.Organization.OrganizationID, authorization.Workspace.WorkspaceID,
			authorization.Workspace.PrincipalID, input.PrincipalID,
		); err != nil {
			return err
		}
	}
	var existed int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_shares}}
		WHERE [[container_id]]={:containerId} AND [[principal_type]]={:type} AND [[principal_id]]={:principal}`).Bind(dbx.Params{
		"containerId": containerID, "type": input.PrincipalType, "principal": input.PrincipalID,
	}).Row(&existed); err != nil {
		return err
	}
	shareID := securityRandomID()
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_database_shares}}
			([[id]],[[workspace_id]],[[page_id]],[[container_id]],[[principal_type]],[[principal_id]],[[role]],
			 [[created_by]],[[created_at]],[[updated_at]])
		VALUES ({:id},{:workspaceId},{:pageId},{:containerId},{:type},{:principal},{:role},{:actor},{:now},{:now})
		ON CONFLICT ([[container_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
			[[role]]=excluded.[[role]],[[page_id]]=excluded.[[page_id]],[[workspace_id]]=excluded.[[workspace_id]],
			[[updated_at]]=MAX([[created_at]],excluded.[[updated_at]])
	`).Bind(dbx.Params{
		"id": shareID, "workspaceId": authorization.Workspace.WorkspaceID, "pageId": authorization.Page.Id,
		"containerId": containerID, "type": input.PrincipalType, "principal": input.PrincipalID, "role": input.Role,
		"actor": authorization.Workspace.PrincipalID, "now": now.UnixMilli(),
	}).Execute(); err != nil {
		return err
	}
	if existed > 0 {
		return nil
	}
	invited := ""
	switch input.PrincipalType {
	case publicMutationPrincipalUser:
		invited = input.PrincipalID
	case publicMutationPrincipalEmail:
		account, err := pageShareEmailAccount(app, authorization.Workspace.WorkspaceID, input.PrincipalID)
		if err != nil {
			return err
		}
		invited = account
	}
	return notifyDatabaseShareInvite(app, authorization, containerID, invited, shareID, now, input.InviteMessage)
}

// notifyDatabaseShareInvite tells someone a database was shared with them,
// naming it and opening it alone, as a page's invite tells of the page.
func notifyDatabaseShareInvite(
	app core.App, authorization pageAuthorization, containerID, userID, shareID string, now time.Time, message string,
) error {
	actorID := authorization.Workspace.PrincipalID
	if userID == "" || userID == actorID {
		return nil
	}
	names, err := databaseContainerNames(app, []string{containerID})
	if err != nil {
		return err
	}
	title := names[containerID].Title
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
		ID: stableNotificationID("database-share-invite", containerID, shareID, userID), EventID: stableNotificationID("database-share-invite-event", containerID, shareID),
		WorkspaceID: authorization.Workspace.WorkspaceID, UserID: userID, ActivityKey: pageInviteActivityPrefix + shareID,
		Kind: "invite", PageID: authorization.Page.Id, ActorID: actorID, Title: title, Preview: message,
		Target: "/p/" + containerID, OccurredAt: now.UnixMilli(), Personal: true,
	}}, now.UnixMilli())
	return err
}

// stableNotificationID names a notice by what it is about, so telling it again
// replaces it.
func stableNotificationID(parts ...string) string {
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(digest[:16])
}

// databaseShareRevision is the revision of a database's own shares and site
// its window reads and a change names: the last time one of them changed.
func databaseShareRevision(app core.App, containerID string) (int, error) {
	var revision int
	err := app.DB().NewQuery(`SELECT COALESCE(MAX([[updated_at]]), 0) FROM {{leafen_database_shares}} WHERE [[container_id]] = {:containerId}`).
		Bind(dbx.Params{"containerId": containerID}).Row(&revision)
	if err != nil {
		return 0, err
	}
	site, err := databaseSiteRevision(app, containerID)
	return max(revision, site), err
}
