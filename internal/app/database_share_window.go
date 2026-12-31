package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database in a page opened alone has a share window of its own: the
// people it is shared with on its own, each with a role to change or take away; its
// page's people as one row, "〈page〉에 초대된 사용자 · 사용자 N명", the widest
// role among them, naming its first people and the rest as it opens, no one
// said twice (database_share_window_covered.go); and how
// its page is open, which it is too. Its invite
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
	// Read twice, into the change and into which of a site's fields it sent (withPublicSiteFieldsSent).
	if err := rereadableRequestBody(event); err != nil {
		return publicMutationRouteError(event, bodyRefusal(errPublicMutationInvalid, "sharing change", err), "mutation-input")
	}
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
	// Its shares and the people to invite are read on a window at a time, as a page's are.
	read, err := askedShareWindowRead(event)
	if err == nil && read.Of.Type != "" {
		err = publicMutationRefused("permissionsOf reads a page's own share window")
	}
	if err != nil {
		return publicMutationRouteError(event, err, "state-cursors")
	}
	state, err := readDatabaseShareState(event.Request.Context(), app, authorization, containerID, read, !summary)
	if err != nil {
		return publicMutationRouteError(event, err, "state-read")
	}
	return event.JSON(http.StatusOK, publicMutationStateResponse{State: state})
}

