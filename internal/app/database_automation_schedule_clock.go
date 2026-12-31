package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/clockback"
)

// An automation's next run follows from its schedule alone, so one further away
// than its schedule has it from now on, or one over that isn't, was written by a
// clock that ran ahead and was put back since (internal/clockback): it had run
// for the days still to come, and rested till they were over. It is brought back
// to when its schedule has it next.
//
// Those days have their run already, which one of the same day would be taken
// for. It is written down as made now, before its day: one made before its time
// leaves that to the one that comes at it (databaseAutomationScheduleTime). A
// clock that was behind for a while and is put right has nothing of the days
// between run again: they are late by then.

type databaseAutomationScheduleNext struct {
	ID          string `db:"id"`
	Revision    int    `db:"revision"`
	TriggerJSON string `db:"trigger_json"`
	NextRunAt   int64  `db:"next_run_at"`
	UpdatedAt   int64  `db:"updated"`
	// RunAt is when its last run was made, by a clock that wasn't ahead.
	RunAt int64 `db:"run_at"`
}

// bringBackDatabaseAutomationSchedules brings the next runs back to when their
// schedules have them from a moment on, by a clock found put back.
func bringBackDatabaseAutomationSchedules(app core.App, from, now time.Time) error {
	return app.RunInTransaction(func(tx core.App) error {
		all := []databaseAutomationScheduleNext{}
		if err := tx.DB().NewQuery(`SELECT [[id]], [[revision]], [[trigger_json]], [[next_run_at]], [[updated]], ifnull((SELECT max([[created]])
				FROM {{leafen_database_automation_schedule_occurrences}} WHERE [[definition_id]] = [[definition]].[[id]] AND [[created]] <= {:ahead}), 0) AS [[run_at]]
			FROM {{leafen_database_automation_definitions}} [[definition]]
			WHERE [[trigger_type]] = 'schedule' AND [[status]] = 'active' AND ([[next_run_at]] = 0 OR [[next_run_at]] > {:ahead})`).
			Bind(dbx.Params{"ahead": now.Add(clockback.Slack).UnixMilli()}).All(&all); err != nil {
			return err
		}
		for _, each := range all {
			trigger := databaseAutomationTrigger{}
			if json.Unmarshal([]byte(each.TriggerJSON), &trigger) != nil {
				continue // paused as it comes due (admitDueDatabaseAutomationSchedules)
			}
			next, exists, err := nextDatabaseAutomationScheduleRun(trigger, clockback.After(from, now, time.UnixMilli(each.RunAt), time.UnixMilli(each.UpdatedAt)))
			if err != nil || !exists || each.NextRunAt > 0 && next.UnixMilli() >= each.NextRunAt {
				continue
			}
			if left, err := databaseAutomationScheduleRunsLeft(tx, each.ID, trigger, 0); err != nil {
				return err
			} else if !left {
				continue
			}
			if _, err := tx.DB().NewQuery(`UPDATE {{leafen_database_automation_schedule_occurrences}} SET [[created]] = {:now}
				WHERE [[definition_id]] = {:id} AND [[created]] > {:ahead}`).
				Bind(dbx.Params{"id": each.ID, "now": now.UnixMilli(), "ahead": now.Add(clockback.Slack).UnixMilli()}).Execute(); err != nil {
				return err
			}
			if _, err := tx.DB().NewQuery(`UPDATE {{leafen_database_automation_definitions}} SET [[next_run_at]] = {:next}
				WHERE [[id]] = {:id} AND [[revision]] = {:revision} AND [[status]] = 'active' AND [[next_run_at]] = {:was}`).
				Bind(dbx.Params{"next": next.UnixMilli(), "id": each.ID, "revision": each.Revision, "was": each.NextRunAt}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}

// dueDatabaseAutomationScheduleRun is the run that is due of a schedule whose
// next was at a time that passed, and the one after it. Of the times that
// passed while no one ran them — the server was off, its clock leapt ahead, a
// database waited in the trash — the last alone is run: ten mornings away tell
// of themselves once, not ten times in a minute, and an automation that ends
// after five runs has four left. The next is after now.
func dueDatabaseAutomationScheduleRun(
	trigger databaseAutomationTrigger, waited, now time.Time,
) (due, next time.Time, exists bool, err error) {
	due = waited
	// From here to now its last run is found, however long ago the first of them was.
	from, last := waited, now
	if end, ends := parseDatabaseAutomationScheduleDate(trigger.EndsOn); ends {
		if over := time.Unix((end.Ordinal+2)*int64((24*time.Hour)/time.Second), 0); over.Before(now) {
			last = over
		}
	}
	if near := last.AddDate(0, 0, -int(databaseAutomationScheduleSearchDays(trigger))-2); near.After(from) {
		from = near
	}
	for {
		next, exists, err = nextDatabaseAutomationScheduleRun(trigger, from)
		if err != nil || !exists || next.After(now) {
			return due, next, exists, err
		}
		due, from = next, next
	}
}

// databaseAutomationScheduleTime is the time a run due at one is kept by: that
// one, or, where one made before it is kept by it already, the next thousandth
// of a second that has none. ran says it isn't run again: one was made at its
// time, or it is late for it now.
func databaseAutomationScheduleTime(app core.App, definition storedDatabaseAutomationDefinition, now time.Time) (at int64, ran bool, err error) {
	for at = definition.NextRunAt; ; at++ {
		made := []int64{}
		if err := app.DB().NewQuery(`SELECT [[created]] FROM {{leafen_database_automation_schedule_occurrences}}
			WHERE [[definition_id]] = {:id} AND [[definition_revision]] = {:revision} AND [[scheduled_for]] = {:at}`).
			Bind(dbx.Params{"id": definition.ID, "revision": definition.Revision, "at": at}).Column(&made); err != nil {
			return 0, false, err
		}
		if len(made) == 0 {
			return at, false, nil
		}
		if made[0] >= definition.NextRunAt || now.Sub(time.UnixMilli(definition.NextRunAt)) > clockback.Late {
			return at, true, nil
		}
	}
}
