package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whom of a workspace's people an answer may name to its reader. A person
// picker is the measure: every member's names everyone in the workspace, a
// restricted member's those they share a place with
// (restricted_member_people.go), a guest's those who may open a page shared
// with them (organization_people_guest.go), and someone let in by neither —
// come in through a web link — themself. An answer that lists people for its
// reader to choose from asks here, never whether they may open the page it
// is about: whom an item can be sent to was told to anyone who opened the
// item, a guest of one page reading every member's name in it. One that names
// the people a page, a value or a mention holds by their IDs asks
// workspacePeopleNamed, which goes by the same measure.

// shownPeople is whom of a workspace's people its pickers name to a reader.
type shownPeople struct {
	everyone bool
	// ids are the ones who may be, each decided as named asks: of a guest's,
	// by whether they open one of the guest's pages.
	ids     map[string]bool
	guestID string
	reach   guestPageReach
}

func workspacePeopleShown(app core.App, readerID, workspaceID string) (shownPeople, error) {
	member, err := authorizeWorkspace(app, readerID, workspaceID, permissionWorkspaceRead)
	if err == nil && !member.Restricted {
		return shownPeople{everyone: true}, nil
	}
	if err != nil && !isPermissionDenied(err) {
		return shownPeople{}, err
	}
	shown := shownPeople{ids: map[string]bool{readerID: true}}
	organizationID, err := workspaceOrganizationOf(app, workspaceID)
	if err != nil {
		return shownPeople{}, err
	}
	membership, err := authorizeOrganization(app, readerID, organizationID, permissionOrganizationActive)
	if err == nil {
		var within []string
		if within, err = workspacePickPeople(app, readerID, organizationID, workspaceID); err == nil && membership.Role == organizationRoleGuest {
			shown.guestID = readerID
			if shown.reach, err = guestReachWithin(app, readerID, organizationID, within); err == nil {
				within = within[:0]
				for id := range shown.reach {
					within = append(within, id)
				}
			}
		}
		for _, id := range within {
			shown.ids[id] = true
		}
	}
	if err != nil && !isPermissionDenied(err) {
		return shownPeople{}, err
	}
	return shown, nil
}

// names is whether the reader is shown the person.
func (shown shownPeople) names(app core.App, userID string) (bool, error) {
	if shown.everyone || !shown.ids[userID] || shown.guestID == "" {
		return shown.everyone || shown.ids[userID], nil
	}
	return guestSharesWith(app, shown.guestID, userID, shown.reach[userID])
}

// keptSQL keeps, of the people the expression person names, those who may be
// shown, bound in params as {:shownPeople}: each is still to be asked of
// names. "" where everyone is.
func (shown shownPeople) keptSQL(person string, params dbx.Params) (string, error) {
	if shown.everyone {
		return "", nil
	}
	ids := make([]string, 0, len(shown.ids))
	for id := range shown.ids {
		ids = append(ids, id)
	}
	encoded, err := json.Marshal(ids)
	params["shownPeople"] = string(encoded)
	return ` AND ` + person + ` IN (SELECT [[value]] FROM json_each({:shownPeople}))`, err
}

// peopleNamed is whom of a workspace's people an answer names to a reader who
// has their IDs from what they read there: a person value, a byline, a
// mention. Its owner and members to anyone who reads in it, its guests as the
// reader's picker does — a guest saw another guest of the same page by name in
// the picker and as someone unknown in the cell they were picked for, while
// their agent read by ID the name of a guest they share nothing with — and
// its former guests, whom no picker offers, to its full members alone. Whose
// address goes with the name is readerEmails'.
type peopleNamed struct {
	app                   core.App
	readerID, workspaceID string
	// everyone holds for the workspace's owner and its full members.
	everyone bool
	// shown is read as the first guest is asked about.
	shown *shownPeople
}

func workspacePeopleNamed(app core.App, readerID, workspaceID string) (*peopleNamed, error) {
	member, err := authorizeWorkspace(app, readerID, workspaceID, permissionWorkspaceRead)
	if err != nil && !isPermissionDenied(err) {
		return nil, err
	}
	return &peopleNamed{app: app, readerID: readerID, workspaceID: workspaceID, everyone: err == nil && !member.Restricted}, nil
}

// guest is whether the reader is named the account of someone the workspace
// has as a guest.
func (named *peopleNamed) guest(userID string) (bool, error) {
	if named.everyone || userID == named.readerID {
		return true, nil
	}
	if named.shown == nil {
		shown, err := workspacePeopleShown(named.app, named.readerID, named.workspaceID)
		if err != nil {
			return false, err
		}
		named.shown = &shown
	}
	return named.shown.names(named.app, userID)
}

// person is whether the reader is named the account, whoever it is.
func (named *peopleNamed) person(userID string) (bool, error) {
	if named.everyone || userID == named.readerID {
		return true, nil
	}
	var within int
	if err := named.app.DB().NewQuery(`SELECT COUNT(*) FROM (` + workspacePeopleSQL() + ` AND [[user]].[[id]] = {:userId})`).
		Bind(dbx.Params{"workspaceId": named.workspaceID, "userId": userID}).Row(&within); err != nil || within > 0 {
		return err == nil, err
	}
	return named.guest(userID)
}

// keepPeopleNamed keeps, of people read by their IDs, those the reader is
// named; everyone for an app that reads as no person.
func keepPeopleNamed(app core.App, readerID, workspaceID string, people map[string]storedNotionDirectoryUser) error {
	if _, self := people[readerID]; readerID == "" || len(people) == 0 || self && len(people) == 1 {
		return nil
	}
	named, err := workspacePeopleNamed(app, readerID, workspaceID)
	if err != nil || named.everyone {
		return err
	}
	for id := range people {
		told, err := named.person(id)
		if err != nil {
			return err
		}
		if !told {
			delete(people, id)
		}
	}
	return nil
}

// invitees keeps, of the workspace's invitees as people, those the reader is
// named: an address, all there is to name one by until an account proves it,
// only to who reads others' addresses, and whoever proved it as that account.
func (named *peopleNamed) invitees(people []workspacePerson, invitees map[string]peopleValueInvitee) ([]workspacePerson, error) {
	if named.everyone {
		return people, nil
	}
	kept := make([]workspacePerson, 0, len(people))
	for _, person := range people {
		account := invitees[person.UserID].AccountID
		if account == "" {
			continue
		}
		told, err := named.person(account)
		if err != nil {
			return nil, err
		}
		if told {
			person.Email = ""
			kept = append(kept, person)
		}
	}
	return kept, nil
}
