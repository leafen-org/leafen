package app

import (
	"database/sql"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var errOrganizationSharingSecurityBlocked = errors.New(errorCodeOrganizationSharingSecurityBlocked)

// defaultSharingSecurityPolicy is an organization's sharing security before
// anyone changes it: everything allowed, with each request setting as
// Notion's paid plans start it — members may ask to add other members, and
// anyone with a teamspace invite link, guests included, may ask to become a
// member (a Business workspace's Settings › Security › Members and guests;
// a free one shows the latter locked at "모든 사용자"). Leafen has no plans,
// so a setting only paid plans change starts at the paid default.
func defaultSharingSecurityPolicy(organizationID string) storedOrganizationSharingSecurityPolicy {
	return storedOrganizationSharingSecurityPolicy{
		OrganizationID: organizationID, PublicWebSharing: 1, ExternalEmailSharing: 1,
		GuestAccess: 1, Exports: 1, CrossWorkspaceCopies: 1,
		GuestInvites: sharingSecurityGuestInvitesMembers, MemberAdds: sharingSecurityMemberAddsApproval,
		MembershipRequests: "all", PageAccessRequests: 1, ViewLinks: 1, ViewLinkMaxSeconds: viewLinkMaxSeconds, ViewLinkWithoutSecret: 1, UserHTML: 1,
		RestrictedTeamspaceAdds: restrictedAddsOwners, RestrictedPageAdds: restrictedAddsMembers, PendingGuestPrivatePages: 1,
		GuestInviteRequests: 1, RestrictedPrivatePages: 1,
	}
}

// loadEnforcedSharingSecurityPolicy is the organization's sharing security
// settings as they apply: the defaults for an organization that has none
// stored.
func loadEnforcedSharingSecurityPolicy(app core.App, organizationID string) (storedOrganizationSharingSecurityPolicy, error) {
	allowed := defaultSharingSecurityPolicy(organizationID)
	if organizationID == "" {
		return allowed, nil
	}
	policy, err := loadOrganizationSharingSecurityPolicy(app, organizationID)
	if errors.Is(err, sql.ErrNoRows) {
		return allowed, nil
	}
	return policy, err
}

// publicSharingTurnedOff reports whether the organization keeps publishing
// to the web off, so what it published is no longer served
// (enforceOrganizationPublishing).
func publicSharingTurnedOff(app core.App, organizationID string) (bool, error) {
	err := enforceOrganizationPublishing(app, organizationID)
	if errors.Is(err, errOrganizationSharingSecurityBlocked) || errors.Is(err, errDLPPolicyBlocked) {
		return true, nil
	}
	return false, err
}

// enforceOrganizationPublishing is the one rule for putting content on the
// web — a page's web link and its site, a form open to anyone with its link:
// refused while the organization keeps publishing off, by its DLP policy's
// "Block public web sharing" or by its sharing security's switch, and what
// it published stays down while either is on (2026-12-03: a form opened to
// the web and answered signed out where the DLP policy refused the page's
// web link, since forms asked the sharing security alone).
func enforceOrganizationPublishing(app core.App, organizationID string) error {
	if organizationID != "" {
		if err := enforceOrganizationDLPOutbound(app, organizationID, dlpOutboundPublicSharing); err != nil {
			return err
		}
	}
	return enforceSharingSecurityPublicSharing(app, organizationID)
}

// enforceSharingSecurityWorkspaceExports refuses a member's or a guest's
// export of a workspace's content while its organization has exports
// turned off.
func enforceSharingSecurityWorkspaceExports(app core.App, principalID, workspaceID string) error {
	organizationID, err := workspaceExportOrganization(app, principalID, workspaceID)
	if err != nil {
		return err
	}
	return enforceSharingSecurityExports(app, organizationID)
}

// sharingSecurityOptions are what the organization lets a page's share
// dialog offer: publishing to the web, and sharing with guests and with
// emails outside it — the web and outside emails also unless its DLP policy
// blocks public or external sharing.
type sharingSecurityOptions struct {
	Publishing    bool
	Guests        bool
	ExternalEmail bool
}

// sharingSecurityEmailMember is the active organization member an email
// share in the workspace opens to — the account whose address counts there
// (pageShareEmailAccount) — or "" when the address belongs to no one in the
// organization.
func sharingSecurityEmailMember(app core.App, organizationID, workspaceID, email string) (string, error) {
	accounts := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[address]].[[user_id]] FROM {{leafen_account_emails}} [[address]]
		WHERE [[address]].[[email]]={:email} AND ` + provenAccountEmailInSQL("[[address]].", "{:workspaceId}") + `
		LIMIT 2
	`).Bind(dbx.Params{"email": normalizePageShareEmail(email), "workspaceId": workspaceID}).Column(&accounts); err != nil {
		return "", err
	}
	if len(accounts) != 1 {
		return "", nil
	}
	_, err := authorizeOrganization(app, accounts[0], organizationID, permissionOrganizationActive)
	if isPermissionDenied(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return accounts[0], nil
}

func writeSharingSecurityBlockedError(event *core.RequestEvent) error {
	return apiError(event, http.StatusForbidden, errorCodeOrganizationSharingSecurityBlocked,
		"Your organization's sharing security settings don't allow this.")
}

// The organization module blocks sharing outside the organization
// (SharingBlocks); without it nothing is blocked.

// enforceSharingSecurityPublicSharing refuses publishing to the web — share
// links, sites and web forms — while the organization has it turned off.
func enforceSharingSecurityPublicSharing(app core.App, organizationID string) error {
	if blocks := organizationPolicy.SharingBlocks; blocks != nil {
		return blocks.PublicSharing(app, organizationID)
	}
	return nil
}

// enforceSharingSecurityExports refuses a member's export while the
// organization has exports turned off.
func enforceSharingSecurityExports(app core.App, organizationID string) error {
	if blocks := organizationPolicy.SharingBlocks; blocks != nil {
		return blocks.Exports(app, organizationID)
	}
	return nil
}

// enforceSharingSecurityCrossWorkspaceCopy refuses moving or copying a page
// into another workspace while the organization it leaves has that turned
// off.
func enforceSharingSecurityCrossWorkspaceCopy(app core.App, source, target workspaceAuthorization) error {
	if blocks := organizationPolicy.SharingBlocks; blocks != nil {
		return blocks.CrossWorkspaceCopy(app, source, target)
	}
	return nil
}

// enforceSharingSecurityShare refuses sharing a page with someone the
// organization keeps out: a guest while guests are turned off, an outside
// email while external email sharing is.
func enforceSharingSecurityShare(
	app core.App, organizationID, workspaceID, principalType, principalID string,
) error {
	if blocks := organizationPolicy.SharingBlocks; blocks != nil {
		return blocks.Share(app, organizationID, workspaceID, principalType, principalID)
	}
	return nil
}

func sharingSecurityShareOptions(app core.App, organizationID string) (sharingSecurityOptions, error) {
	options := sharingSecurityOptions{Publishing: true, Guests: true, ExternalEmail: true}
	if blocks := organizationPolicy.SharingBlocks; blocks != nil {
		var err error
		options.Publishing, options.Guests, options.ExternalEmail, err = blocks.Options(app, organizationID)
		if err != nil {
			return sharingSecurityOptions{}, err
		}
	}
	if options.Publishing && organizationID != "" {
		err := enforceOrganizationDLPOutbound(app, organizationID, dlpOutboundPublicSharing)
		if errors.Is(err, errDLPPolicyBlocked) {
			options.Publishing = false
		} else if err != nil {
			return sharingSecurityOptions{}, err
		}
	}
	// Blocking external sharing refuses an address no member of the
	// organization verified, so the share box guesses no addresses for a name
	// it didn't find (they read as "Dorothea@gmail.com", sure to be refused),
	// and an account proving an outside address shared with earlier isn't
	// let in as a guest (page_share_guest_admission.go); its members are
	// still offered by name, and a share with one of them goes through.
	if options.ExternalEmail && organizationID != "" {
		err := enforceOrganizationDLPOutbound(app, organizationID, dlpOutboundExternalSharing)
		if errors.Is(err, errDLPPolicyBlocked) {
			options.ExternalEmail = false
		} else if err != nil {
			return sharingSecurityOptions{}, err
		}
	}
	return options, nil
}
