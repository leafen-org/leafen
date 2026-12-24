package app

import (
	"encoding/json"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An imported person can be matched to someone invited who hasn't come in
// yet, on the imported people screen or by a migration's plan that invites
// them. Their values name the invitation at once and become the account's
// when it comes in, and so does what they made and last changed there: who
// they were matched to is kept with the workspace's other matches
// (imported_people_pairs.go), and read as the invitee is turned
// (endPeopleValueInvitee). The records become a member's alone, as only a
// member is matched to them outright: of someone whose invitation was taken
// back, or who came in as a guest, the match goes on naming the invitation
// until they are a member (turnPairedInviteesOf).

// rememberInvitedImportedPeople keeps whom a migration's people step matched
// to an invitation, once it is done. A match made on the screen since the
// run began, at began, is the later word and stays.
func rememberInvitedImportedPeople(app core.App, workspaceID string, mappings map[string]string, began int64) error {
	invited := map[string]string{}
	for source, target := range mappings {
		if peopleValueInviteeIDShape(target) {
			invited[source] = target
		}
	}
	return keepImportedPeoplePairs(app, workspaceID, invited, began)
}

// importedPeopleInviteesNamed are the invitees among a mapping's targets.
func importedPeopleInviteesNamed(mappings map[string]string) []string {
	invitees := []string{}
	for _, target := range mappings {
		if peopleValueInviteeIDShape(target) {
			invitees = append(invitees, target)
		}
	}
	return invitees
}

// turnPairedInviteesOf has what an imported person made become the account's
// that they were matched to by its invitation and that wasn't a member as it
// came in: it is one now.
func turnPairedInviteesOf(app core.App, workspaceID, userID string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_people_value_invitees}} SET [[converted_at]] = 0
		WHERE [[workspace_id]] = {:workspaceId} AND [[joined_user_id]] = {:user} AND [[converted_at]] > 0
			AND [[id]] IN (SELECT [[target_id]] FROM {{leafen_imported_people_pairs}} WHERE [[workspace_id]] = {:workspaceId})`).
		Bind(dbx.Params{"workspaceId": workspaceID, "user": userID}).Execute()
	return err
}

// pairedByInvitation leaves out of what a run remembers whom its plan invites
// by the same address: the plan invites them again, which finds the member
// they are by now, or that their invitation was cancelled since.
func pairedByInvitation(workspaceID string, remembered, emails map[string]string) map[string]string {
	kept := maps.Clone(remembered)
	maps.DeleteFunc(kept, func(id, target string) bool {
		email := emails[notionMigrationSourceKey(id)]
		return email != "" && target == peopleValueInviteeID(workspaceID, email)
	})
	return kept
}

// pairPeopleInvitedByPlans is a migration's content: before it a people step
// kept no word of whom it matched to an invitation, so what they made kept
// their name from there once they came in. Those the plan of a finished run
// invites are matched to their invitation, where nothing was said of them
// since; the ones already here are gone over once more by the runner, but
// where that would open pages to them (holdPeopleRuleOpenings).
func pairPeopleInvitedByPlans(app core.App) error {
	migrations := []storedInvitingMigration{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[workspace_id]], [[plan_json]], [[plan_revision]], [[run_plan_revision]], [[run_state]], [[run_report_json]]
		FROM {{leafen_notion_migrations}}
		WHERE ([[last_done_run_started_at]] > 0 OR [[run_state]] = {:done}) AND json_valid([[plan_json]])
			AND EXISTS (SELECT 1 FROM json_each([[plan_json]], '$.people') AS [[person]] WHERE json_extract([[person]].[[value]], '$.action') = {:invite})
		ORDER BY [[run_started_at]] DESC, [[id]]
	`).Bind(dbx.Params{"invite": notionMigrationChoiceInvite, "done": notionMigrationRunDone}).All(&migrations); err != nil {
		return err
	}
	for _, migration := range migrations {
		pairs, err := migration.invited(app)
		if err != nil {
			return err
		}
		if err := pairImportedPeopleAnew(app, migration.WorkspaceID, pairs); err != nil {
			return err
		}
	}
	return holdPeopleRuleOpenings(app)
}

