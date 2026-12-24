package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A template's repeat may end after so many pages ("실행 횟수"), as a
// recurring automation's does: its state counts
// the pages it was admitted for, through any edit of the repeat, and once
// the count is reached it makes no more.

// databaseTemplateRepeatRunsLeft says whether a repeat that ends after so
// many pages has pages left after those it was admitted for.
func databaseTemplateRepeatRunsLeft(trigger databaseAutomationTrigger, runs int) bool {
	return trigger.EndsAfter <= 0 || runs < trigger.EndsAfter
}

// stopDatabaseTemplateRepeat pauses a repeat whose person can no longer edit
// the database — but one whose workspace started on its way to another
// server meanwhile waits there, due (workspace_move_schedules.go).
func stopDatabaseTemplateRepeat(app core.App, workspaceID string, run databaseTemplateRepeatJobPayload) error {
	if waits, err := returnDatabaseTemplateRepeat(app, workspaceID, run); err != nil || waits {
		return err
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_database_toolbar_template_state}}
		SET [[repeat_paused_reason]] = {:reason}, [[repeat_next_run_at]] = 0
		WHERE [[template_id]] = {:id} AND [[repeat_actor_id]] = {:actor}`).Bind(dbx.Params{
		"reason": databaseTemplateRepeatPausedAccess, "id": run.TemplateID, "actor": run.ActorID,
	}).Execute()
	return err
}
