package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An agent working as a guest, given a page the guest reaches and a name
// (query), reads the people the guest's own "@" there finds by that name:
// the same search, by the same rule and reach (searchGuestOrganizationPeople
// within the people the workspace's pickers offer, workspacePickPeople), by
// name and picture, without others' addresses (2026-12-02: the guest's
// screen offered the page's people by name and their agent found no one).
// A list with no name stays refused, as the workspace's list is its
// members' (mcpGuestPeopleListRefusal).

// mcpGuestPeopleOnPage reads them, or says false when the connection's
// person isn't the workspace's guest.
func mcpGuestPeopleOnPage(
	ctx context.Context, app core.App, authority mcpAuthority, workspaceID, query string, limit int,
) (notionMCPGetUsersOutput, bool, error) {
	organizationID, err := workspaceOrganizationOf(app, workspaceID)
	if err != nil || organizationID == "" {
		return notionMCPGetUsersOutput{}, false, err
	}
	membership, err := authorizeOrganization(app, authority.PrincipalID, organizationID, permissionOrganizationActive)
	if isPermissionDenied(err) || err == nil && membership.Role != organizationRoleGuest {
		return notionMCPGetUsersOutput{}, false, nil
	}
	if err != nil {
		return notionMCPGetUsersOutput{}, false, err
	}
	guest, err := app.FindRecordById("users", authority.PrincipalID)
	if err != nil {
		return notionMCPGetUsersOutput{}, false, err
	}
	within, err := workspacePickPeople(app, authority.PrincipalID, organizationID, workspaceID)
	if err != nil {
		return notionMCPGetUsersOutput{}, false, err
	}
	rows, err := searchGuestOrganizationPeople(app, guest, organizationID, query, limit, within, false, "")
	if err != nil {
		return notionMCPGetUsersOutput{}, false, err
	}
	results := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		email := peopleEmailShown(true, authority.PrincipalID, row.UserID, row.Email)
		user, err := notionUserObjectFromFields(row.UserID, row.DisplayName, row.Avatar, email, email != "", requestOriginFromContext(ctx))
		if err != nil {
			return notionMCPGetUsersOutput{}, false, err
		}
		results = append(results, user)
	}
	return notionMCPGetUsersOutput{Object: "list", Results: results, Type: "user", User: map[string]any{}}, true, nil
}
