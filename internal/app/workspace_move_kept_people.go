package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The people a workspace keeps by name go with it when it moves to another
// Leafen server again: a person an earlier move didn't pair
// (leafen-user:<their ID>, workspace_move_history_people.go) and a Notion
// person or integration a migration matched to no member
// (notion-user:<their Notion ID>, notion_imported_people.go). The move sends
// them with its people, not paired and by the ID the workspace keeps them by,
// and its bundle names them beside the accounts its lines name: who made and
// last changed a page or database page (keptCreatedBy, keptLastEditedBy —
// the last editor while the page is as they left it) and who wrote a comment
// (keptAuthorId). The new server keeps their names and those records as the
// old one did, so they read by name there and pair once they have an account
// (2026-12-02: a second move brought pages made, last changed and commented
// on by someone the first move didn't pair as the mover's, and their
// reactions and versions with no name).

// archiveKeptAuthors are, beside a line's createdBy and lastEditedBy, its
// maker and last editor among the people its workspace keeps by name.
type archiveKeptAuthors struct {
	KeptCreatedBy    string `json:"keptCreatedBy,omitempty"`
	KeptLastEditedBy string `json:"keptLastEditedBy,omitempty"`
}

// workspaceExportKeptAuthorsPatch is the JSON a page or database page line
// adds for them, for the page pageID names; {} for none.
func workspaceExportKeptAuthorsPatch(pageID string) string {
	return `COALESCE((SELECT json_object('keptCreatedBy', NULLIF([[authors]].[[created_source]], ''),
			'keptLastEditedBy', CASE WHEN ` + importedPersonEditStandsSQL + ` THEN NULLIF([[authors]].[[edited_source]], '') END)
		FROM {{leafen_notion_imported_authors}} AS [[authors]] JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[authors]].[[page_id]]
		WHERE [[authors]].[[page_id]] = ` + pageID + `), '{}')`
}

// workspaceExportKeptCommentAuthorPatch is the JSON a comment line adds for
// the person kept by name who wrote it; {} for none.
const workspaceExportKeptCommentAuthorPatch = `COALESCE((SELECT json_object('keptAuthorId', [[kept]].[[source_id]])
	FROM {{leafen_imported_comment_authors}} AS [[kept]] WHERE [[kept]].[[comment_id]] = [[items]].[[id]]), '{}')`

// workspaceImportKeptPerson reports whether a person a bundle names is one
// its workspace kept by name, whom a move brings by that same ID.
func workspaceImportKeptPerson(sourceID string) bool {
	return validImportedPeopleSourceID(sourceID)
}

// workspaceImportStandInID is the ID a person a move didn't pair goes by
// here: the one their workspace kept them by, or a stand-in made of theirs.
func workspaceImportStandInID(sourceID string) string {
	if workspaceImportKeptPerson(sourceID) {
		return sourceID
	}
	return workspaceImportPersonPrefix + sourceID
}

// workspaceImportArchiveKeptOr is who a line names as its maker, last editor
// or writer: the person kept by name it names beside the account — where the
// move brings them, and where it names no one by that ID or there is no
// move (workspaceImportArchivePerson) — else the account.
func workspaceImportArchiveKeptOr(db workspaceImportArchiveQueryer, kept, account string) (string, error) {
	if kept == "" {
		return account, nil
	}
	_, standIn, known, err := workspaceImportArchivePerson(db, kept)
	if err != nil || !known || standIn == nil {
		return account, err
	}
	return kept, nil
}

// workspaceMoveKeptPeopleOf are the people a workspace keeps by name, as a
// move sends them: not paired, with what it keeps of them. Those it invited
// go as such (workspaceMoveInviteesOf).
func workspaceMoveKeptPeopleOf(app core.App, workspaceID string) ([]workspaceImportPerson, error) {
	kept := []struct {
		ID    string `db:"source_id"`
		Name  string `db:"name"`
		Email string `db:"email"`
		Kind  string `db:"kind"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[person_id]] AS [[source_id]], [[name]], [[email]], '' AS [[kind]] FROM {{leafen_workspace_moved_people}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[name]] != ''
			AND NOT EXISTS (SELECT 1 FROM {{leafen_people_value_invitees}} [[invitee]] WHERE [[invitee]].[[workspace_id]] = {:workspaceId}
				AND [[person_id]] = ` + movedInviteePersonSQL("[[invitee]].[[id]]") + `)
		UNION ALL
		SELECT [[source_id]], [[display_name]] AS [[name]], [[email]], [[kind]] FROM {{leafen_notion_imported_people}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[display_name]] != ''
		ORDER BY [[source_id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID}).All(&kept); err != nil {
		return nil, err
	}
	people := make([]workspaceImportPerson, 0, len(kept))
	for _, person := range kept {
		if workspaceImportKeptPerson(person.ID) {
			people = append(people, workspaceImportPerson{SourceID: person.ID, Name: person.Name, Email: person.Email, Kind: person.Kind})
		}
	}
	return people, nil
}

// keepWorkspaceMovedNotionPerson keeps, as its migration did, the name of a
// Notion person or integration a moved workspace kept.
func keepWorkspaceMovedNotionPerson(app core.App, workspaceID string, person workspaceImportPerson) error {
	kind := notionMigrationPersonPerson
	if person.Kind == notionMigrationPersonIntegration {
		kind = notionMigrationPersonIntegration
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_imported_people}} ([[workspace_id]], [[source_id]], [[display_name]], [[kind]], [[email]])
		VALUES ({:workspaceId}, {:sourceId}, {:name}, {:kind}, {:email})
		ON CONFLICT ([[workspace_id]], [[source_id]]) DO UPDATE SET
			[[display_name]] = excluded.[[display_name]], [[kind]] = excluded.[[kind]], [[email]] = excluded.[[email]]
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "sourceId": person.SourceID, "name": strings.TrimSpace(person.Name), "kind": kind,
		"email": strings.ToLower(strings.TrimSpace(person.Email)),
	}).Execute()
	return err
}
