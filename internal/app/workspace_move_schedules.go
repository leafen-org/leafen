package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace on its way to another server takes no changes, so what repeats
// in it — a template's pages, a scheduled automation — waits, due, instead of
// running into the fence, which reads as its person's access taken away and
// stops it for good. The bundle carries a template's repeat as due, and the
// new server makes the page once; a workspace whose move fails makes it when
// the fence lifts; one that has moved makes no more
// (publishWorkspaceArchiveTemplateStatus).
//
// A workspace a bundle waits in, whole, while its pages are moved into another
// (notion_bundle_sources.go) is on its way too: what it holds goes on where it
// came from and where it is going. Its automations come in off
// (insertWorkspaceImportAutomationRecord), nothing in it repeats, and its
// dates, deadlines and verifications remind no one (workspaceHoldsBundle). They
// did, and a webhook went out a second time (2026-12-30).

// workspaceNotMovingSQL says the workspace the expression names isn't being
// sent to another server, hasn't moved to one, and isn't one a bundle waits in.
func workspaceNotMovingSQL(workspaceExpression string) string {
	return `NOT EXISTS (SELECT 1 FROM {{leafen_workspace_moves_out}} AS [[sent]] WHERE [[sent]].[[workspace_id]] = ` +
		workspaceExpression + ` AND ` + workspaceMoveFencesSQL("[[sent]].[[state]]", "[[sent]].[[step]]") + `)
		AND NOT EXISTS (SELECT 1 FROM {{leafen_bundle_import_sources}} AS [[waiting]] WHERE [[waiting]].[[staging_workspace_id]] = ` +
		workspaceExpression + `)`
}

// workspaceHoldsBundle says a bundle waits in a workspace for its pages to be
// moved, or did.
func workspaceHoldsBundle(app core.App, workspaceID string) (bool, error) {
	var holds bool
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_bundle_import_sources}} WHERE [[staging_workspace_id]] = {:id})`).
		Bind(dbx.Params{"id": workspaceID}).Row(&holds)
	return holds, err
}

// returnDatabaseTemplateRepeat puts back a run admitted just before its
// workspace started on its way: due again, a millisecond on, as a run is
// known by its time. False when the workspace isn't moving.
func returnDatabaseTemplateRepeat(app core.App, workspaceID string, run databaseTemplateRepeatJobPayload) (bool, error) {
	if _, moving := workspaceMovedTo(app, workspaceID); !moving {
		return false, nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_database_toolbar_template_state}}
		SET [[repeat_next_run_at]] = {:due}, [[repeat_runs]] = MAX([[repeat_runs]] - 1, 0)
		WHERE [[template_id]] = {:id} AND [[repeat_actor_id]] = {:actor} AND [[repeat_paused_reason]] = ''`).Bind(dbx.Params{
		"due": run.ScheduledFor + 1, "id": run.TemplateID, "actor": run.ActorID,
	}).Execute()
	return true, err
}
