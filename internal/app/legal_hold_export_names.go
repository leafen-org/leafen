package app

import (
	"cmp"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whom and what a kept value names. A person, a row's maker and a related page
// are kept by their ID, which is all the Public API's form says of them to no
// reader in particular: an evidence file's people were "1c2abf1a-…" where the
// item shows a name, and a search for the name found none of them. Each is said
// by name beside that ID, as it is where the export reads: a person as the
// Public API has a whole user, with the account the export's items have them by
// (user_id), and a related page by its title and the ID its own item has
// (page_id). Whoever or whatever isn't there any more stays by the ID alone.

// legalHoldRowValues are a row's kept values and the people it names, by the
// IDs the server keeps them by.
type legalHoldRowValues struct {
	workspaceID string
	properties  map[string]any
	people      []string
}

// legalHoldValuePeople are the people one property names, by those IDs.
func legalHoldValuePeople(stored storedNotionDatabaseRowPageProperty) []string {
	switch normalizeNotionDatabaseRowPagePropertyType(stored.Type) {
	case graphValueTypePerson:
		return peopleInValue([]byte(stored.Value.String))
	case graphValueTypeVerification:
		value := notionDatabaseRowPageVerificationValue{}
		_ = json.Unmarshal([]byte(stored.Value.String), &value)
		return []string{value.VerifiedBy}
	}
	return nil
}

// legalHoldNamedParts are the users and the related pages a row's values hold.
func legalHoldNamedParts(properties map[string]any) (users, pages []map[string]any) {
	for _, property := range properties {
		value, _ := property.(map[string]any)
		switch kind, _ := value["type"].(string); kind {
		case "people":
			people, _ := value[kind].([]map[string]any)
			users = append(users, people...)
		case graphValueTypeCreatedBy, graphValueTypeLastEditedBy:
			if user, named := value[kind].(map[string]any); named {
				users = append(users, user)
			}
		case graphValueTypeVerification:
			verification, _ := value[kind].(map[string]any)
			if user, named := verification["verified_by"].(map[string]any); named {
				users = append(users, user)
			}
		case graphValueTypeRelation:
			related, _ := value[kind].([]map[string]any)
			pages = append(pages, related...)
		}
	}
	return users, pages
}

// nameLegalHoldValues names all that the rows' values name, a workspace's rows
// at once.
func nameLegalHoldValues(app core.App, rows []legalHoldRowValues) error {
	type named struct {
		users, pages []map[string]any
		people       []string
	}
	workspaces := map[string]*named{}
	for _, row := range rows {
		on := workspaces[row.workspaceID]
		if on == nil {
			on = &named{}
			workspaces[row.workspaceID] = on
		}
		users, pages := legalHoldNamedParts(row.properties)
		on.users, on.pages, on.people = append(on.users, users...), append(on.pages, pages...), append(on.people, row.people...)
	}
	for workspaceID, on := range workspaces {
		if err := nameLegalHoldUsers(app, workspaceID, on.people, on.users); err != nil {
			return err
		}
		if err := nameLegalHoldPages(app, workspaceID, on.pages); err != nil {
			return err
		}
	}
	return nil
}

func nameLegalHoldUsers(app core.App, workspaceID string, people []string, users []map[string]any) error {
	// A connection that made a row is named by its bot, which only the value has.
	for _, user := range users {
		if id, _ := user["id"].(string); notionBotUserIDShape(id) {
			people = append(people, id)
		}
	}
	named, err := legalHoldPeople(app, workspaceID, uniqueStrings(people))
	if err != nil {
		return err
	}
	for _, user := range users {
		id, _ := user["id"].(string)
		person, known := named[id]
		if !known {
			continue
		}
		user["user_id"] = person.ID
		if person.Name != "" {
			user["name"] = person.Name
		}
		if notionBotUserIDShape(id) {
			user["type"] = "bot"
		} else if person.Email != "" {
			user["type"], user["person"] = "person", map[string]any{"email": person.Email}
		}
	}
	return nil
}

// legalHoldPeople are people by the public ID a value has them by: an account,
// someone a value names by address alone, someone an import or a move kept by
// name, and a connection's or a token's bot.
func legalHoldPeople(app core.App, workspaceID string, ids []string) (map[string]AccountNamed, error) {
	people := make(map[string]AccountNamed, len(ids))
	invitees, err := loadPeopleValueInvitees(app, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	for id, invitee := range invitees {
		people[id] = AccountNamed{ID: id, Name: invitee.Email, Email: invitee.Email}
		// One who proved the address since is in the value by their account.
		ids = append(ids, invitee.AccountID)
	}
	names, err := PeopleNames(app, ids)
	if err != nil {
		return nil, err
	}
	accounts, err := AccountsNamed(app, ids)
	if err != nil {
		return nil, err
	}
	bots, err := legalHoldBotNames(app, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, invited := invitees[id]; invited || id == "" {
			continue
		}
		if notionBotUserIDShape(id) {
			people[id] = AccountNamed{ID: id, Name: bots[id]}
			continue
		}
		// Whom no ID can be made of a value leaves out itself.
		if user, err := notionDatabaseRowPagePropertyUser(id); err == nil {
			public, _ := user["id"].(string)
			people[public] = AccountNamed{ID: id, Name: cmp.Or(names[id], accounts[id].Name), Email: accounts[id].Email}
		}
	}
	return people, nil
}

// legalHoldBotNames are the names of the workspace's bots among the IDs, one
// whose connection or token was taken back since as well (loadPeopleValueBots
// has only those that still are).
func legalHoldBotNames(app core.App, workspaceID string, ids []string) (map[string]string, error) {
	wanted, names := peopleValueBotIDs(ids), map[string]string{}
	if len(wanted) == 0 {
		return names, nil
	}
	rows := []struct {
		ID    string `db:"id"`
		Name  string `db:"name"`
		Token bool   `db:"token"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[client_name]] AS [[name]], FALSE AS [[token]] FROM {{leafen_notion_oauth_grants}} WHERE [[workspace_id]] = {:workspaceId}
		UNION ALL
		SELECT [[id]], [[name]], TRUE FROM {{leafen_notion_personal_access_tokens}} WHERE [[workspace_id]] = {:workspaceId}
	`).Bind(dbx.Params{"workspaceId": workspaceID}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		id := notionOAuthBotID(row.ID)
		if row.Token {
			id = notionPersonalAccessTokenBotID(row.ID)
		}
		if _, asked := wanted[id]; asked {
			names[id] = row.Name
		}
	}
	return names, nil
}

// nameLegalHoldPages gives related pages their titles, "" for one without.
func nameLegalHoldPages(app core.App, workspaceID string, related []map[string]any) error {
	ids := make([]string, 0, len(related))
	for _, page := range related {
		if id, _ := page["page_id"].(string); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	encoded, err := json.Marshal(uniqueStrings(ids))
	if err != nil {
		return err
	}
	rows := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[title]] FROM {{leafen_pages}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND +[[workspace]] = {:workspaceId}
	`).Bind(dbx.Params{"ids": string(encoded), "workspaceId": workspaceID}).All(&rows); err != nil {
		return err
	}
	titles := make(map[string]string, len(rows))
	for _, row := range rows {
		titles[row.ID] = row.Title
	}
	for _, page := range related {
		id, _ := page["page_id"].(string)
		if title, there := titles[id]; there {
			page["title"] = title
		}
	}
	return nil
}

// LegalHoldValueUserID is the account a value's user ID is, "" for one that is
// no account's: a file kept before its people were named has that ID alone.
func LegalHoldValueUserID(publicID string) string {
	id, err := resolveNotionCompatibleUserID(publicID)
	if err != nil {
		return ""
	}
	return id
}

// LegalHoldValuePageID is the page a related page's ID is, for such a file.
func LegalHoldValuePageID(publicID string) string {
	id, err := resolvePageOwnPublicID(publicID)
	if err != nil {
		return ""
	}
	return id
}

// PersonWithoutName is what the app calls whoever no account here names.
func PersonWithoutName(id, language string) string { return personWithoutName(id, language) }
