package app

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Taking a guest invite link (page_guest_links.go): the account — made by
// the link a moment before, or signed in — comes into the workspace's
// organization as a guest where it isn't in it yet, and each of the link's
// pages is shared with it, with the link's role, as the link's maker would
// share it now (executePublicMutationTransaction): a page no longer there
// (deleted, or in the trash), one its maker no longer may share, or one its
// organization's or teamspace's rules now keep guests from, or one the link
// gave the account before that was taken from it since, is left out, and a
// page the account already reaches as widely keeps its access. A link that
// leaves out every page lets no one in, and says it has none left to share.
// A link is used by an account it gives a page to, and counts them once: one
// that reaches its pages already — come in by it before, a member, whoever
// made it — opens them, the link left for whoever it is for (2026-12-29: a
// maker trying their link for one person spent it, and a guest coming back by
// a link for several was counted again each time). One that has ended opens
// still for whom it let in (pageGuestLinkTakenBefore). One made before another
// took the account out of the workspace, or off the page, gives it nothing
// (workspace_taken_out.go): it opens what the account reaches still, and else
// sends it to ask for access. One of whose pages an
// operation holds for a while isn't taken until it is let go
// (page_guest_link_held.go).

const pageGuestLinkAdmittedVia = "page_guest_link"

// takePageGuestLink lets the account into the link's pages and answers the
// first one, which opens next.
func takePageGuestLink(ctx context.Context, txApp core.App, userID, token string, now time.Time) (invitationTakeResponse, error) {
	link, err := loadUsablePageGuestLink(txApp, token, now)
	if err != nil {
		return pageGuestLinkTakenBefore(txApp, userID, token, err)
	}
	if out, err := takenOutOfWorkspaceSince(txApp, link.WorkspaceID, userID, link.CreatedAt); err != nil {
		return invitationTakeResponse{}, err
	} else if out {
		return pageGuestLinkReached(txApp, userID, link.WorkspaceID, link.Left, guestLinkTakenOut{link.Left[0]})
	}
	workspace, err := txApp.FindRecordById(workspacesCollection, link.WorkspaceID)
	if err != nil {
		return invitationTakeResponse{}, err
	}
	if err := admitOrganizationGuestVia(txApp, workspace.GetString("organization"), link.CreatedBy, userID, pageGuestLinkAdmittedVia); err != nil {
		return invitationTakeResponse{}, err
	}
	wanted := pageAccessRoleFromTeamspaceRole(link.Role)
	first, taken, gives := "", "", false
	for _, pageID := range link.Left {
		had, err := pageAccessRoleOf(txApp, userID, pageID)
		if err != nil {
			return invitationTakeResponse{}, err
		}
		if had < wanted {
			off, err := takenOffPageSince(txApp, pageID, userID, link.Role, link.CreatedAt)
			if err != nil {
				return invitationTakeResponse{}, err
			}
			granted := false
			if off {
				taken = firstNonempty(taken, pageID)
			} else if granted, err = grantPageGuestLinkPage(ctx, txApp, link, pageID, userID); err != nil {
				return invitationTakeResponse{}, err
			}
			// One they reach still, though less widely than the link gives, opens.
			if !granted && had == pageAccessRoleNone {
				continue
			}
			gives = gives || granted
		}
		if first == "" {
			first = pageID
		}
	}
	if first == "" && taken != "" {
		return invitationTakeResponse{}, guestLinkTakenOut{taken}
	}
	if first == "" {
		return invitationTakeResponse{}, invitationEnded{pageGuestLinkNoPages}
	}
	if gives {
		if err := spendPageGuestLink(txApp, link, userID, token, now); err != nil {
			return invitationTakeResponse{}, err
		}
	}
	return invitationTakeResponse{WorkspaceID: link.WorkspaceID, PageID: first}, nil
}

// spendPageGuestLink counts one use of the link, by the account. Of two that
// take a link for one person at once the second is refused here, and what it
// was given goes with its transaction.
func spendPageGuestLink(txApp core.App, link storedPageGuestLink, userID, token string, now time.Time) error {
	spent, err := txApp.DB().NewQuery(`UPDATE {{leafen_page_guest_links}}
		SET [[uses]] = [[uses]] + 1, [[last_used_by]] = {:user}, [[last_used_at]] = {:now}
		WHERE [[id]] = {:id} AND ` + pageGuestLinkUsable).
		Bind(dbx.Params{"id": link.ID, "user": userID, "now": now.UnixMilli()}).Execute()
	if err != nil {
		return err
	}
	taken, err := spent.RowsAffected()
	if err == nil && taken == 0 {
		// Taken, turned off or ended a moment ago: said as it is now.
		err = pageGuestLinkEndedFor(txApp, pageGuestLinkTokenHash(strings.TrimSpace(token)), now)
	}
	return err
}

