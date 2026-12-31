package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspacePeopleUnread is what of a workspace's people couldn't be read.
type workspacePeopleUnread struct {
	stage string
	err   error
}

func (unread workspacePeopleUnread) Error() string { return unread.stage + ": " + unread.err.Error() }

func (unread workspacePeopleUnread) Unwrap() error { return unread.err }

// workspacePeopleTold is who the people of these IDs are to a reader of the
// workspace: those who are its owner or members, for its members and for its
// guests, and its guests as the reader is named them (workspacePeopleNamed);
// for a member who isn't restricted, its former guests; and the workspace's
// connections' bots and its invitees among them, an address only to who reads
// others' (readerEmails). Anyone else on the server is no one to them. An
// answer that names people by the IDs a page, a value or a record holds asks
// here, so it tells of each what the app's own lookup of the ID does.
func workspacePeopleTold(app core.App, readerID, workspaceID string, ids []string) ([]workspacePerson, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	people := []workspacePerson{}
	if err := app.DB().NewQuery(workspacePeopleSQL() + `
		AND [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[user]].[[id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "ids": string(encoded)}).All(&people); err != nil {
		return nil, workspacePeopleUnread{stage: "lookup", err: err}
	}
	// Its guests asked for, as Settings › People › Guests names them: its
	// guests by a share.
	named, err := workspacePeopleNamed(app, readerID, workspaceID)
	guests := []workspacePerson{}
	if err == nil {
		err = app.DB().NewQuery(workspaceGuestSharesSQL + `
			SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]] AS [[display_name]], [[user]].[[profile_avatar]] AS [[avatar]],
				[[user]].[[created]] AS [[joined_at]],
				` + organizationSuspendedSQL("[[user]].[[id]]") + ` AS [[suspended]]
			FROM {{users}} [[user]]
			WHERE [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
				AND [[user]].[[id]] IN (SELECT [[account_id]] FROM [[guest_share]] WHERE [[account_id]] IS NOT NULL)
			ORDER BY [[user]].[[id]]
		`).Bind(dbx.Params{"workspaceId": workspaceID, "ids": string(encoded)}).All(&guests)
	}
	for _, guest := range guests {
		if err != nil {
			break
		}
		var told bool
		if told, err = named.guest(guest.UserID); told {
			people = append(people, guest)
		}
	}
	if err != nil {
		return nil, workspacePeopleUnread{stage: "lookup-guests", err: err}
	}
	if named.everyone {
		// And its former guests, named as deactivated.
		former, err := lookupFormerPeople(app, workspaceID, ids)
		if err != nil {
			return nil, workspacePeopleUnread{stage: "lookup-former", err: err}
		}
		people = append(people, former...)
	}
	// The workspace's connections' bots its person values name.
	bots, err := loadPeopleValueBots(app, workspaceID, ids)
	if err != nil {
		return nil, workspacePeopleUnread{stage: "lookup-bots", err: err}
	}
	// An app's own account among them is named as a connection is.
	known := make([]string, 0, len(people))
	for _, person := range people {
		known = append(known, person.UserID)
	}
	apps, err := integrationAccountUsers(app, known)
	if err != nil {
		return nil, workspacePeopleUnread{stage: "lookup-apps", err: err}
	}
	for index := range people {
		people[index].Bot = apps[people[index].UserID]
	}
	for _, id := range ids {
		if bot, found := bots[id]; found {
			people = append(people, workspacePerson{UserID: bot.ID, DisplayName: bot.Name, Avatar: bot.Icon, Bot: true})
		}
	}
	// And the people invited into its person values, by their addresses, and
	// the Notion people and integrations a migration kept, by their Notion
	// names (notion_imported_people.go).
	invitees, err := loadPeopleValueInvitees(app, workspaceID, ids)
	if err == nil {
		var invited []workspacePerson
		if invited, err = peopleValueInviteePeople(app, invitees); err == nil {
			invited, err = named.invitees(invited, invitees)
			people = append(people, invited...)
		}
	}
	if err == nil {
		var imported []workspacePerson
		if imported, err = lookupNotionImportedPeople(app, workspaceID, ids); err == nil {
			people = append(people, imported...)
		}
	}
	// And the people a copy from another workspace brought in its values,
	// for a reader of the copy (workspace_carried_people.go).
	if err == nil {
		people, err = withWorkspaceCarriedPeople(app, readerID, workspaceID, ids, people)
	}
	if err != nil {
		return nil, workspacePeopleUnread{stage: "lookup-invitees", err: err}
	}
	return people, nil
}

// workspacePeopleAddresses are the addresses, by ID, of those of these people
// whose address the reader is shown (readerEmails).
func workspacePeopleAddresses(app core.App, readerID, workspaceID string, people []workspacePerson) (map[string]string, error) {
	var failed error
	shown, asked := readerEmails(app, true, readerID, workspaceID, &failed), []string{}
	for _, person := range people {
		if !person.Deactivated && shown(person.UserID) {
			asked = append(asked, person.UserID)
		}
	}
	if failed != nil {
		return nil, failed
	}
	encoded, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID    string `db:"id"`
		Email string `db:"email"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[email]] FROM {{users}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	addresses := make(map[string]string, len(rows))
	for _, row := range rows {
		addresses[row.ID] = visibleAccountEmail(row.Email)
	}
	return addresses, nil
}
