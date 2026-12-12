package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page shared with an address no account has proved yet names the
// address on the permission lines of whoever shares it, gives it another
// role or takes it away, as a guest's share does
// (page_share_permission_notices.go): the invitation makes the address a
// person at once, named by the address with "게스트" on its share row and
// in a person cell, so its changes are a guest's. The line
// names the workspace's invitee of the address (people_value_invitees.go) —
// by the address, and by the account once one proves it. No one else hears
// of it: the address has no updates to read, and the account that proves it
// later is told of its invitation alone (notifyEmailSharesOnAdmission), the
// line having been written when the share was given.

// pageShareInviteePerson registers the address as the workspace's invitee,
// by whoever shares the page with it, and is the invitee's ID.
func pageShareInviteePerson(app core.App, workspaceID, actorID, email string) (string, error) {
	email = normalizePageShareEmail(email)
	if err := registerOfferedPeopleValueInvitees(app, workspaceID, actorID, []string{email}); err != nil {
		return "", err
	}
	return peopleValueInviteeID(workspaceID, email), nil
}

// inviteAddressToPage queues the invitation email of a page newly shared
// with an address no account has proved, after the line of whoever shared it
// in their own updates. A share with a message has none, as a person's
// (tellShareGivenToMember).
func inviteAddressToPage(ctx context.Context, app core.App, workspaceID string, page *core.Record, actorID, email, shareID string, now time.Time, message string) error {
	if actorID != "" && strings.TrimSpace(message) == "" {
		person, err := pageShareInviteePerson(app, workspaceID, actorID, email)
		if err != nil {
			return err
		}
		var role string
		if err := app.DB().NewQuery(`SELECT [[role]] FROM {{leafen_page_permissions}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": shareID}).Row(&role); err != nil {
			return err
		}
		if err := upsertPagePermissionLine(app, workspaceID, page, actorID, actorID, person, shareID, "", role, now); err != nil {
			return err
		}
	}
	return queuePageInviteEmail(ctx, app, workspaceID, page.Id, actorID, email, shareID, now)
}

// tellInviteeShareChange writes the line of whoever gave an address's share
// another role (to) or took it away (to "") in their own updates.
func tellInviteeShareChange(app core.App, authorization pageAuthorization, share storedPublicMutationPermission, to string, now time.Time) error {
	actorID := authorization.Workspace.PrincipalID
	if actorID == "" {
		return nil
	}
	workspaceID := authorization.Workspace.WorkspaceID
	person, err := pageShareInviteePerson(app, workspaceID, actorID, share.PrincipalID)
	if err != nil {
		return err
	}
	return upsertPagePermissionLine(app, workspaceID, authorization.Page, actorID, actorID, person,
		strconv.FormatInt(now.UnixMilli(), 10), share.Role, to, now)
}

// pageShareInviteeProfiles names the invitees among a feed's people as its
// profiles do: by the account that proved the address once one has, else by
// the address.
func pageShareInviteeProfiles(app core.App, workspaceID string, ids []string) ([]workspaceActivityActorProfile, error) {
	invitees, err := loadPeopleValueInvitees(app, workspaceID, ids)
	if err != nil || len(invitees) == 0 {
		return nil, err
	}
	people, err := peopleValueInviteePeople(app, invitees)
	if err != nil {
		return nil, err
	}
	profiles := make([]workspaceActivityActorProfile, 0, len(people))
	for _, person := range people {
		name := person.DisplayName
		if name == "" {
			name = person.Email
		}
		profiles = append(profiles, workspaceActivityActorProfile{UserID: person.UserID, DisplayName: name, Avatar: person.Avatar})
	}
	slices.SortFunc(profiles, func(a, b workspaceActivityActorProfile) int { return strings.Compare(a.UserID, b.UserID) })
	return profiles, nil
}
