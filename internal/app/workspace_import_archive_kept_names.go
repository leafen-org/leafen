package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A Leafen file of pages moved from Notion names in its people values the
// Notion people its workspace kept by name (notion-user:<their Notion ID>,
// notion_imported_people.go), each with the name and email the migration
// read for them. A restore keeps those names as its workspace keeps people by
// name, so they read by name wherever the workspace names them by ID — a
// mention, GET /v1/users/{id}, a move reading the restored pages again (a
// Leafen file brought into a workspace that has pages, notion_bundle_sources.go)
// — and pair with a member as they did where the file was made (2026-12-09:
// moved into a workspace with pages, such a person came with no name). A name
// the workspace keeps for them already stays. Its pages' text names them
// too, each mention with what the migration knew of them
// (notion_block_person_mention.go), which a restore keeps the same way: one
// only a page's text mentions has no people value to carry their name
// (2026-12-11: moved on through a Leafen file into a workspace with pages,
// such a person came kept by no name, read nowhere by name but the mention's
// own words). A person a workspace move from another Leafen server didn't
// pair is kept by name the same way, by their stand-in
// (leafen-user:<their ID>, workspace_move_history_people.go), whose name and
// email its people values and its mentions' records carry: a restore keeps
// them as the move kept them, so an agent asking notion-get-users by that ID
// and a move reading the restored pages again find them by name (2026-12-11:
// such a person, through a Leafen file, was found by no one by their ID, and
// moved on into a workspace with pages came with no name).

// keepWorkspaceImportArchivePeopleNames keeps the names of the people kept by
// name that the operations' people values carry.
func keepWorkspaceImportArchivePeopleNames(app core.App, workspaceID string, operations []graphOperation) error {
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		for _, value := range operation.Row.Values {
			if value.Type != graphValueTypePerson {
				continue
			}
			people := []any{}
			if json.Unmarshal(value.Value, &people) != nil {
				continue
			}
			for _, item := range people {
				person, _ := item.(map[string]any)
				if err := keepWorkspaceImportArchivePersonName(app, workspaceID, person); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// keepWorkspaceImportArchiveMentionedNames keeps the names of the people
// kept by name that the restored text's mentions carry, by block: a Notion
// person's record, or beside a stand-in's ID what the move knew of them.
func keepWorkspaceImportArchiveMentionedNames(app core.App, workspaceID string, deltas map[string][]crdt.Delta) error {
	for _, runs := range deltas {
		for _, run := range runs {
			person, _ := run.Attributes[notionKeptNotionPersonKey].(map[string]any)
			standIn, _ := run.Attributes[notionKeptLeafenPersonKey].(map[string]any)
			if userID, _ := run.Attributes["userId"].(string); person == nil && standIn != nil &&
				strings.HasPrefix(userID, workspaceImportPersonPrefix) {
				person = map[string]any{"id": userID, "displayName": standIn["displayName"], "email": standIn["email"]}
			}
			if run.Op != crdt.DeltaOpInsert || person == nil {
				continue
			}
			if err := keepWorkspaceImportArchivePersonName(app, workspaceID, person); err != nil {
				return err
			}
		}
	}
	return nil
}

// keepWorkspaceImportArchivePersonName keeps the name a people value's or a
// mention's record of a person kept by name carries — a Notion person, or a
// move's stand-in — a name the workspace keeps for them already staying.
func keepWorkspaceImportArchivePersonName(app core.App, workspaceID string, person map[string]any) error {
	id, _ := person["id"].(string)
	name, _ := person["displayName"].(string)
	if !validImportedPeopleSourceID(id) || strings.TrimSpace(name) == "" {
		return nil
	}
	email, _ := person["email"].(string)
	if strings.HasPrefix(id, workspaceImportPersonPrefix) {
		_, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_workspace_moved_people}} ([[workspace_id]], [[person_id]], [[name]], [[email]])
			VALUES ({:workspaceId}, {:personId}, {:name}, {:email})
			ON CONFLICT ([[workspace_id]], [[person_id]]) DO NOTHING
		`).Bind(dbx.Params{
			"workspaceId": workspaceID, "personId": id, "name": strings.TrimSpace(name),
			"email": strings.ToLower(strings.TrimSpace(email)),
		}).Execute()
		return err
	}
	kind := notionMigrationPersonPerson
	if userType, _ := person["notionUserType"].(string); userType == "bot" {
		kind = notionMigrationPersonIntegration
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_imported_people}} ([[workspace_id]], [[source_id]], [[display_name]], [[kind]], [[email]])
		VALUES ({:workspaceId}, {:sourceId}, {:name}, {:kind}, {:email})
		ON CONFLICT ([[workspace_id]], [[source_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "sourceId": id, "name": strings.TrimSpace(name), "kind": kind,
		"email": strings.ToLower(strings.TrimSpace(email)),
	}).Execute()
	return err
}

// workspaceImportArchiveKeptPeopleOf takes from a line what it carries of
// the people kept by name it names first (keptPeople,
// workspace_export_kept_people.go), as records of them.
func workspaceImportArchiveKeptPeopleOf(value map[string]any) []map[string]any {
	listed, _ := value[workspaceArchiveKeptPeopleKey].([]any)
	delete(value, workspaceArchiveKeptPeopleKey)
	people := make([]map[string]any, 0, len(listed))
	for _, item := range listed {
		if person, _ := item.(map[string]any); person != nil {
			record := map[string]any{"id": person["id"], "displayName": person["name"], "email": person["email"]}
			if kind, _ := person["kind"].(string); kind == notionMigrationPersonIntegration {
				record["notionUserType"] = "bot"
			}
			people = append(people, record)
		}
	}
	return people
}

// keepWorkspaceImportArchiveKeptPeople keeps the names of those records.
func keepWorkspaceImportArchiveKeptPeople(app core.App, workspaceID string, people []map[string]any) error {
	for _, person := range people {
		if err := keepWorkspaceImportArchivePersonName(app, workspaceID, person); err != nil {
			return err
		}
	}
	return nil
}
