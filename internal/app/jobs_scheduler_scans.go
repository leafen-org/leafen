package app

import (
	"context"
	"time"

	"leafen.org/leafen/internal/clockback"
)

// durableJobScans are the looks the runner takes before each dispatch, with
// their pacing: the automation schedules, sub-item and dependency pairs,
// the bodies waiting for their sub-pages' blocks, the databases an older
// archive brought with no block, the databases whose pages are to be as
// verified as their cells say, the history's packing, the sync journals'
// trimming and the Admin API's reports past their time. They share the
// loop's wake-ups.
type durableJobScans struct {
	nextScheduleScanAt time.Time
	// scheduleClock finds the clock put back, for what waits by it (clock_back.go).
	scheduleClock   clockback.Watch
	schedulePending bool
	subitemPairs    databaseSubitemPairScan
	childPageBlocks childPageBlockBackfillScan
	databaseBlocks  databaseBlockBackfillScan
	verifications   verificationFollowScan
	historyPacking  pageHistoryPackingScan
	graphJournals   graphJournalScan
	adminReports    notionAdminAnalyticsReportScan
	// rests are the looks a defect stopped, each resting until its time.
	rests map[string]time.Time
}

func (r *durableJobRunner) newDurableJobScans() *durableJobScans {
	return &durableJobScans{
		subitemPairs:    databaseSubitemPairScan{pending: r.ygo != nil},
		childPageBlocks: childPageBlockBackfillScan{pending: true},
		databaseBlocks:  databaseBlockBackfillScan{failed: map[string]struct{}{}},
		verifications:   verificationFollowScan{pending: true},
		historyPacking:  pageHistoryPackingScan{pending: true},
	}
}

// runScans takes the looks that are due. again says the schedules have more
// to admit at once though none was admitted; ok is false once ctx ends: a
// stopping server takes no further look, and the look under way, whose
// reads take ctx, ends with it. While the server holds its work
// (server_work_held.go) it first waits, and so does each round of the
// runner, its jobs, schedules and automations' deliveries alike.
func (r *durableJobRunner) runScans(ctx context.Context, now time.Time, localActive int, scans *durableJobScans) (again, ok bool) {
	if serverWorkHeld(r.app) {
		if !waitWhileServerWorkHeld(ctx, r.app) {
			return false, false
		}
		now = r.clock.now()
	}
	scheduleResult := databaseAutomationScheduleAdmissionResult{}
	var scheduleErr error
	scheduleScanned := shouldScanDatabaseAutomationSchedules(now, scans.nextScheduleScanAt, scans.schedulePending, localActive)
	if scheduleScanned {
		// A defect in the admission is its error, and next minute's scan
		// tries again (panic_guard.go).
		scheduleErr = guardedError(r.app, "database automation schedules", func() (err error) {
			if from, goes := scans.scheduleClock.Look(now, serverProgramMadeAt()); goes {
				if err = goOnByClockPutBack(r.app, from, now); err != nil {
					scans.scheduleClock = clockback.Watch{}
					return err
				}
			}
			scheduleResult, err = admitDueDatabaseAutomationSchedules(r.app, r.clock.now())
			if err == nil {
				// Repeating database templates share the schedules' scan.
				repeats, repeatErr := admitDueDatabaseTemplateRepeats(r.app, r.clock.now())
				scheduleResult.Admitted += repeats.Admitted
				scheduleResult.HasMore = scheduleResult.HasMore || repeats.HasMore
				err = repeatErr
			}
			return err
		})
		scans.nextScheduleScanAt = now.Truncate(time.Minute).Add(time.Minute)
		scans.schedulePending = scheduleErr == nil && scheduleResult.HasMore
		if scheduleErr != nil {
			if ctx.Err() != nil {
				return false, false
			}
			// A store only busy leaves the runs due as they were, nothing of
			// the scan kept, for the next minute's scan: a wait, said as one.
			if !logRunnerTurnWait(r.app, "database-automation.schedule", scheduleErr) {
				logDurableJobDiagnostic(
					r.app, errorCodeJobRunnerFailed, newDiagnosticReference(), "",
					"database-automation.schedule", "admit", scheduleErr,
				)
			}
		}
	}
	for _, look := range []struct {
		what string
		take func()
	}{
		{"sub-item pairs look", func() { r.scanDatabaseSubitemPairs(ctx, now, &scans.subitemPairs) }},
		{"child page blocks look", func() { r.scanChildPageBlockBackfill(ctx, now, &scans.childPageBlocks) }},
		{"database blocks look", func() { r.scanDatabaseBlockBackfill(ctx, &scans.databaseBlocks) }},
		{"verifications look", func() { r.scanVerificationFollow(ctx, now, &scans.verifications) }},
		{"history packing look", func() { r.scanPageHistoryPacking(ctx, now, &scans.historyPacking) }},
		{"graph journals look", func() { r.scanGraphJournals(ctx, now, &scans.graphJournals) }},
		{"analytics reports look", func() { r.scanNotionAdminAnalyticsReports(now, &scans.adminReports) }},
	} {
		if ctx.Err() != nil {
			return false, false
		}
		// A look a defect stopped is logged and rests a while; the other
		// looks and the jobs go on (panic_guard.go).
		if now.Before(scans.rests[look.what]) {
			continue
		}
		if guardedError(r.app, look.what, func() error { look.take(); return nil }) != nil {
			if scans.rests == nil {
				scans.rests = map[string]time.Time{}
			}
			scans.rests[look.what] = now.Add(runnerDefectRest)
		}
	}
	again = scheduleScanned && scheduleErr == nil && scans.schedulePending && scheduleResult.Admitted == 0
	return again, ctx.Err() == nil
}
