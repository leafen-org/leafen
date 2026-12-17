package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// While Notion has asked a move's connection to wait — its request limit or
// its being overloaded, for the time it named (notionProviderAskedToWaitUntil)
// — the run's next request waits until then. Its import window says so, with
// when the move goes on, and its time left counts the wait: counted down
// through it as if the move went on, a wait of a few minutes took "about a
// minute left" to "almost done" with nothing said of it, and the time left
// went back up once the move went on.

// waitingUntil is when Notion lets the connection ask again; the zero time
// when it doesn't hold it.
func (owner *notionProviderAdmissionOwner) waitingUntil(connectionID string) time.Time {
	if owner == nil || connectionID == "" {
		return time.Time{}
	}
	owner.mu.Lock()
	lane := owner.lanes[connectionID]
	owner.mu.Unlock()
	if lane == nil {
		return time.Time{}
	}
	lane.mu.Lock()
	defer lane.mu.Unlock()
	if !lane.retryAfter.After(owner.clock.now()) {
		return time.Time{}
	}
	return lane.retryAfter
}

// notionImportWaitingUntil is when Notion lets an import's connection ask
// again, as this server's job runner, which makes the import's requests,
// keeps it; the zero time when Notion doesn't hold it.
func notionImportWaitingUntil(app core.App, connectionID string) time.Time {
	runner, ok := app.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner)
	if !ok || runner == nil {
		return time.Time{}
	}
	return runner.notionProviderAdmission.waitingUntil(connectionID)
}

// notionMigrationWaitedEstimate is a run's estimate as its time left counts
// while Notion holds its connection until `until`: its end where the run's
// next look puts it once the wait is over — past the time it stood without a
// look, as for the time Leafen was off, when that is as long
// (keepNotionMigrationEstimate) — and never before the wait ends. So the time
// left goes down through the wait to what the run says as it goes on.
func notionMigrationWaitedEstimate(estimate notionMigrationEstimate, until time.Time) notionMigrationEstimate {
	if until.IsZero() {
		return estimate
	}
	end, _ := notionMigrationShownEnd(estimate)
	waited := max(end+notionRunOffTime(estimate.FollowedAt, until), until.UnixMilli())
	if waited > end {
		estimate.PaceEndsAt = waited
	}
	return estimate
}
