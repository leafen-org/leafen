package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The Notion people and integrations a migration brought that match no
// member keep their Notion names here, by the ID their values hold
// (notion-user:<Notion ID>), so a person value Notion gave by ID alone, and a
// page or row they made, show their name and not a code; an integration
// shows as one, an account-less nameplate. Who made and last changed an
// imported page or row while that was a Notion person or integration kept
// as such goes beside it in the second table: the page keeps the person
// running the migration in its account columns, and the nameplate shows
// where Leafen names its maker and last editor — the last editor only while
// the page is as the migration left it.

// keepNotionImportedPeople keeps the names of a migration's Notion people and
// integrations its plan matches to no member, as its scan read them; a
// Leafen source's stand-in with the email read for them, as a move keeps
// one, a name or email the workspace keeps for them staying where the scan
// read none (notionMigrationKeptID).
func keepNotionImportedPeople(app core.App, workspaceID string, people []notionMigrationPerson, mapped map[string]bool) error {
	for _, person := range people {
		id, name := strings.TrimSpace(person.ID), strings.TrimSpace(person.Name)
		if id == "" || name == "" || mapped[canonicalNotionID(id)] {
			continue
		}
		if notionMigrationStandIn(id) {
			if _, err := app.DB().NewQuery(`
				INSERT INTO {{leafen_workspace_moved_people}} ([[workspace_id]], [[person_id]], [[name]], [[email]])
				VALUES ({:workspaceId}, {:personId}, {:name}, {:email})
				ON CONFLICT ([[workspace_id]], [[person_id]]) DO UPDATE SET [[name]] = excluded.[[name]],
					[[email]] = CASE WHEN excluded.[[email]] != '' THEN excluded.[[email]] ELSE [[email]] END
			`).Bind(dbx.Params{
				"workspaceId": workspaceID, "personId": id, "name": name, "email": strings.ToLower(strings.TrimSpace(person.Email)),
			}).Execute(); err != nil {
				return err
			}
			continue
		}
		kind := notionMigrationPersonPerson
		if person.Type == notionMigrationPersonIntegration {
			kind = notionMigrationPersonIntegration
		}
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_notion_imported_people}} ([[workspace_id]], [[source_id]], [[display_name]], [[kind]], [[email]])
			VALUES ({:workspaceId}, {:sourceId}, {:name}, {:kind}, {:email})
			ON CONFLICT ([[workspace_id]], [[source_id]]) DO UPDATE SET
				[[display_name]] = excluded.[[display_name]], [[kind]] = excluded.[[kind]], [[email]] = excluded.[[email]]
		`).Bind(dbx.Params{
			"workspaceId": workspaceID, "sourceId": notionMigrationKeptID(id), "name": name, "kind": kind,
			"email": strings.ToLower(strings.TrimSpace(person.Email)),
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// lookupNotionImportedPeople names the kept Notion people and integrations
// among these IDs, an integration as a connection is named, and a workspace
// move's stand-ins by the names the move kept: every person a workspace
// keeps by name reads by one rule (keptImportedPeople).
func lookupNotionImportedPeople(app core.App, workspaceID string, ids []string) ([]workspacePerson, error) {
	kept, err := keptImportedPeople(app, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	people := make([]workspacePerson, 0, len(kept))
	for _, person := range kept {
		people = append(people, workspacePerson{UserID: person.ID, DisplayName: person.Name, Bot: person.bot()})
	}
	return people, nil
}

// keptImportedPerson is a person a workspace keeps by name, by the ID its
// pages name them by: a Notion migration's person or integration matched to
// no member, or a workspace move's person not paired.
type keptImportedPerson struct {
	ID    string `db:"source_id"`
	Name  string `db:"display_name"`
	Email string `db:"email"`
	Kind  string `db:"kind"`
}

// bot says whether the person is an integration, named as a connection is.
func (person keptImportedPerson) bot() bool { return person.Kind == notionMigrationPersonIntegration }

// keptNameSQL is whether the workspace the workspaceId param names keeps the
// person the param names by name, as keptImportedPeople reads them: a Notion
// person or integration, or a stand-in (notionMigrationKeptID). A migration
// keeps who made and changed what only among them (stampNotionImportedAuthors,
// keepImportedBlockAuthors), a Leafen source's stand-in too (2026-12-11:
// through a Leafen file into a workspace with pages, a stand-in's pages read
// as made by the person bringing them). A stand-in no name is known of is
// kept too: someone unknown made the page, not the person bringing it.
func keptNameSQL(param string) string {
	return `(instr({:` + param + `}, '` + workspaceImportPersonPrefix + `') = 1
		OR EXISTS (SELECT 1 FROM {{leafen_notion_imported_people}}
			WHERE [[workspace_id]] = {:workspaceId} AND [[source_id]] = {:` + param + `})
		OR EXISTS (SELECT 1 FROM {{leafen_workspace_moved_people}}
			WHERE [[workspace_id]] = {:workspaceId} AND [[person_id]] = {:` + param + `} AND [[name]] != ''))`
}

// keptImportedPeople reads the people among ids the workspace keeps by name:
// a move's stand-ins (lookupWorkspaceMovedPeople), then the Notion people and
// integrations, each with the name and email kept for them.
func keptImportedPeople(app core.App, workspaceID string, ids []string) ([]keptImportedPerson, error) {
	wanted := make([]string, 0, len(ids))
	for _, id := range ids {
		if strings.HasPrefix(id, importedPeopleSourcePrefix) {
			wanted = append(wanted, id)
		}
	}
	people, err := lookupWorkspaceMovedPeople(app, workspaceID, ids)
	if err != nil || len(wanted) == 0 {
		return people, err
	}
	encoded, err := json.Marshal(wanted)
	if err != nil {
		return nil, err
	}
	rows := []keptImportedPerson{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]], [[display_name]], [[kind]], [[email]] FROM {{leafen_notion_imported_people}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[source_id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[source_id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	return append(people, rows...), nil
}