// pageGuestLinkTakenBefore answers a link that has ended with the page it
// opens still for the account, or with why it ended: for one person, used,
// the one it let in, whoever else reaches the page; past its end and for
// several, an account that reaches a page of it. It gives nothing: each opens
// only what the account reaches now, so one whose access was taken away, or a
// link turned off, opens nothing. A guest without an email has the link in a
// chat as their way back to the page (2026-12-28: they were told to ask for a
// new one).
func pageGuestLinkTakenBefore(app core.App, userID, token string, ended error) (invitationTakeResponse, error) {
	cause := invitationEndedCause(ended)
	if cause != pageGuestLinkUsed && cause != pageGuestLinkExpired {
		return invitationTakeResponse{}, ended
	}
	link := storedPageGuestLink{}
	err := app.DB().NewQuery(`SELECT ` + storedPageGuestLinkColumns + ` FROM {{leafen_page_guest_links}}
		WHERE [[token_hash]] = {:hash} AND ([[single_use]] = 0 OR [[last_used_by]] = {:user})`).
		Bind(dbx.Params{"hash": pageGuestLinkTokenHash(strings.TrimSpace(token)), "user": userID}).One(&link)
	if errors.Is(err, sql.ErrNoRows) {
		return invitationTakeResponse{}, ended
	}
	if err != nil {
		return invitationTakeResponse{}, err
	}
	left, err := pageGuestLinkPagesLeft(app, link.pages())
	if err != nil {
		return invitationTakeResponse{}, err
	}
	// The one it let in, taken out since, hears that, not that it was used.
	if cause == pageGuestLinkUsed && len(left) > 0 {
		out, err := takenOutOfWorkspaceSince(app, link.WorkspaceID, userID, link.CreatedAt)
		if err == nil && !out {
			out, err = takenOffPageSince(app, left[0], userID, link.Role, link.CreatedAt)
		}
		if err != nil {
			return invitationTakeResponse{}, err
		}
		if out {
			ended = guestLinkTakenOut{left[0]}
		}
	}
	return pageGuestLinkReached(app, userID, link.WorkspaceID, left, ended)
}

// pageGuestLinkReached opens the first of a link's pages the account reaches
// now, giving it nothing, or answers with why the link lets it into none.
func pageGuestLinkReached(app core.App, userID, workspaceID string, pageIDs []string, otherwise error) (invitationTakeResponse, error) {
	for _, pageID := range pageIDs {
		if reached, err := pageAccessRoleOf(app, userID, pageID); err != nil {
			return invitationTakeResponse{}, err
		} else if reached != pageAccessRoleNone {
			return invitationTakeResponse{WorkspaceID: workspaceID, PageID: pageID}, nil
		}
	}
	return invitationTakeResponse{}, otherwise
}

// guestLinkTakenOut is a link made before the account was taken out of its
// workspace, or off its page: the page to ask access to in its place.
type guestLinkTakenOut struct{ pageID string }

func (out guestLinkTakenOut) Error() string { return out.Unwrap().Error() }

func (out guestLinkTakenOut) Unwrap() error { return invitationEnded{pageGuestLinkTakenOut} }

// grantPageGuestLinkPage shares one page with the account as the link's
// maker, false where it is left out.
func grantPageGuestLinkPage(ctx context.Context, txApp core.App, link storedPageGuestLink, pageID, userID string) (bool, error) {
	state, err := loadStoredPublicMutationState(txApp, pageID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	_, _, err = executePublicMutationTransaction(sharesKeepLastEdit(ctx), txApp, link.CreatedBy, pageID, publicMutationInput{
		RequestID: "guest-link:" + link.ID + ":" + userID + ":" + pageID, Action: publicMutationActionGrantPermission,
		PrincipalType: publicMutationPrincipalUser, PrincipalID: userID, Role: link.Role, ExpectedRevision: state.Revision,
	})
	switch {
	case err == nil:
		return true, nil
	case pageAccessHeld(err) != "":
		return false, guestLinkPageHeld{pageID: pageID, busy: pageAccessHeld(err)}
	// Their last: the link gave them the page before, and it has been taken from them since.
	case pageGuestLinkLeavesOut(err), errors.Is(err, errPublicMutationRequestReused):
		return false, nil
	}
	return false, err
}

// lockPageGuestLinkPages holds the sharing lock of each page a guest invite
// link names, in one order, for a take's transaction, which shares them
// (executePublicMutation holds it the same way); nothing for another token.
func lockPageGuestLinkPages(app core.App, token string) func() {
	if !strings.HasPrefix(strings.TrimSpace(token), pageGuestLinkTokenPrefix) {
		return func() {}
	}
	link, err := loadUsablePageGuestLink(app, token, time.Now())
	// dropped read: unread, no pages are locked; the invite's own read below refuses or fails as itself
	if err != nil {
		return func() {}
	}
	pages := link.pages()
	slices.Sort(pages)
	releases := make([]func(), 0, len(pages))
	for _, pageID := range pages {
		releases = append(releases, acquireProductOperationLock(publicMutationLockNamespace, link.WorkspaceID+"\x00"+pageID))
	}
	return func() {
		for index := len(releases) - 1; index >= 0; index-- {
			releases[index]()
		}
	}
}