type storedInvitingMigration struct {
	ID              string `db:"id"`
	WorkspaceID     string `db:"workspace_id"`
	PlanJSON        string `db:"plan_json"`
	PlanRevision    int    `db:"plan_revision"`
	RunPlanRevision int    `db:"run_plan_revision"`
	RunState        string `db:"run_state"`
	RunReportJSON   string `db:"run_report_json"`
}

// invited are the people of the plan its runs matched to an invitation: those
// a people step's own mapping names so, and, those mappings being kept for a
// while only, everyone the plan invites when the last run was made by it and
// left no one out.
func (migration storedInvitingMigration) invited(app core.App) (map[string]string, error) {
	plan, report := notionMigrationPlan{}, notionMigrationRunReport{}
	if json.Unmarshal([]byte(migration.PlanJSON), &plan) != nil || json.Unmarshal([]byte(migration.RunReportJSON), &report) != nil {
		return nil, nil
	}
	emails, err := notionMigrationInviteEmails(notionMigrationScanStore{app: app, migrationID: migration.ID, workspaceID: migration.WorkspaceID}, plan.People)
	if err != nil {
		return nil, err
	}
	whole := migration.RunState == notionMigrationRunDone && migration.RunPlanRevision == migration.PlanRevision &&
		report.PeopleError == "" && report.PeopleNotInvited == 0 && report.PeopleInviteRefused == 0
	mapped, err := importedPeopleMappedByRuns(app, migration.WorkspaceID)
	if err != nil {
		return nil, err
	}
	pairs := map[string]string{}
	for _, person := range plan.People {
		email := emails[notionMigrationSourceKey(person.NotionUserID)]
		if notionMigrationPersonChoice(person) != notionMigrationChoiceInvite || email == "" {
			continue
		}
		source, invitee := notionMigrationKeptID(canonicalNotionID(person.NotionUserID)), peopleValueInviteeID(migration.WorkspaceID, email)
		if whole || mapped[source] == invitee {
			pairs[source] = invitee
		}
	}
	return pairs, nil
}

// importedPeopleMappedByRuns is what the people steps still kept made each
// imported person, the latest last.
func importedPeopleMappedByRuns(app core.App, workspaceID string) (map[string]string, error) {
	kept := []string{}
	if err := app.DB().NewQuery(`SELECT [[mappings_json]] FROM {{leafen_imported_people_mapping_jobs}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[status]] = 'completed' AND substr([[request_id]], 1, 17) = 'notion-migration-'
		ORDER BY [[completed_at]], [[id]]`).Bind(dbx.Params{"workspaceId": workspaceID}).Column(&kept); err != nil {
		return nil, err
	}
	mapped := map[string]string{}
	for _, one := range kept {
		mappings := map[string]string{}
		if json.Unmarshal([]byte(one), &mappings) == nil {
			maps.Copy(mapped, mappings)
		}
	}
	return mapped, nil
}

// pairImportedPeopleAnew keeps the pairs no one said anything of, whose
// invitee the workspace still knows, and has those here turned once more.
func pairImportedPeopleAnew(app core.App, workspaceID string, pairs map[string]string) error {
	for _, source := range slices.Sorted(maps.Keys(pairs)) {
		target := pairs[source]
		written, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_imported_people_pairs}} ([[workspace_id]],[[source_id]],[[target_id]],[[mapped_at]])
			SELECT {:workspaceId},{:sourceId},{:targetId},{:now}
			WHERE EXISTS (SELECT 1 FROM {{leafen_people_value_invitees}} WHERE [[workspace_id]] = {:workspaceId} AND [[id]] = {:targetId})
			ON CONFLICT ([[workspace_id]],[[source_id]]) DO NOTHING
		`).Bind(dbx.Params{"workspaceId": workspaceID, "sourceId": source, "targetId": target, "now": time.Now().UTC().UnixMilli()}).Execute()
		if err != nil {
			return err
		}
		if paired, err := written.RowsAffected(); err != nil {
			return err
		} else if paired == 0 {
			continue
		}
		if err := turnInviteesNamedAgain(app, workspaceID, target); err != nil {
			return err
		}
	}
	return nil
}
