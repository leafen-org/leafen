package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's pages may name someone it invited who hasn't come in yet, by
// the ID its register gives their address (people_value_invitees.go). A move
// sends those its bundle or history names, by their address, as it sends who
// left (workspace_move_former_people.go): the new server's register gives
// each an ID of its own, by which everything that names them reads their
// address, and which becomes their account's once they come in there. Sent as
// the bare ID, a person's cell named no one there, for good. Those invited to
// be members go whether or not a page names them (workspaceMoveMembersToBe).
//
// The move invites no one. A page shared with an address is shared with it
// there too (workspace_move_access.go), so its person is a guest there as
// here. Someone invited to be a member isn't invited there until its owner
// does it, from the people the move says to invite
// (readWorkspaceMovedSummary): until then they wait (movedInviteeWaitingSQL),
// read by their address and by no account, even one there that proved it,
// since the workspace let no such account in.

// workspaceMoveInviteesOf are the people a workspace's register gives an ID,
// as a move that names them by it sends them, people being those it sends
// already. Someone invited who isn't in yet goes as such, Guest where a page
// alone is shared with them. Someone who came in, whom an old version of a
// page names by the invitation still, is who their account is there. Anyone
// else goes by name alone, as someone who left does
// (workspace_move_former_people.go): the address, as their name reads here,
// for one whose invitation was taken back or who left. Nothing else of them
// goes, no address to invite or pair them by, so whoever has that address
// there is no one this workspace knows.
func workspaceMoveInviteesOf(app core.App, workspaceID string, people []workspaceImportPerson) ([]workspaceImportPerson, error) {
	registered := []struct {
		ID          string `db:"id"`
		Email       string `db:"email"`
		Invited     bool   `db:"invited"`
		Member      bool   `db:"member"`
		AccountID   string `db:"account_id"`
		AccountName string `db:"account_name"`
	}{}
	waiting := movedInviteeWaitingSQL("[[invitee]].[[workspace_id]]", "[[invitee]].[[id]]", "[[invitee]].[[email]]")
	if err := app.DB().NewQuery(`
		SELECT [[known]].*, COALESCE((SELECT [[name]] FROM {{users}} WHERE [[id]] = [[known]].[[account_id]]), '') AS [[account_name]] FROM (
			SELECT [[invitee]].[[id]], [[invitee]].[[email]],
				(` + peopleValueInviteeInvitedSQL("[[invitee]].[[workspace_id]]", "[[invitee]].[[email]]") + ` OR ` + waiting + `) AS [[invited]],
				(` + pendingMembershipInvitationSQL("[[invitee]].[[workspace_id]]", "[[invitee]].[[email]]", false) + `
					OR EXISTS (SELECT 1 FROM {{leafen_workspace_moved_people}} [[moved]] WHERE [[moved]].[[workspace_id]] = [[invitee]].[[workspace_id]]
						AND [[moved]].[[person_id]] = ` + movedInviteePersonSQL("[[invitee]].[[id]]") + ` AND [[moved]].[[email]] != '')) AS [[member]],
				` + peopleValueInviteeAccountSQL() + ` AS [[account_id]]
			FROM {{leafen_people_value_invitees}} [[invitee]] WHERE [[invitee]].[[workspace_id]] = {:workspaceId}
		) [[known]] ORDER BY [[known]].[[id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID}).All(&registered); err != nil {
		return nil, err
	}
	paired := map[string]workspaceImportPerson{}
	for _, person := range people {
		if person.TargetID != "" {
			paired[person.SourceID] = person
		}
	}
	invitees := make([]workspaceImportPerson, 0, len(registered))
	for _, known := range registered {
		person, there := paired[known.AccountID]
		switch {
		case there:
			person.SourceID = known.ID
		case known.Invited:
			person = workspaceImportPerson{SourceID: known.ID, Name: known.Email, Email: known.Email, Invitee: true, Guest: !known.Member}
		case known.AccountID != "":
			person = workspaceImportPerson{SourceID: known.ID, Name: known.AccountName, Former: true}
		default:
			person = workspaceImportPerson{SourceID: known.ID, Name: known.Email, Former: true}
		}
		invitees = append(invitees, person)
	}
	return invitees, nil
}

// workspaceMoveMembersToBe are the people the workspace invited to be its
// members who aren't in yet, whether or not its pages name one: the new
// server's owner is offered to invite them, as its members who weren't
// paired.
func workspaceMoveMembersToBe(app core.App, workspaceID string) ([]workspaceImportPerson, error) {
	emails := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[email]] FROM {{leafen_workspace_invitations}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[status]] = 'pending' AND length([[email]]) BETWEEN 3 AND 320
		UNION SELECT [[invitee]].[[email]] FROM {{leafen_people_value_invitees}} [[invitee]]
		JOIN {{leafen_workspace_moved_people}} [[moved]] ON [[moved]].[[workspace_id]] = [[invitee]].[[workspace_id]]
			AND [[moved]].[[person_id]] = ` + movedInviteePersonSQL("[[invitee]].[[id]]") + ` AND [[moved]].[[email]] != ''
		WHERE [[invitee]].[[workspace_id]] = {:workspaceId}
			AND ` + movedInviteeWaitingSQL("[[invitee]].[[workspace_id]]", "[[invitee]].[[id]]", "[[invitee]].[[email]]") + `
		ORDER BY 1
	`).Bind(dbx.Params{"workspaceId": workspaceID}).Column(&emails); err != nil {
		return nil, err
	}
	people := make([]workspaceImportPerson, 0, len(emails))
	for _, email := range emails {
		email = normalizePageShareEmail(email)
		people = append(people, workspaceImportPerson{SourceID: peopleValueInviteeID(workspaceID, email), Name: email, Email: email, Invitee: true})
	}
	return people, nil
}

