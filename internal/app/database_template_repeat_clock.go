package app

import (
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/clockback"
)

// A template that repeats rested by a clock put back as an automation does, and
// goes on as one does (database_automation_schedule_clock.go): its next page is
// brought back to when its schedule has it next, and the day a clock that ran
// ahead made one of has another as it comes.

type databaseTemplateRepeatNext struct {
	databaseTemplateRepeatDue
	ChangedAt string `db:"updated_at"`
}

// bringBackDatabaseTemplateRepeats brings the next pages back to when their
// schedules have them from a moment on, by a clock found put back.
func bringBackDatabaseTemplateRepeats(app core.App, from, now time.Time) error {
	return app.RunInTransaction(func(tx core.App) error {
		all := []databaseTemplateRepeatNext{}
		if err := tx.DB().NewQuery(`SELECT [[state]].[[template_id]], [[state]].[[repeat_json]], [[state]].[[repeat_next_run_at]],
				[[state]].[[repeat_runs]], [[state]].[[authority_revision]], [[template]].[[updated_at]]
			FROM {{leafen_database_toolbar_template_state}} [[state]]
			JOIN {{leafen_database_templates}} [[template]] ON [[template]].[[id]] = [[state]].[[template_id]]
			WHERE [[state]].[[repeat_json]] <> '' AND [[state]].[[deleted_at]] = '' AND [[state]].[[repeat_paused_reason]] = ''
				AND ([[state]].[[repeat_next_run_at]] = 0 OR [[state]].[[repeat_next_run_at]] > {:ahead})`).
			Bind(dbx.Params{"ahead": now.Add(clockback.Slack).UnixMilli()}).All(&all); err != nil {
			return err
		}
		for _, each := range all {
			changed, _ := time.Parse(time.RFC3339Nano, each.ChangedAt)
			next := databaseTemplateRepeatNextRunAt(each.RepeatJSON, each.Runs, clockback.After(from, now, changed))
			for next > 0 && next <= now.UnixMilli() {
				_, made, err := databaseTemplateRepeatJob(tx, each.databaseTemplateRepeatDue, next)
				if err != nil {
					return err
				}
				if !slices.ContainsFunc(made, func(at time.Time) bool { return !clockback.Ahead(at, now) }) {
					break
				}
				next = databaseTemplateRepeatNextRunAt(each.RepeatJSON, each.Runs, time.UnixMilli(next).UTC())
			}
			if next == 0 || each.NextRunAt > 0 && next >= each.NextRunAt {
				continue
			}
			if _, err := tx.DB().NewQuery(`UPDATE {{leafen_database_toolbar_template_state}} SET [[repeat_next_run_at]] = {:next}
				WHERE [[template_id]] = {:id} AND [[repeat_next_run_at]] = {:was}`).
				Bind(dbx.Params{"next": next, "id": each.TemplateID, "was": each.NextRunAt}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}

// databaseTemplateRepeatJob is the job that makes a repeat's page of a time: by
// that time, or, where one is made of it already, by the next thousandth of a
// second that has none; and when those there are were made.
func databaseTemplateRepeatJob(app core.App, repeat databaseTemplateRepeatDue, at int64) (id string, made []time.Time, err error) {
	for ; ; at++ {
		id = automationStableID("htr", repeat.TemplateID, strconv.Itoa(repeat.Revision), strconv.FormatInt(at, 10))
		one := []int64{}
		if err := app.DB().NewQuery(`SELECT [[created]] FROM {{leafen_jobs}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": id}).Column(&one); err != nil {
			return "", nil, err
		}
		if len(one) == 0 {
			return id, made, nil
		}
		made = append(made, time.UnixMilli(one[0]))
	}
}
