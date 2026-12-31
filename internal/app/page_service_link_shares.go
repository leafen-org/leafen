package app

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servicelinks"
)

// Sharing a page's link from another service (internal/servicelinks): the
// person who put a link to a page or a database where some people can't open
// it said yes to giving them access, and it is given as its share window
// gives it — by the person who shares, with full access, no more than edit,
// by its organization's sharing rules and guest policy, each told in their
// inbox as for any share — a page and a full-page database by the page's
// share, a database in a page by its own (database_share_window.go). Someone
// who opens it already at the role or above keeps what they have; one shared
// with it lower, by account or by an address of theirs, is raised. An agent's
// share goes as its key's own share would: only with its person's yes where
// its connection asks, and at a grade that changes how pages are shared; an
// app's only with the person's yes, where they let it change the pages of
// the workspace.

// sharePageLink gives a share's people access to what its link names.
func sharePageLink(ctx context.Context, app core.App, share servicelinks.Share) (servicelinks.Shared, error) {
	shared := servicelinks.Shared{Given: []string{}, Refused: map[string]servicelinks.Refusal{}}
	if !share.Yes() {
		return shared, servicelinks.Refusal{Reason: servicelinks.Unasked, Code: errorCodeUserKeyApprovalRequired,
			Message: "Sharing opens it to more people: its person is asked first."}
	}
	role := pageLinkShareRole(share.Role)
	if role == "" {
		return shared, servicelinks.Refusal{Reason: servicelinks.NotPermitted, Code: errorCodePublicMutationInvalid,
			Message: "A link is shared as reader, commenter or writer."}
	}
	thing, err := pageLinkThingAt(app, share.Address)
	if err != nil {
		return shared, err
	}
	if thing.id == "" {
		return shared, servicelinks.Refusal{Reason: servicelinks.Deleted, Code: errorCodePageNotFound, Message: "Page not found."}
	}
	if refusal, err := pageLinkActorRefusal(ctx, app, share.Actor, thing); err != nil {
		return shared, err
	} else if refusal != nil {
		return shared, *refusal
	}
	standing, err := pageLinkShareStanding(ctx, app, thing, share.People, pageAccessRoleFromTeamspaceRole(role))
	if err != nil {
		return shared, err
	}
	actorID := share.Actor.UserID
	// A person's own yes gives each share as one of their edits from the
	// share window would be: the work behind people's changes waits for it
	// (write_lane.go). An agent's or app's goes as their calls do.
	byPerson := servicelinks.SaidOf(share.Actor) == servicelinks.SaidByPerson
	done := map[string]bool{}
	for _, userID := range share.People {
		if err := ctx.Err(); err != nil {
			return shared, err
		}
		if done[userID] {
			continue
		}
		done[userID] = true
		if stands := standing[userID]; stands.refusal != nil {
			shared.Refused[userID] = *stands.refusal
			continue
		} else if stands.holds {
			shared.Given = append(shared.Given, userID)
			continue
		}
		edited := func() {}
		if byPerson {
			edited = writeAsPersonEdit()
		}
		err = sharePageLinkWith(ctx, app, actorID, thing, userID, role)
		edited()
		if refusal, whole := pageLinkShareRefusal(err); refusal != nil {
			if whole {
				return shared, *refusal
			}
			shared.Refused[userID] = *refusal
			continue
		}
		if err != nil {
			return shared, err
		}
		shared.Given = append(shared.Given, userID)
	}
	return shared, nil
}

// pageLinkShareRole is a link's role as the pages' sharing names it: no
// more than edit.
func pageLinkShareRole(role servicelinks.Role) string {
	switch role {
	case servicelinks.Reader:
		return publicMutationRoleView
	case servicelinks.Commenter:
		return publicMutationRoleComment
	case servicelinks.Writer:
		return publicMutationRoleEdit
	}
	return ""
}

