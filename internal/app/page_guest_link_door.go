package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether a guest invite link still within its time and its uses
// (pageGuestLinkUsable) lets anyone in as things are now. It shares its pages
// as its maker, so it stands still while their account is off, while they may
// share none of its pages, while their organization keeps guests out and
// while its pages are in the trash, and works again once that is over. The
// address that opens it asks here, before it asks someone new their name, and
// so does the list of a page's links, which said nothing of it: whoever read
// the list took a link that let no one in for one that did (2026-12-27).

// Why a link in a page's list lets no one in now (pageGuestLinkResponse.Stopped).
const (
	pageGuestLinkStoppedGuests = "guestsOff"
	pageGuestLinkStoppedMaker  = "makerCannotInvite"
	pageGuestLinkStoppedPages  = "noPages"
)

// pageGuestLinkDoor judges the links of one read, asking once for each
// organization, maker and page.
type pageGuestLinkDoor struct {
	app    core.App
	guests map[string]bool
	acts   map[string]bool
	shares map[[2]string]string
}

func newPageGuestLinkDoor(app core.App) *pageGuestLinkDoor {
	return &pageGuestLinkDoor{app: app, guests: map[string]bool{}, acts: map[string]bool{}, shares: map[[2]string]string{}}
}

// opens is the link's pages left to share, or why its address opens for no
// one, whoever they are: "" where it does.
func (door *pageGuestLinkDoor) opens(link storedPageGuestLink) ([]string, string, error) {
	workspace, err := door.app.FindRecordById(workspacesCollection, link.WorkspaceID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && workspace.GetString("deletion_job_id") != "" {
		// Its workspace is gone, or going: it takes no one in any more.
		return nil, pageGuestLinkStoppedGuests, nil
	}
	if err != nil {
		return nil, "", err
	}
	organizationID := workspace.GetString("organization")
	guests, known := door.guests[organizationID]
	if !known {
		options, err := sharingSecurityShareOptions(door.app, organizationID)
		if err != nil {
			return nil, "", err
		}
		guests = options.Guests
		door.guests[organizationID] = guests
	}
	if !guests {
		return nil, pageGuestLinkStoppedGuests, nil
	}
	acts, known := door.acts[link.CreatedBy]
	if !known {
		if acts, err = accountMayAct(door.app, link.CreatedBy); err != nil {
			return nil, "", err
		}
		door.acts[link.CreatedBy] = acts
	}
	if !acts {
		return nil, pageGuestLinkStoppedMaker, nil
	}
	left, err := pageGuestLinkPagesLeft(door.app, link.pages())
	if err != nil {
		return nil, "", err
	}
	if len(left) == 0 {
		return nil, pageGuestLinkStoppedPages, nil
	}
	return left, "", nil
}

// stopped is why the link lets in no one new, "" for one that does: its
// address opens for no one, or its maker may share none of the pages left
// with a guest, which the take leaves out one by one (page_guest_link_take.go).
func (door *pageGuestLinkDoor) stopped(link storedPageGuestLink) (string, error) {
	left, why, err := door.opens(link)
	if err != nil || why != "" {
		return why, err
	}
	_, why, err = door.shared(link, left)
	return why, err
}

// shared is the first of the link's pages left that its maker may share with
// someone new, which opens for them, or why there is none.
func (door *pageGuestLinkDoor) shared(link storedPageGuestLink, left []string) (string, string, error) {
	why := ""
	for _, pageID := range left {
		refused, known := door.shares[[2]string{link.CreatedBy, pageID}]
		if !known {
			var err error
			if refused, err = pageGuestLinkMakerRefused(door.app, link.CreatedBy, pageID); err != nil {
				return "", "", err
			}
			door.shares[[2]string{link.CreatedBy, pageID}] = refused
		}
		if refused == "" {
			return pageID, "", nil
		}
		why = refused
	}
	return "", why, nil
}

// pageGuestLinkMakerRefused is why the maker may not share the page with
// someone new, "" where they may. An operation that holds the page a while is
// no such reason: the link waits for it (page_guest_link_held.go).
func pageGuestLinkMakerRefused(app core.App, makerID, pageID string) (string, error) {
	share := publicMutationInput{Action: publicMutationActionGrantPermission, PrincipalType: publicMutationPrincipalUser}
	authorization, err := authorizePublicMutationFor(app, makerID, pageID, share)
	if err == nil {
		err = enforceShareWithNewGuest(app, authorization, share)
	}
	switch {
	case err == nil, pageAccessHeld(err) != "":
		return "", nil
	case isDLPPolicyDecisionError(err):
		return pageGuestLinkStoppedGuests, nil
	case pageGuestLinkLeavesOut(err):
		return pageGuestLinkStoppedMaker, nil
	}
	return "", err
}

// enforceShareWithNewGuest is enforceShareChange for someone a guest invite
// link would bring in, who has no account yet and whom share so names by no
// ID. The take makes them a guest of the organization before it shares, so
// what the organization lets in by an outside address alone isn't asked.
func enforceShareWithNewGuest(app core.App, authorization pageAuthorization, share publicMutationInput) error {
	workspace := authorization.Workspace
	if err := enforceOrganizationDLPOutbound(app, workspace.Organization.OrganizationID, dlpOutboundExternalSharing); err != nil {
		return err
	}
	if err := enforceTeamspaceShare(app, authorization.Page.Id, workspace.Organization.OrganizationID, workspace.WorkspaceID,
		share.PrincipalType, share.PrincipalID); err != nil {
		return err
	}
	if err := enforceGuestInvitePolicy(app, authorization, share); err != nil {
		return err
	}
	return enforceRestrictedMemberShare(app, authorization, share)
}

// pageGuestLinkLeavesOut is true of a refusal to share a page that leaves it
// out of what a link gives, rather than failing the take.
func pageGuestLinkLeavesOut(err error) bool {
	return errors.Is(err, errPublicMutationNotFound) || isPermissionDenied(err) || errors.Is(err, errPublicMutationInTrash) ||
		errors.Is(err, errPublicMutationInvalid) || errors.Is(err, errOrganizationSharingSecurityBlocked) ||
		errors.Is(err, errGuestInviteRequiresApproval) || isDLPPolicyDecisionError(err) ||
		errors.Is(err, errPersonPageRestrictedInvite) || errors.Is(err, errPersonPageShareLinked)
}
