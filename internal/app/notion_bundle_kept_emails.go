package app

import "strings"

// A person a workspace keeps by name — someone a workspace move didn't pair
// (leafen-user:<their ID>) or a Notion person or integration a migration
// matched to no member (notion-user:<their Notion ID>) — reads in Leafen's
// Notion API by the ID they are kept by and their name alone: they are no
// one's account here, and the API gives no reader, person or agent, an email
// kept for someone outside the workspace (notion_public_kept_person_ids.go).
// The migration reading a staged bundle on this server is given that email
// beside their name, read here: the bundle carried it into the staged
// workspace of the person bringing it in, and the migration matches them to
// the member with that email and invites them by it where its plan says so,
// as it does a person read from Notion (notionMigrationKeptID). So a Leafen
// file brought into a workspace with pages offers each such person's own
// account, as the same file restored into a new workspace does in its people
// screen, and no reader of the API learns more of them than before.

// keptEmails gives the people the staged workspace keeps by name in an
// answer, as their user objects name them, the email it keeps for them.
func (ids notionBundleIDs) keptEmails(value any) error {
	people := map[string][]map[string]any{}
	notionBundleObjects(value, func(object map[string]any) {
		id, _ := object["id"].(string)
		if object["object"] == "user" && object["type"] == "person" && validImportedPeopleSourceID(id) {
			people[id] = append(people[id], object)
		}
	})
	if len(people) == 0 {
		return nil
	}
	wanted := make([]string, 0, len(people))
	for id := range people {
		wanted = append(wanted, id)
	}
	kept, err := keptImportedPeople(ids.app, ids.stagingID, wanted)
	if err != nil {
		return err
	}
	for _, person := range kept {
		email := strings.ToLower(strings.TrimSpace(person.Email))
		if email == "" || person.bot() {
			continue
		}
		for _, object := range people[person.ID] {
			object["person"] = map[string]any{"email": email}
		}
	}
	return nil
}
