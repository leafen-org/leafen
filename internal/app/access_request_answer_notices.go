package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A member who asked an owner to add someone to the workspace, or to let in a
// guest, hears the answer in their inbox: neither answer reached them, so
// they asked the owner, or the person, whether it was done. The others who
// ask hear already or have nothing to hear: someone let into the workspace
// they asked to join is told they were added (workspace_member_added_notices.go),
// and a page shared on request tells whoever it is shared with.

const (
	memberRequestApprovedActivityPrefix = "member-request-approved:"
	memberRequestDeclinedActivityPrefix = "member-request-declined:"
	guestRequestApprovedActivityPrefix  = "guest-request-approved:"
	guestRequestDeclinedActivityPrefix  = "guest-request-declined:"
)

// notifyAccessRequestAnswered tells the one who asked for a member or a guest
// what the decider answered, naming whom they asked for. It opens the
// settings' People for a member and the page for a guest.
func notifyAccessRequestAnswered(app core.App, request storedAccessRequest, deciderID string, approved bool, now int64) error {
	if request.RequesterID == deciderID {
		return nil
	}
	prefix, place := "", "/settings?section=people"
	switch {
	case request.Kind == accessRequestKindMember && approved:
		prefix = memberRequestApprovedActivityPrefix
	case request.Kind == accessRequestKindMember:
		prefix = memberRequestDeclinedActivityPrefix
	case request.Kind == accessRequestKindGuest && approved:
		prefix, place = guestRequestApprovedActivityPrefix, databaseRowPageTarget(request.PageID)
	case request.Kind == accessRequestKindGuest:
		prefix, place = guestRequestDeclinedActivityPrefix, databaseRowPageTarget(request.PageID)
	default:
		return nil
	}
	person := request.PrincipalID
	if request.PrincipalType == publicMutationPrincipalUser {
		person = userDisplayName(app, request.PrincipalID, readerEmails(app, true, request.RequesterID, request.WorkspaceID, nil)(request.PrincipalID))
	}
	_, err := upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
		ID: appNoticeID("access-request-answer", request.ID), EventID: appNoticeID("access-request-answer-event", request.ID),
		WorkspaceID: request.WorkspaceID, UserID: request.RequesterID, ActivityKey: prefix + request.ID,
		Kind: "system", PageID: workspaceNoticePagePrefix + request.WorkspaceID, ActorID: deciderID, Title: person,
		Target: workspacePath(app, request.WorkspaceID, place), OccurredAt: now, Personal: true,
	}}, now)
	return err
}
