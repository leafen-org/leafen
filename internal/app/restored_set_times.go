package app

import (
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/clockback"
)

// What comes at set times has its next time in the data, so a backup brings
// back times that came since it was made. The server did what was to be done at
// them, as like as not, and what says so went with the rest: found due, each
// went a second time as the restored data opened — a mail, a webhook, a page
// (2026-12-30). They stay passed, as the installed apps' do (passTimes,
// internal/platform), and each goes on from its next time after the restore,
// which one that was to come while the server was off keeps too. What a
// restored server had waiting that didn't come at a set time — a webhook an app
// took — is done all the same: what came of it isn't in the data any more; only
// what was to go outside stays unsent (settleUnsent). A standby that takes over
// and a server that moved go on where the data stood, and pass nothing.

// passSetTimes has the times till now stay passed, as the restored data takes
// its new history.
func passSetTimes(tx core.App, now time.Time) error {
	return errors.Join(passDatabaseAutomationTimes(tx, now), passDatabaseTemplateTimes(tx, now), passNotificationDigestTimes(tx, now), passAppScheduleTimes(tx, now))
}

// passDatabaseAutomationTimes sets the automations' next runs after now.
func passDatabaseAutomationTimes(tx core.App, now time.Time) error {
	all := []databaseAutomationScheduleNext{}
	if err := tx.DB().NewQuery(`SELECT [[id]], [[revision]], [[trigger_json]], [[next_run_at]] FROM {{leafen_database_automation_definitions}}
		WHERE [[trigger_type]] = 'schedule' AND [[status]] = 'active' AND [[next_run_at]] > 0 AND [[next_run_at]] <= {:now}`).
		Bind(dbx.Params{"now": now.UnixMilli()}).All(&all); err != nil {
		return err
	}
	for _, each := range all {
		trigger := databaseAutomationTrigger{}
		if json.Unmarshal([]byte(each.TriggerJSON), &trigger) != nil {
			continue // paused as it comes due (admitDueDatabaseAutomationSchedules)
		}
		_, next, exists, err := dueDatabaseAutomationScheduleRun(trigger, time.UnixMilli(each.NextRunAt).UTC(), now)
		if err != nil {
			continue // likewise
		}
		at := int64(0)
		if exists {
			at = next.UnixMilli()
		}
		if _, err := tx.DB().NewQuery(`UPDATE {{leafen_database_automation_definitions}} SET [[next_run_at]] = {:next} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"next": at, "id": each.ID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// passDatabaseTemplateTimes sets the repeating templates' next pages after now.
func passDatabaseTemplateTimes(tx core.App, now time.Time) error {
	all := []databaseTemplateRepeatDue{}
	if err := tx.DB().NewQuery(`SELECT [[template_id]], [[repeat_json]], [[repeat_runs]] FROM {{leafen_database_toolbar_template_state}}
		WHERE [[repeat_next_run_at]] > 0 AND [[repeat_next_run_at]] <= {:now} AND [[deleted_at]] = '' AND [[repeat_paused_reason]] = ''`).
		Bind(dbx.Params{"now": now.UnixMilli()}).All(&all); err != nil {
		return err
	}
	for _, each := range all {
		if _, _, ok := storedDatabaseTemplateRepeat(each.RepeatJSON); !ok {
			continue // paused as it comes due (admitDueDatabaseTemplateRepeats)
		}
		if _, err := tx.DB().NewQuery(`UPDATE {{leafen_database_toolbar_template_state}} SET [[repeat_next_run_at]] = {:next} WHERE [[template_id]] = {:id}`).
			Bind(dbx.Params{"next": databaseTemplateRepeatNextRunAt(each.RepeatJSON, each.Runs, now), "id": each.TemplateID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// passNotificationDigestTimes has the digests till now stay sent: the next
// tells of what changed since the last of them, at its own time of day.
func passNotificationDigestTimes(tx core.App, now time.Time) error {
	for _, kind := range []string{notificationDigestPageUpdates, notificationDigestWorkspace} {
		if _, err := tx.DB().NewQuery(`UPDATE {{leafen_notification_digests}} SET [[attempts]] = 0,
			[[last_sent_at]] = [[next_due_at]] + {:period} * (({:now} - [[next_due_at]]) / {:period}),
			[[next_due_at]] = [[next_due_at]] + {:period} * (({:now} - [[next_due_at]]) / {:period} + 1)
			WHERE [[kind]] = {:kind} AND [[next_due_at]] > 0 AND [[next_due_at]] <= {:now}`).
			Bind(dbx.Params{"kind": kind, "period": notificationDigestPeriod(kind).Milliseconds(), "now": now.UnixMilli()}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// passAppScheduleTimes lets go of the page plugins' schedules that waited or
// ran as the backup was made.
func passAppScheduleTimes(tx core.App, now time.Time) error {
	_, err := tx.DB().NewQuery(`UPDATE {{leafen_app_hook_events}} SET [[status]] = 'skipped', [[finished_at]] = {:now}
		WHERE [[kind]] = 'schedule' AND [[status]] IN ('waiting', 'running')`).Bind(dbx.Params{"now": now.UnixMilli()}).Execute()
	return err
}

// setTimesPassed is the moment till which set times stay passed: when the
// server's data last came back from a backup, zero where it never did. A clock
// that ran ahead then says nothing once it is put back (internal/clockback).
func setTimesPassed(app core.App, now time.Time) (time.Time, error) {
	return dataCameBack(app, now, timesPassAfter)
}

// dataCameBack is when the server's data last took a new history for a cause
// counted holds of, zero where the last was for another.
func dataCameBack(app core.App, now time.Time, counted func(cause string) bool) (time.Time, error) {
	cause, changed := "", int64(0)
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[cause]], [[changed_at]] FROM {{leafen_data_epoch}} WHERE [[id]] = 'current'`), &cause, &changed); err != nil {
		return time.Time{}, err
	}
	if at := time.UnixMilli(changed); counted(cause) && !clockback.Ahead(at, now) {
		return at, nil
	}
	return time.Time{}, nil
}

// timesPassAfter says whether data that took a new history so came back from a backup.
func timesPassAfter(cause string) bool {
	return cause == dataEpochCauseRestore || cause == dataEpochCauseUndo
}
