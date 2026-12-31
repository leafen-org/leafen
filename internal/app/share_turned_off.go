package app

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What keeps pages from being published to the web, or shared outside their
// workspace, and whose switch it is: the organization's sharing security, its
// data loss prevention policy, or the page security of the page's teamspace.
// More than one may keep the same thing off, and it stays off until each is
// changed, so all of them are said, with whether the reader is one who
// changes it: a page's share window and the list of public pages then say
// whose switch it is and where it is, and not that the organization did what
// a teamspace's owner did.

// organizationTurnedOff is what an organization keeps off for all its pages.
func organizationTurnedOff(app core.App, organizationID string) ([]publicMutationTurnedOff, error) {
	off := []publicMutationTurnedOff{}
	if blocks := organizationPolicy.SharingBlocks; blocks != nil {
		publishing, guests, externalEmail, err := blocks.Options(app, organizationID)
		if err != nil {
			return nil, err
		}
		for _, option := range []struct {
			what    string
			allowed bool
		}{{turnedOffPublishing, publishing}, {turnedOffGuests, guests}, {turnedOffExternalEmail, externalEmail}} {
			if !option.allowed {
				off = append(off, publicMutationTurnedOff{What: option.what, By: turnedOffBySecurity})
			}
		}
	}
	if organizationID == "" {
		return off, nil
	}
	// Blocking external sharing refuses an address no member of the
	// organization verified, so the share box guesses no addresses for a name
	// it didn't find (they read as "Dorothea@example.com", sure to be refused),
	// and an account proving an outside address shared with earlier isn't
	// let in as a guest (page_share_guest_admission.go); its members are
	// still offered by name, and a share with one of them goes through.
	for _, rule := range []struct{ what, action string }{
		{turnedOffPublishing, dlpOutboundPublicSharing}, {turnedOffExternalEmail, dlpOutboundExternalSharing},
	} {
		err := enforceOrganizationDLPOutbound(app, organizationID, rule.action)
		if errors.Is(err, errDLPPolicyBlocked) {
			off = append(off, publicMutationTurnedOff{What: rule.what, By: turnedOffByLossPrevention})
		} else if err != nil {
			return nil, err
		}
	}
	return off, nil
}

// organizationTurnedOffFor is organizationTurnedOff with whether the reader
// changes it: the organization's security administrators do.
func organizationTurnedOffFor(app core.App, readerID, organizationID string) ([]publicMutationTurnedOff, error) {
	off, err := organizationTurnedOff(app, organizationID)
	if err != nil || len(off) == 0 {
		return off, err
	}
	_, err = authorizeOrganization(app, readerID, organizationID, permissionOrganizationSecurityAdmin)
	if err != nil && !isPermissionDenied(err) {
		return nil, err
	}
	for index := range off {
		off[index].CanChange = err == nil
	}
	return off, nil
}

// teamspaceTurnedOff is what a teamspace keeps off for its pages: with guests
// off, no address outside the workspace is let in either.
func teamspaceTurnedOff(teamspace storedTeamspace) []publicMutationTurnedOff {
	off := []publicMutationTurnedOff{}
	add := func(what string) {
		off = append(off, publicMutationTurnedOff{What: what, By: turnedOffByTeamspace})
	}
	if teamspace.DisablePublishing {
		add(turnedOffPublishing)
	}
	if teamspace.DisableGuests {
		add(turnedOffGuests)
		add(turnedOffExternalEmail)
	}
	return off
}

// teamspaceTurnedOffFor is teamspaceTurnedOff for a teamspace by its ID with
// whether the reader changes it: those who manage the teamspace do
// (managesTeamspace), and hear which one it is.
func teamspaceTurnedOffFor(app core.App, readerID, workspaceID, teamspaceID string) ([]publicMutationTurnedOff, error) {
	teamspace, err := loadStoredTeamspace(app, workspaceID, teamspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	off := teamspaceTurnedOff(teamspace)
	if len(off) == 0 {
		return off, nil
	}
	_, _, _, err = authorizeTeamspace(app, readerID, workspaceID, teamspaceID, true)
	if errors.Is(err, errTeamspaceNotFound) {
		return off, nil
	}
	if err != nil {
		return nil, err
	}
	for index := range off {
		off[index].CanChange, off[index].TeamspaceID = true, teamspaceID
	}
	return off, nil
}

// turnsOff says whether anything in the list keeps this off.
func turnsOff(off []publicMutationTurnedOff, what string) bool {
	return slices.ContainsFunc(off, func(one publicMutationTurnedOff) bool { return one.What == what })
}

// populateShareTurnedOff says, in a page's or a database's sharing, what the
// page it is on may not do and whose switch keeps it so.
func populateShareTurnedOff(app core.App, authorization pageAuthorization, state *publicMutationState) error {
	reader, workspace := authorization.Workspace.PrincipalID, authorization.Workspace
	off, err := organizationTurnedOffFor(app, reader, workspace.Organization.OrganizationID)
	if err != nil {
		return err
	}
	security, err := teamspacePageSecurity(app, authorization.Page.Id)
	if err != nil {
		return err
	}
	if security.TeamspaceID != "" && (security.DisablePublishing || security.DisableGuests) {
		own, err := teamspaceTurnedOffFor(app, reader, workspace.WorkspaceID, security.TeamspaceID)
		if err != nil {
			return err
		}
		off = append(off, own...)
	}
	state.TurnedOff = off
	state.PublishingAllowed = !turnsOff(off, turnedOffPublishing)
	state.GuestsAllowed = !turnsOff(off, turnedOffGuests)
	state.ExternalEmailAllowed = !turnsOff(off, turnedOffExternalEmail)
	return nil
}

// populatePublicContentTurnedOff says, in the list of what a workspace has on
// the web, what keeps it from opening now: the organization's switches for all
// of it, and a teamspace's for each of its pages.
func populatePublicContentTurnedOff(app core.App, readerID string, workspace workspaceAuthorization, response *publicContentResponse) error {
	if len(response.Sites)+len(response.Forms)+len(response.Links) == 0 {
		return nil
	}
	off, err := organizationTurnedOffFor(app, readerID, workspace.Organization.OrganizationID)
	if err != nil {
		return err
	}
	response.TurnedOff = onlyTurnedOff(off, turnedOffPublishing)
	teamspaces := map[string][]publicMutationTurnedOff{}
	for _, items := range [][]publicContentItem{response.Sites, response.Forms, response.Links} {
		for index := range items {
			id := items[index].teamspaceID
			if id == "" {
				continue
			}
			if _, read := teamspaces[id]; !read {
				own, err := teamspaceTurnedOffFor(app, readerID, workspace.WorkspaceID, id)
				if err != nil {
					return err
				}
				teamspaces[id] = onlyTurnedOff(own, turnedOffPublishing)
			}
			items[index].TurnedOff = teamspaces[id]
		}
	}
	return nil
}

// onlyTurnedOff is what of the list keeps this one thing off.
func onlyTurnedOff(off []publicMutationTurnedOff, what string) []publicMutationTurnedOff {
	return slices.DeleteFunc(slices.Clone(off), func(one publicMutationTurnedOff) bool { return one.What != what })
}