// pageLinkActorRefusal is why the actor can't share what a link names at
// all, or nil: full access to it, as its share window asks; a key's grade
// that changes how pages are shared; an app the person let change the pages
// of its workspace.
func pageLinkActorRefusal(ctx context.Context, app core.App, actor account.Identity, thing pageLinkThing) (*servicelinks.Refusal, error) {
	if actor.Key() && actor.App.ID == "" && actor.Grade != account.GradeStructure && actor.Grade != account.GradeAdmin {
		return &servicelinks.Refusal{Reason: servicelinks.NotPermitted, Code: errorCodeUserKeyScope,
			Message: "This connection's key doesn't change how pages are shared."}, nil
	}
	if actor.App.ID != "" {
		_, access, found, err := personAppConnection(ctx, app, actor.App.ID, actor.UserID)
		if err != nil {
			return nil, err
		}
		reached, err := personAppWorkspaces(ctx, app, actor.App.ID, actor.UserID)
		if err != nil {
			return nil, err
		}
		if !found || access[account.AppPages] != account.AppChanges ||
			!slices.ContainsFunc(reached, func(workspace account.AppWorkspace) bool { return workspace.ID == thing.workspaceID }) {
			return &servicelinks.Refusal{Reason: servicelinks.NotPermitted, Code: errorCodeUserKeyScope,
				Message: "The person hasn't let this app change these pages."}, nil
		}
	}
	held, err := pageLinkRole(withAccessMemo(app), actor.UserID, thing)
	if err != nil {
		return nil, err
	}
	if held < pageAccessRoleFullAccess {
		return &servicelinks.Refusal{Reason: servicelinks.NotPermitted, Code: errorCodePublicMutationNotFound,
			Message: "Only someone with full access shares it."}, nil
	}
	return nil, nil
}

// pageLinkStanding is where someone a link is shared with stands before
// anything is shared: holding the role asked or more already, or refused
// for want of an account that may be given it.
type pageLinkStanding struct {
	holds   bool
	refusal *servicelinks.Refusal
}

// pageLinkShareStanding reads where each of the people stands, together in
// one read scope before anything is shared: giving one person a share
// changes no other's role, and the page's own records are read once for
// all of them.
func pageLinkShareStanding(ctx context.Context, app core.App, thing pageLinkThing, people []string, role pageAccessRole) (map[string]pageLinkStanding, error) {
	memo := withAccessMemo(app)
	standing := map[string]pageLinkStanding{}
	for _, userID := range people {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, known := standing[userID]; known {
			continue
		}
		person, err := app.FindRecordById("users", userID)
		if err != nil {
			if storageFailure(err) {
				return nil, err
			}
			standing[userID] = pageLinkStanding{refusal: &servicelinks.Refusal{Reason: servicelinks.NoAccount, Code: errorCodeUserNotFound,
				Message: "No account of this server has this ID."}}
			continue
		}
		if may, err := accountMayAct(memo, person.Id); err != nil {
			return nil, err
		} else if !may {
			standing[userID] = pageLinkStanding{refusal: &servicelinks.Refusal{Reason: servicelinks.NoAccount, Code: errorCodeUserNotFound,
				Message: "This account can't be given access now."}}
			continue
		}
		holds, err := pageLinkHolds(memo, userID, thing, role)
		if err != nil {
			return nil, err
		}
		standing[userID] = pageLinkStanding{holds: holds}
	}
	return standing, nil
}

// pageLinkHolds says whether a person holds a role on what a link names, or
// more, as their widest role there reads it (pageLinkRole): one check at that
// role, not one for each role from the widest down.
func pageLinkHolds(app core.App, userID string, thing pageLinkThing, role pageAccessRole) (bool, error) {
	passes := func(authorization pageAuthorization, err error) (bool, error) {
		_, err = pageAccessDespiteHold(authorization, err)
		if isPermissionDenied(err) {
			return false, nil
		}
		return err == nil, err
	}
	if thing.kind != pageLinkKindDatabase || thing.fullPage {
		return passes(authorizeRequestedPageRole(app, userID, thing.pageID, role))
	}
	// A database in a page goes by its own shares where any reach the
	// person, by its page's role where none does.
	if held, err := passes(authorizeInlineDatabase(app, userID, thing.pageID, thing.id, role)); err != nil || held {
		return held, err
	}
	if role > pageAccessRoleView {
		if some, err := passes(authorizeInlineDatabase(app, userID, thing.pageID, thing.id, pageAccessRoleView)); err != nil || some {
			return false, err
		}
	}
	return passes(authorizeRequestedPageRole(app, userID, thing.pageID, role))
}

