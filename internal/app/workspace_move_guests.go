package app

import (
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A moved workspace's guests — the people its pages were shared with who
// weren't its members — are offered for pairing with its owners and members.
// One paired stays a guest on the new server, with the pages shared with them
// shared with that account, and joins no workspace. One not paired keeps each
// page shared with them by their email there, as a page shared with an address
// not signed up yet goes: the share list shows the address, and the account
// that proves it there comes in as a guest with those pages; an account that
// has proved it already comes in as the move puts the shares in, as sharing
// by email lets one in, where the organization takes guests and outside
// addresses. Nothing they were given is left out unsaid, and no guest is
// offered to invite as a member (readWorkspaceMovedSummary).

// workspaceMoveGuestRole is a guest's role among the people a move pairs.
const workspaceMoveGuestRole = "guest"

// workspaceMovePeopleOf is the workspace's people: its owners and members,
// then the people its pages are shared with by account who aren't members —
// not an app's account, whose shares are its installation's.
func workspaceMovePeopleOf(app core.App, authorization workspaceAuthorization) ([]workspaceMovePerson, error) {
	people := []workspaceMovePerson{}
	err := app.DB().NewQuery(`
		SELECT [[user]].[[id]], [[user]].[[name]], lower([[user]].[[email]]) AS [[email]], 'owner' AS [[role]]
		FROM {{users}} [[user]] WHERE [[user]].[[id]] = {:owner}
		UNION
		SELECT [[user]].[[id]], [[user]].[[name]], lower([[user]].[[email]]) AS [[email]], ` + workspaceMemberRoleSQL + `
		FROM {{leafen_workspace_memberships}} [[membership]] JOIN {{users}} [[user]] ON [[user]].[[id]] = [[membership]].[[user_id]]
		WHERE [[membership]].[[workspace_id]] = {:workspaceId} AND [[membership]].[[user_id]] != {:owner}
		UNION
		SELECT [[user]].[[id]], [[user]].[[name]], lower([[user]].[[email]]) AS [[email]], '` + workspaceMoveGuestRole + `' AS [[role]]
		FROM {{users}} [[user]]
		WHERE [[user]].[[id]] != {:owner}
			AND [[user]].[[id]] IN (SELECT [[share]].[[principal_id]] FROM {{leafen_page_permissions}} [[share]]
				WHERE [[share]].[[workspace_id]] = {:workspaceId} AND [[share]].[[principal_type]] = 'user')
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[member]]
				WHERE [[member]].[[workspace_id]] = {:workspaceId} AND [[member]].[[user_id]] = [[user]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}} [[app_account]] WHERE [[app_account]].[[user_id]] = [[user]].[[id]])
	`).Bind(dbx.Params{"owner": authorization.WorkspaceOwnerID, "workspaceId": authorization.WorkspaceID}).All(&people)
	// The owners first, the guests last, each by name.
	rank := func(role string) int {
		switch role {
		case "owner":
			return 0
		case workspaceMoveGuestRole:
			return 2
		}
		return 1
	}
	sort.SliceStable(people, func(i, j int) bool {
		if rank(people[i].Role) != rank(people[j].Role) {
			return rank(people[i].Role) < rank(people[j].Role)
		}
		return people[i].Name < people[j].Name
	})
	return people, err
}

// workspaceMoveGuestAddresses are the emails of the guests not paired, by
// their account on the old server.
func workspaceMoveGuestAddresses(people []workspaceImportPerson) map[string]string {
	addresses := map[string]string{}
	for _, person := range people {
		if address := normalizePageShareEmail(person.Email); person.Guest && person.TargetID == "" && address != "" {
			addresses[person.SourceID] = address
		}
	}
	return addresses
}

// workspaceMoveAddressGuests lets the account that proved a shared address
// into the workspace's organization as a guest, once an address, where the
// organization takes guests and addresses outside it, as sharing by email
// does (admitEmailShareGuest); an address no account proved waits for one.
type workspaceMoveAddressGuests struct {
	app            core.App
	organizationID string
	workspaceID    string
	ownerID        string
	open           *bool
	seen           map[string]bool
}

func newWorkspaceMoveAddressGuests(app core.App, workspaceID, ownerID string) (*workspaceMoveAddressGuests, error) {
	guests := &workspaceMoveAddressGuests{app: app, workspaceID: workspaceID, ownerID: ownerID, seen: map[string]bool{}}
	if err := app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspace}`).
		Bind(dbx.Params{"workspace": workspaceID}).Row(&guests.organizationID); err != nil {
		return nil, err
	}
	return guests, nil
}

func (guests *workspaceMoveAddressGuests) admit(address string) error {
	if guests.organizationID == "" || guests.seen[address] {
		return nil
	}
	guests.seen[address] = true
	if guests.open == nil {
		options, err := sharingSecurityShareOptions(guests.app, guests.organizationID)
		if err != nil {
			return err
		}
		open := options.Guests && options.ExternalEmail
		guests.open = &open
	}
	if !*guests.open {
		return nil
	}
	return admitEmailShareGuest(guests.app, guests.organizationID, guests.workspaceID, guests.ownerID, address)
}

// workspaceMovedInvitees leaves out of the people to invite the guests a move
// carried to their address, whom an invitation would make members, and those
// who had left the workspace before it moved.
func workspaceMovedInvitees(people []workspaceMovedPerson, moved []workspaceImportPerson) []workspaceMovedPerson {
	addresses := map[string]bool{}
	for _, address := range workspaceMoveGuestAddresses(moved) {
		addresses[address] = true
	}
	for _, person := range moved {
		if person.Former {
			addresses[normalizePageShareEmail(person.Email)] = true
		}
	}
	invitees := []workspaceMovedPerson{}
	for _, person := range people {
		if !addresses[normalizePageShareEmail(person.Email)] {
			invitees = append(invitees, person)
		}
	}
	return invitees
}
