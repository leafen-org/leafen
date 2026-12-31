//go:build !leafen_noapps

package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/clockback"
)

// A schedule goes into the queue once for its minute, by a line of its own
// there. A server whose clock ran ahead and was put back had lines of minutes
// still to come: each schedule was passed over as its real minute came, for as
// long as the clock had been ahead (2026-12-29). Those lines go once the clock
// has stayed back for a while (internal/clockback): until then no schedule is queued, and
// those of the minutes meanwhile are then.

// appClockBack is a clock found put back that is waited for.
type appClockBack struct{ clockback.Back }

// queue queues the schedules due at the minute, by the clock as it stands.
func (back *appClockBack) queue(app core.App, now time.Time) error {
	minute, ahead := now.Truncate(time.Minute), false
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_app_hook_events}}
		WHERE [[received_at]] > {:from} AND [[kind]] = 'schedule' AND [[status]] <> 'running')`).
		Bind(dbx.Params{"from": now.Add(clockback.Slack).UnixMilli()}).Row(&ahead); err != nil {
		return err
	}
	if !ahead {
		back.Over()
		return queueDueAppSchedules(app, now)
	}
	from, goes := back.Found(now, serverProgramMadeAt())
	if !goes {
		return nil
	}
	if err := app.RunInTransaction(func(tx core.App) error {
		if _, err := tx.DB().NewQuery(`DELETE FROM {{leafen_app_hook_events}}
			WHERE [[received_at]] >= {:from} AND [[kind]] = 'schedule' AND [[status]] <> 'running'`).Bind(dbx.Params{"from": from.UnixMilli()}).Execute(); err != nil {
			return err
		}
		_, err := tx.DB().NewQuery(`UPDATE {{leafen_app_schedule_states}} SET [[last_queued_at]] = {:now} WHERE [[last_queued_at]] > {:now}`).
			Bind(dbx.Params{"now": now.UnixMilli()}).Execute()
		return err
	}); err != nil {
		return err
	}
	app.Logger().Warn("leafen app schedules: the server's clock was put back, and they go by it from here")
	back.Over()
	// Held meanwhile (server_work_held.go), it may be long since: those aren't made up.
	if earliest := minute.Add(-2 * clockback.Stays); from.Before(earliest) {
		from = earliest
	}
	for each := from; !each.After(minute); each = each.Add(time.Minute) {
		if err := queueDueAppSchedules(app, each); err != nil {
			return err
		}
	}
	return nil
}
