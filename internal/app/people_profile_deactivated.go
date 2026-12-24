package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person People lists as deactivated — a former guest the workspace keeps
// (peopleFormerPeopleSQL), or someone an organization suspended — has a
// profile like anyone's: their name with "비활성화됨" under it,
// About, Email, Membership Type "Deactivated" and their teamspaces, no best
// collaborators. It opened where People's row did, not "not found". Their
// name in a mention shows no card and opens nothing, before and after a
// reload.

const personMembershipDeactivated = "deactivated"

// loadFormerPerson reads a former guest of the workspace that People keeps
// as deactivated: not its owner, a member nor its guest again, and not an
// app's account. The address is the one they had then.
func loadFormerPerson(app core.App, workspaceID, personID string) (workspacePerson, string, error) {
	person := struct {
		workspacePerson
		KeptEmail string `db:"kept_email"`
	}{}
	err := app.DB().NewQuery(workspaceGuestSharesSQL + `
		SELECT [[former]].[[id]] AS [[user_id]], [[former]].[[name]] AS [[display_name]],
			[[former]].[[profile_avatar]] AS [[avatar]], [[former]].[[email]] AS [[kept_email]]
		FROM (` + peopleFormerPeopleSQL(` AND [[user]].[[id]] = {:personId} AND NOT `+integrationAccountSQL("[[user]].[[id]]")) + `) [[former]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "personId": personID}).One(&person)
	return person.workspacePerson, person.KeptEmail, err
}

// personCardAccount is a person's address and time zone as their card says
// them: a former guest's address as the workspace kept it, and no more of
// their account (peopleFormerPeopleSQL).
func personCardAccount(app core.App, personID string, former bool, keptEmail string) (string, string, error) {
	user, err := app.FindRecordById("users", personID)
	if err != nil || former {
		return keptEmail, "", err
	}
	return user.Email(), loadAccountTimeZone(app, personID), nil
}

// personCardMembership is the person's place in the workspace as their card
// and profile name it: deactivated when People lists them so, a guest, the
// owner, a restricted member or a member.
func personCardMembership(app core.App, authorization workspaceAuthorization, personID string, guest, deactivated bool) (string, error) {
	switch {
	case deactivated:
		return personMembershipDeactivated, nil
	case guest:
		return personMembershipGuest, nil
	case personID == authorization.WorkspaceOwnerID:
		return personMembershipOwner, nil
	}
	// A member owning the workspace beside the owner it names is its owner too.
	if owns, err := workspaceMemberOwns(app, authorization.WorkspaceID, personID); err != nil {
		return "", err
	} else if owns {
		return personMembershipOwner, nil
	}
	restricted, err := workspaceMemberRestricted(app, authorization.WorkspaceID, personID)
	if err != nil || !restricted {
		return personMembershipMember, err
	}
	return personMembershipRestricted, nil
}
