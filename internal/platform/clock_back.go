package platform

import (
	"context"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/clockback"
)

// A server whose clock ran ahead — hours, by a time zone taken for another, or
// days — and was put right went by what it had written down meanwhile: the
// minute the schedules were last looked at was still to come, and each run made
// early had its line. Nothing the apps do at set times ran for as long as the
// clock had been ahead, started again or not, and no one was told (2026-12-29).
//
// So a clock put back is found where the schedules are looked at, each minute
// and as the server starts, and the runs of times still to come are let go of
// once it stayed so (internal/clockback): each comes due again, at its own time.
// What ran early runs once more for that, the one time a set time goes twice.
// Until then nothing runs, as before, and what came due meanwhile goes then.
//
// What else is counted by its time — a day's mails, an hour's notices, when a
// webhook's call is tried again — leaves out what is still to come as it is
// counted (yetToCome), and nothing of it is written anew.

// yetToCome is from when a moment written down is one of a clock since put back.
func yetToCome(now time.Time) string { return stamp(now.Add(clockback.Slack)) }

// goesOnBack says whether the schedules go on by a clock that stands before
// what was looked at last, and after which minute, so that what came due since
// it was put back goes too. The caller holds looked.
func (service *Service) goesOnBack(ctx context.Context, was, now time.Time) (looked time.Time, goesOn bool) {
	from, goes := service.looked.back.Found(now, service.checks.MadeAt)
	if !goes {
		return time.Time{}, false
	}
	looked = from.Add(-time.Minute)
	if err := service.letGoOfAhead(ctx, looked, now); err != nil {
		panicLog.Error("leafen apps: the server's clock was put back, and what the apps did ahead of it couldn't be let go of yet: nothing runs at its set time until it is",
			"service", Name, "was", stamp(was), "now", stamp(now), "error", err)
		return time.Time{}, false
	}
	panicLog.Warn("leafen apps: the server's clock was put back, and what the apps do at set times goes by it from here", "service", Name, "was", stamp(was), "now", stamp(now))
	service.looked.back.Over()
	service.tellClockBack(ctx, now)
	return looked, true
}

// letGoOfAhead lets go of the runs of set times after a minute, made by a clock
// that was ahead, and has the notices and mails that wait under such a time go now.
func (service *Service) letGoOfAhead(ctx context.Context, after, now time.Time) error {
	tx, err := service.records().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	at := now.UnixMilli()
	_, runs := tx.ExecContext(ctx, `DELETE FROM schedule_runs WHERE due_at > ?`, stamp(after))
	_, pushes := tx.ExecContext(ctx, `UPDATE `+pushOutbox+` SET created_at = min(created_at, ?1), updated_at = min(updated_at, ?1), next_attempt_at = min(next_attempt_at, ?1)
		WHERE status = 'pending' AND created_at > ?1`, at)
	_, mails := tx.ExecContext(ctx, `UPDATE `+mailOutbox+` SET created_at = min(created_at, ?1), updated_at = min(updated_at, ?1), due_at = min(due_at, ?1),
		next_attempt_at = min(next_attempt_at, ?1), lease_until = min(lease_until, ?1) WHERE status IN ('pending', 'claimed') AND created_at > ?1`, at)
	if err := errors.Join(runs, pushes, mails); err != nil {
		return err
	}
	return tx.Commit()
}

// tellClockBack tells the administrators, once, where an app does something at
// set times: what ran early may run once more.
func (service *Service) tellClockBack(ctx context.Context, now time.Time) {
	scheduled := slices.ContainsFunc(service.installedApps(), func(app *installed) bool {
		return app.runs() && !service.leaves(app) && len(app.manifest.Schedules) > 0
	})
	if !scheduled || service.checks.TellAdministrators == nil {
		return
	}
	if err := service.checks.TellAdministrators(ctx, account.AppNotice{Kind: account.AppsClockBack, Key: stamp(now), Target: adminPage("")}); err != nil {
		panicLog.Warn("leafen apps: the administrators weren't told that the server's clock was put back", "service", Name, "error", err)
	}
}