// sharePageLinkWith gives one person a role on what a link names, as its
// share window does: a page or a full-page database by the page's share — a
// share they hold already, by account or address, raised —, a database in a
// page by its own.
func sharePageLinkWith(ctx context.Context, app core.App, actorID string, thing pageLinkThing, userID, role string) error {
	// The person is named by their account in the conversation the link was
	// put in, not by an address someone typed (pageSharePrincipal).
	ctx = withSharedAccount(ctx, userID)
	if thing.kind == pageLinkKindDatabase && !thing.fullPage {
		return shareInlineDatabaseWith(ctx, app, actorID, thing, userID, role)
	}
	existing, found, err := existingAccessRequestShare(app, storedAccessRequest{
		PageID: thing.pageID, RequesterID: userID, WorkspaceID: thing.workspaceID,
	})
	if err != nil {
		return err
	}
	input := publicMutationInput{Action: publicMutationActionUpdatePermission, PermissionID: existing.ID, Role: role}
	if !found {
		principalType, principalID, err := pageSharePrincipal(app, thing.workspaceID, userID)
		if err != nil {
			return err
		}
		input = publicMutationInput{Action: publicMutationActionGrantPermission, PrincipalType: principalType,
			PrincipalID: principalID, Role: role}
	}
	// A change made between reading the revision and making this one is
	// read again, once.
	for tries := 0; ; tries++ {
		input.ExpectedRevision = 0
		if stored, err := loadStoredPublicMutationState(app, thing.pageID); err == nil {
			input.ExpectedRevision = stored.Revision
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		input.RequestID = "service-link-" + securityRandomID()
		_, _, err = executePublicMutation(ctx, app, actorID, thing.pageID, input)
		if !errors.Is(err, errPublicMutationRevisionConflict) || tries > 0 {
			return err
		}
	}
}

// shareInlineDatabaseWith gives one person a role on a database in a page
// by its own share, as its share window does (mutateDatabaseShare), under
// the rules a page's share is given by (grantDatabaseShare).
func shareInlineDatabaseWith(ctx context.Context, app core.App, actorID string, thing pageLinkThing, userID, role string) error {
	principalType, principalID, err := pageSharePrincipal(app, thing.workspaceID, userID)
	if err != nil {
		return err
	}
	return app.RunInTransaction(func(txApp core.App) error {
		memo := withAccessMemo(txApp)
		authorization, err := authorizeInlineDatabase(memo, actorID, thing.pageID, thing.id, pageAccessRoleFullAccess)
		if err != nil {
			return err
		}
		revision, err := databaseShareRevision(memo, thing.id)
		if err != nil {
			return err
		}
		input := publicMutationInput{Action: publicMutationActionGrantPermission, PrincipalType: principalType,
			PrincipalID: principalID, Role: role, ExpectedRevision: revision, RequestID: "service-link-" + securityRandomID()}
		normalizePublicMutationInput(&input)
		if err := validatePublicMutationInput(input); err != nil {
			return err
		}
		return applyDatabaseShare(ctx, memo, authorization, thing.id, input, time.Now().UTC())
	})
}

// pageLinkShareRefusal is a share's refusal in the words every service's
// links share, and whether it refuses everyone (the actor may not share it
// at all), or nil for an error that is no refusal.
func pageLinkShareRefusal(err error) (*servicelinks.Refusal, bool) {
	switch {
	case err == nil:
		return nil, false
	case errors.Is(err, errOrganizationSharingSecurityBlocked), isDLPPolicyDecisionError(err):
		return &servicelinks.Refusal{Reason: servicelinks.Policy, Code: errorCodeOrganizationSharingSecurityBlocked,
			Message: "This workspace's sharing rules don't let it be shared with this person."}, false
	case errors.Is(err, errGuestInviteRequiresApproval):
		return &servicelinks.Refusal{Reason: servicelinks.Policy, Code: errorCodeGuestInviteRequiresApproval,
			Message: "Only the workspace's owners invite guests. Ask them to add this guest."}, false
	case errors.Is(err, errPersonPageRestrictedInvite), errors.Is(err, errPersonPageShareLinked):
		return &servicelinks.Refusal{Reason: servicelinks.Policy, Code: errorCodePublicMutationInvalid,
			Message: publicMutationRefusalMessage(err)}, false
	case errors.Is(err, errPublicMutationInvalid):
		return &servicelinks.Refusal{Reason: servicelinks.Failed, Code: errorCodePublicMutationInvalid,
			Message: publicMutationRefusalMessage(err)}, false
	case errors.Is(err, errPublicMutationInTrash):
		return &servicelinks.Refusal{Reason: servicelinks.Deleted, Code: errorCodePageInTrash,
			Message: "A page in Trash shares as it is until it's restored."}, true
	case errors.Is(err, errPublicMutationNotFound), isPermissionDenied(err):
		return &servicelinks.Refusal{Reason: servicelinks.NotPermitted, Code: errorCodePublicMutationNotFound,
			Message: "Only someone with full access shares it."}, true
	}
	return nil, false
}