// nameWorkspaceMoveInvitees gives the invitees a move names the IDs this
// workspace's register gives their addresses. One sent with no address, or
// by an ID that is no invitee's, comes as anyone not paired does.
func nameWorkspaceMoveInvitees(workspaceID string, people []workspaceImportPerson) {
	for index := range people {
		person := &people[index]
		if !person.Invitee {
			continue
		}
		person.TargetID = ""
		email, valid := normalizeWorkspaceMemberEmail(person.Email)
		if person.Invitee = valid && peopleValueInviteeIDShape(person.SourceID); person.Invitee {
			person.Email, person.TargetID = email, peopleValueInviteeID(workspaceID, email)
		}
	}
}

// keepWorkspaceMovedInvitees registers the invitees a move brought, once all
// that names them is in: the register's runner turns what names one into
// their account (people_value_invitee_runner.go) and looks once. One this
// workspace has not invited itself is kept as waiting, beside the people kept
// by name; a member to be with their address, by which its owner is offered
// to invite them.
func keepWorkspaceMovedInvitees(app core.App, workspaceID, ownerID string, people []workspaceImportPerson) error {
	emails := []string{}
	for _, person := range people {
		if !person.Invitee || person.TargetID == "" {
			continue
		}
		emails = append(emails, person.Email)
		offered := person.Email
		if person.Guest {
			offered = ""
		}
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_workspace_moved_people}} ([[workspace_id]], [[person_id]], [[name]], [[email]])
			SELECT {:workspaceId}, ` + movedInviteePersonSQL("{:id}") + `, {:offered}, {:offered}
			WHERE {:offered} != '' OR NOT ` + peopleValueInviteeInvitedSQL("{:workspaceId}", "{:email}") + `
			ON CONFLICT ([[workspace_id]], [[person_id]]) DO NOTHING
		`).Bind(dbx.Params{
			"workspaceId": workspaceID, "id": person.TargetID, "offered": offered, "email": person.Email,
		}).Execute(); err != nil {
			return err
		}
	}
	return registerOfferedPeopleValueInvitees(app, workspaceID, ownerID, emails)
}

// movedInviteePersonSQL is the ID a waiting invitee is kept by among a moved
// workspace's people.
func movedInviteePersonSQL(idExpression string) string {
	return "'" + workspaceImportPersonPrefix + "' || " + idExpression
}

// movedInviteeWaitingSQL holds while the invitee idExpression, of the address
// emailExpression, was invited to the workspace where it moved from and not
// yet where it is: no page there is shared with the address, no invitation
// was made for it, and no account that proved it is in the workspace.
func movedInviteeWaitingSQL(workspaceExpression, idExpression, emailExpression string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_workspace_moved_people}} [[waiting]]
				WHERE [[waiting]].[[workspace_id]] = ` + workspaceExpression + ` AND [[waiting]].[[person_id]] = ` + movedInviteePersonSQL(idExpression) + `)
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_invitations}} [[waiting_invitation]]
				WHERE [[waiting_invitation]].[[workspace_id]] = ` + workspaceExpression + ` AND [[waiting_invitation]].[[email]] = ` + emailExpression + `)
			AND NOT ` + peopleValueInviteeHereSQL(workspaceExpression, emailExpression, "''") + `)`
}