// readDatabaseShareState is a database's share window: its own shares, its
// page's people as one row, how its page is open, and who may be invited. A
// cursor reads on the one list it names, as a page's share window does.
func readDatabaseShareState(
	ctx context.Context, app core.App, authorization pageAuthorization, containerID string,
	read shareWindowRead, includePrincipals bool,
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
	if err := populatePublicMutationPrincipalDirectory(
		ctx, app, authorization, read, includePrincipals && manages && read.Permission == "", &state,
	); err != nil {
		return publicMutationState{}, err
	}
	if err := populateShareTurnedOff(app, authorization, &state); err != nil {
		return publicMutationState{}, err
	}
	if !read.ofInvitees() {
		if err := populateDatabaseSharePermissions(ctx, app, authorization, containerID, read.Permission, &state); err != nil {
			return publicMutationState{}, err
		}
	}
	// Its "게시" tab publishes it alone (database_share_publish.go).
	if err := publicDatabaseSiteState(app, pageID, containerID, &state); err != nil {
		return publicMutationState{}, err
	}
	// Its page's people, and how it is open, for whoever reads the page; a
	// window read on from a cursor carries its list alone.
	if authorization.DatabaseOnly == "" && read == (shareWindowRead{}) {
		page, holder, group, grouped, err := readDatabasePageShareRow(ctx, app, authorization, containerID)
		if err != nil {
			return publicMutationState{}, err
		}
		state.WorkspaceName, state.Teamspace = holder.WorkspaceName, holder.Teamspace
		state.WorkspacePermission, state.WorkspaceInheritedRole = holder.WorkspacePermission, holder.WorkspaceInheritedRole
		state.WorkspaceOwnersHold, state.InheritedWebLink = holder.WorkspaceOwnersHold, holder.InheritedWebLink
		// Its page's site shows it too, where it isn't published alone.
		if !state.Published {
			state.Published, state.SitePath = holder.Published, holder.SitePath
		}
		if state.AccessOwner.PrincipalID == "" {
			state.AccessOwner = holder.AccessOwner
		}
		// The row names its first people, as a page above's row does; the
		// rest are read as it opens (readDatabasePageGroupPeople).
		if grouped {
			group.People = group.People[:min(len(group.People), publicMutationInheritedPeopleWindow)]
			state.InheritedGroups = []publicMutationInheritedGroup{group}
		}
		if state.WebSharingEnabled = holder.WebSharingEnabled; state.WebSharingEnabled && holder.ShareLink != nil {
			state.InheritedWebLink = &publicMutationInheritedWebLink{
				PageID: pageID, PageTitle: strings.TrimSpace(pageTitleAsRead(app, authorization.Workspace.PrincipalID, page.Page)), Role: holder.ShareLink.Role, ExpiresAt: holder.ShareLink.ExpiresAt,
			}
			state.WebSharingEnabled = false
		}
	}
	state.ViewerRole = databaseReaderRole(authorization)
	if _, state.ViewerGuest, err = publicMutationReaderSeesPeople(app, authorization); err != nil {
		return publicMutationState{}, err
	}
	state.CanManage = manages
	if !manages {
		return state, redactPublicMutationStateForReader(app, authorization, &state)
	}
	state.ContentEdit = true
	if state.ViewerAccess, err = databaseShareOtherAccess(app, authorization, containerID, authorization.Workspace.PrincipalID, ""); err != nil {
		return publicMutationState{}, err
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
	ctx, err := withPublicSiteFieldsSent(withServerPersonShared(event, user.Id, input), event, input)
	if err != nil {
		return publicMutationRouteError(event, err, "mutation-input")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	now := time.Now().UTC()
	var authorization pageAuthorization
	change := func(txApp core.App) error {
		app := withAccessMemo(txApp)
		var err error
		authorization, err = authorizeInlineDatabase(app, user.Id, pageID, containerID, pageAccessRoleFullAccess)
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
		return applyDatabaseShare(ctx, app, authorization, containerID, input, now)
	}
	// A key's call, an agent's or an app's, asks its person first, as one that
	// changes a page's sharing does (user_key_acting_ask.go).
	if err := rehearseBeforeAsking(event, change); err != nil {
		return publicMutationRouteError(event, err, "mutation")
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	err = event.App.RunInTransaction(change)
	if err != nil {
		return publicMutationRouteError(event, err, "mutation")
	}
	// Read afresh once the change is in, by whoever made it, in a read
	// snapshot of its own: the change moves what was decided before it, and
	// the window's people are read off the one write connection every change
	// waits for.
	var state publicMutationState
	var alreadyHas *publicMutationOtherAccess
	if err := runReadSnapshot(event.Request.Context(), event.App, func(readApp core.App) error {
		app := withAccessMemo(readApp)
		if state, err = readDatabaseShareState(event.Request.Context(), app, authorization, containerID, shareWindowRead{}, false); err == nil {
			alreadyHas, err = databaseShareAlreadyHas(event.Request.Context(), app, authorization, containerID, input, state)
		}
		return err
	}); err != nil {
		return publicMutationRouteError(event, err, "mutation-read")
	}
	return event.JSON(http.StatusOK, publicMutationResponse{State: state, AlreadyHas: alreadyHas, Operation: publicMutationOperation{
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
func applyDatabaseShare(ctx context.Context, app core.App, authorization pageAuthorization, containerID string, input publicMutationInput, now time.Time) error {
	// Followed as a page's sharing is (database_share_follow.go); a grant is
	// noted where every grant goes (grantDatabaseShare), once.
	if input.Action != publicMutationActionGrantPermission {
		if err := noteDatabaseSharesChanged(app, authorization.Workspace.WorkspaceID); err != nil {
			return err
		}
	}
	role := input.Role
	params := dbx.Params{
		"id": input.PermissionID, "containerId": containerID, "pageId": authorization.Page.Id,
		"workspaceId": authorization.Workspace.WorkspaceID, "role": role, "now": now.UnixMilli(),
		"makesPages": sharePageMakingAsked(input.CreatePages),
	}
	// A share given, changed or taken away leaves its lines in the audit log
	// (page_share_audit.go), a grant's where every grant goes.
	audited := func(change func() error) error {
		return auditDatabaseSharing(app, authorization, containerID, now, change)
	}
	switch input.Action {
	case publicMutationActionPublishSite, publicMutationActionUnpublishSite:
		return applyDatabasePublish(ctx, app, authorization, containerID, input, now)
	case publicMutationActionGrantPermission:
		switch {
		case shareRoleRank(role) == 0:
			return errDatabaseShareRole
		case !databaseSharePrincipal(input.PrincipalType):
			return publicMutationFieldRefused(publicMutationFieldPrincipalType,
				"principalType is user, email or group: a database is shared with a person, a group or an email, not %q", input.PrincipalType)
		}
		return grantDatabaseShare(ctx, app, authorization, containerID, input, now)
	case publicMutationActionUpdatePermission:
		if shareRoleRank(role) == 0 {
			return errDatabaseShareRole
		}
		held, err := loadDatabaseShareHeld(app, authorization, containerID, input.PermissionID)
		if err != nil {
			return err
		}
		if err := enforcePublicMutationDLP(app, authorization, held, dlpOutboundExternalSharing); err != nil {
			return err
		}
		return audited(func() error {
			result, err := app.DB().NewQuery(`UPDATE {{leafen_database_shares}} SET [[role]]={:role},[[updated_at]]=MAX([[created_at]],{:now}),
					` + sharePageMakingSetSQL + `
				WHERE [[id]]={:id} AND [[container_id]]={:containerId} AND [[page_id]]={:pageId}`).Bind(params).Execute()
			if err := databaseShareChanged(result, err); err != nil {
				return err
			}
			return settleDatabasePersonShares(app, authorization, containerID, held, role, now)
		})
	case publicMutationActionRemovePermission:
		held, err := loadDatabaseShareHeld(app, authorization, containerID, input.PermissionID)
		if err != nil {
			return err
		}
		return audited(func() error {
			result, err := app.DB().NewQuery(`DELETE FROM {{leafen_database_shares}}
				WHERE [[id]]={:id} AND [[container_id]]={:containerId} AND [[page_id]]={:pageId}`).Bind(params).Execute()
			if err := databaseShareChanged(result, err); err != nil {
				return err
			}
			return settleDatabasePersonShares(app, authorization, containerID, held, "", now)
		})
	default:
		return publicMutationRefused("a database's own sharing gives, changes or takes away a share, or publishes it")
	}
}

// loadDatabaseShareHeld is whom a database's share names, as a change's
// input names them. A change of its role is checked as a page's share's is
// (enforcePublicMutationPolicies): one held by someone outside the
// organization is sharing outside it, which its data loss prevention policy
// may keep out.
func loadDatabaseShareHeld(app core.App, authorization pageAuthorization, containerID, shareID string) (publicMutationInput, error) {
	held := publicMutationInput{}
	err := app.DB().NewQuery(`SELECT [[principal_type]],[[principal_id]] FROM {{leafen_database_shares}}
		WHERE [[id]]={:id} AND [[container_id]]={:containerId} AND [[page_id]]={:pageId}`).Bind(dbx.Params{
		"id": shareID, "containerId": containerID, "pageId": authorization.Page.Id,
	}).Row(&held.PrincipalType, &held.PrincipalID)
	if errors.Is(err, sql.ErrNoRows) {
		return held, errPublicMutationNotFound
	}
	return held, err
}

// settleDatabasePersonShares is settlePersonShares for a database's share.
func settleDatabasePersonShares(app core.App, authorization pageAuthorization, containerID string, held publicMutationInput, role string, now time.Time) error {
	return settlePersonShares(app, databaseShareHolder, authorization.Workspace.WorkspaceID, containerID, authorization.Workspace.PrincipalID,
		held.PrincipalType, held.PrincipalID, role, now)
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
// Every grant of a database's own share — from its share window, a link put
// in another service, an approved access request — meets here, so here it
// passes the rules a page's share is given by (enforceShareChange): sharing
// outside the organization, guests, who may invite them, data protection.
// The window let anyone with full access to the database share it with
// anyone, whatever the organization's sharing settings said.
func grantDatabaseShare(ctx context.Context, app core.App, authorization pageAuthorization, containerID string, input publicMutationInput, now time.Time) error {
	return auditDatabaseSharing(app, authorization, containerID, now, func() error {
		return giveDatabaseShare(ctx, app, authorization, containerID, input, now)
	})
}

func giveDatabaseShare(ctx context.Context, app core.App, authorization pageAuthorization, containerID string, input publicMutationInput, now time.Time) error {
	if input.PrincipalType == publicMutationPrincipalEmail {
		input.PrincipalID = normalizePageShareEmail(input.PrincipalID)
	}
	if err := enforceShareChange(ctx, app, authorization, input); err != nil {
		return err
	}
	// A request's approval gives it too, followed as the window's changes are (database_share_follow.go).
	if err := noteDatabaseSharesChanged(app, authorization.Workspace.WorkspaceID); err != nil {
		return err
	}
	switch input.PrincipalType {
	case publicMutationPrincipalUser:
		if err := admitAccountShareGuest(ctx, app, authorization, input.PrincipalID); err != nil {
			return err
		}
	case publicMutationPrincipalEmail:
		if err := admitEmailShareGuest(
			app, authorization.Workspace.Organization.OrganizationID, authorization.Workspace.WorkspaceID,
			authorization.Workspace.PrincipalID, input.PrincipalID,
		); err != nil {
			return err
		}
	}
	storedType, stored, err := storedSharePrincipal(app, databaseShareHolder, authorization.Workspace.WorkspaceID, containerID, input.PrincipalType, input.PrincipalID)
	if err != nil {
		return err
	}
	existed := stored != ""
	if existed {
		// Sharing again changes the share it already has with them, by whichever name it has them.
		input.PrincipalType, input.PrincipalID = storedType, stored
	}
	if !existed {
		if err := admitShareGroup(app, authorization, input); err != nil {
			return err
		}
	}
	shareID := securityRandomID()
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_database_shares}}
			([[id]],[[workspace_id]],[[page_id]],[[container_id]],[[principal_type]],[[principal_id]],[[role]],
			 [[created_by]],[[created_at]],[[updated_at]],[[makes_pages]])
		VALUES ({:id},{:workspaceId},{:pageId},{:containerId},{:type},{:principal},{:role},{:actor},{:now},{:now},COALESCE({:makesPages},0))
		ON CONFLICT ([[container_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
			` + sharePageMakingSetSQL + `,[[role]]=excluded.[[role]],[[page_id]]=excluded.[[page_id]],[[workspace_id]]=excluded.[[workspace_id]],
			[[updated_at]]=MAX([[created_at]],excluded.[[updated_at]])
	`).Bind(dbx.Params{
		"id": shareID, "workspaceId": authorization.Workspace.WorkspaceID, "pageId": authorization.Page.Id,
		"containerId": containerID, "type": input.PrincipalType, "principal": input.PrincipalID, "role": input.Role,
		"actor": authorization.Workspace.PrincipalID, "now": now.UnixMilli(), "makesPages": sharePageMakingAsked(input.CreatePages),
	}).Execute(); err != nil {
		return err
	}
	if err := keepOneShareOf(app, databaseShareHolder, authorization.Workspace.WorkspaceID, containerID, input.PrincipalType, input.PrincipalID); err != nil {
		return err
	}
	if existed {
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
// naming it and opening it alone, as a page's invite tells of the page; given
// again soon after it was taken away, it takes the place of the person's
// recent invitation to the database, as a page's does (replaceEarlierInvite).
func notifyDatabaseShareInvite(
	app core.App, authorization pageAuthorization, containerID, userID, shareID string, now time.Time, message string,
) error {
	actorID := authorization.Workspace.PrincipalID
	if userID == "" || userID == actorID {
		return nil
	}
	names, err := databaseContainerNamesFor(app, readerCloser(app, userID), []string{containerID})
	if err != nil {
		return err
	}
	title := names[containerID].Title
	activityKey, target := pageInviteActivityPrefix+shareID, pagePathPrefix+containerID
	if err := replaceEarlierInvite(app, authorization.Workspace.WorkspaceID, authorization.Page.Id, target, userID, activityKey, now); err != nil {
		return err
	}
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
		ID: stableNotificationID("database-share-invite", containerID, shareID, userID), EventID: stableNotificationID("database-share-invite-event", containerID, shareID),
		WorkspaceID: authorization.Workspace.WorkspaceID, UserID: userID, ActivityKey: activityKey,
		Kind: "invite", PageID: authorization.Page.Id, ActorID: actorID, Title: title, Preview: message,
		Target: target, OccurredAt: now.UnixMilli(), Personal: true,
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
