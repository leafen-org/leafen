package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An automation's run follows its database. The database may move to another
// page between the edit the run is for and the run: the automations go with
// it, and the run, kept to the page the edit was made on, found none of them
// and ended without running any. A move once waited for a run still to come,
// which itself waited for the move to let its page go, and neither ended. The
// move doesn't wait for it now (assertBlockMoveDatabaseScopeQuiescent): the
// run waits the move out (waitsOutPageHold) and goes on where its database is.

// followMovedAutomationRun hands the part of a run whose databases are on
// another page now to a run of its own there, its events with what became of
// them so far.
func followMovedAutomationRun(app core.App, jobID string) error {
	moved := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[source]].[[page_id]] FROM {{leafen_database_automation_events}} [[event]]
			INDEXED BY [[idx_leafen_database_automation_events_job_id]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[event]].[[database_id]]
		WHERE [[event]].[[job_id]]={:job} AND [[event]].[[status]]<>'completed'
			AND [[source]].[[page_id]]<>'' AND [[source]].[[page_id]]<>[[event]].[[page_id]]
	`).Bind(dbx.Params{"job": jobID}).Column(&moved); err != nil || len(moved) == 0 {
		return err
	}
	return app.RunInTransaction(func(txApp core.App) error {
		for _, pageID := range moved {
			// Named by the run and the page, so one that comes back to a page it left takes its place there again.
			params := dbx.Params{"job": jobID, "next": automationStableID("haj", jobID, pageID), "page": pageID}
			if _, err := txApp.DB().NewQuery(`
				INSERT INTO {{leafen_jobs}}
					([[id]], [[owner]], [[workspace_id]], [[request_id]], [[request_hash]], [[kind]], [[page_id]],
					 [[status]], [[error_code]], [[not_before]], [[created]], [[updated]], [[payload_json]], [[cursor]],
					 [[processed_items]], [[total_items]], [[attempt]], [[max_attempts]], [[chunk_count]])
				SELECT {:next}, [[owner]], [[workspace_id]], [[request_id]] || ':' || {:page}, [[request_hash]], [[kind]], {:page},
					'queued', '', [[not_before]], [[created]], [[updated]], [[payload_json]], [[cursor]],
					[[processed_items]], [[total_items]], 0, [[max_attempts]], [[chunk_count]]
				FROM {{leafen_jobs}} WHERE [[id]]={:job}
				ON CONFLICT ([[id]]) DO UPDATE SET [[status]]='queued'
			`).Bind(params).Execute(); err != nil {
				return err
			}
			for _, table := range []string{"leafen_database_automation_events", "leafen_database_automation_schedule_occurrences"} {
				if _, err := txApp.DB().NewQuery(`
					UPDATE {{` + table + `}} SET [[job_id]]={:next},[[page_id]]={:page}
					WHERE [[job_id]]={:job} AND [[status]]<>'completed'
						AND [[database_id]] IN (SELECT [[id]] FROM {{leafen_data_sources}} WHERE [[page_id]]={:page})
				`).Bind(params).Execute(); err != nil {
					return errors.Join(errDatabaseAutomationUnavailable, err)
				}
			}
		}
		return nil
	})
}
