package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who may ask Notion and when: each connection's lane, which every reader of
// the connection shares, at the connection's budget's pace
// (notion_provider_budget.go), and an import's turn put off when Notion asks
// to wait.

// The pace of a connection on Notion's smaller budget, 180 requests a minute.
const notionProviderRequestsPerSecond = 3

const (
	notionProviderMaximumConcurrentRequests = 3
	notionProviderAdmissionRetention        = 5 * time.Minute
	notionProviderOutageWait                = 30 * time.Second
)

type notionProviderAdmissionOwner struct {
	clock durableJobClock
	mu    sync.Mutex
	lanes map[string]*notionProviderAdmissionLane
	// The connections Notion said went past their budget, and when
	// (notion_provider_budget.go).
	smallBudgets map[string]time.Time
	// The top-level scope reads going on, which another of the same joins.
	scopeWalks notionScopeWalks
}

type notionProviderAdmissionLane struct {
	mu         sync.Mutex
	concurrent chan struct{}
	schedule   chan struct{}
	next       time.Time
	retryAfter time.Time
	// When Notion last asked the connection to wait (askedToWaitSince), and
	// what closes when it next does (enter).
	limitedAt  time.Time
	asked      chan struct{}
	references int
	lastUsed   time.Time
}

type notionProviderRateLimitError struct {
	retryAt time.Time
}

func (err *notionProviderRateLimitError) Error() string {
	return errorCodeNotionImportProviderFailed
}

func newNotionProviderAdmissionOwner(clock durableJobClock) *notionProviderAdmissionOwner {
	return &notionProviderAdmissionOwner{
		clock: clock, lanes: map[string]*notionProviderAdmissionLane{}, smallBudgets: map[string]time.Time{},
	}
}

// enter takes a place in one of the lane's slots. A request leaves the queue
// at once, with the wait, when the one Notion asks for outlasts it — asked for
// while it stands there too, as those before it may hold their places through
// the whole wait.
func (lane *notionProviderAdmissionLane) enter(
	ctx context.Context, slot chan struct{}, outlasted func(until time.Time) bool,
) error {
	for {
		lane.mu.Lock()
		until, asked := lane.retryAfter, lane.asked
		lane.mu.Unlock()
		if outlasted(until) {
			return &notionProviderRateLimitError{retryAt: until}
		}
		select {
		case slot <- struct{}{}:
			return nil
		case <-asked:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// acquire waits for the connection's next turn to ask Notion, or gives up
// with the wait Notion asked for when outlasted says the request can't wait
// that long (notionProviderClient.outlasted).
func (owner *notionProviderAdmissionOwner) acquire(
	ctx context.Context,
	connectionID string,
	outlasted func(until time.Time) bool,
) (*notionProviderAdmissionLane, func(), error) {
	lane := owner.retainLane(connectionID)
	if err := lane.enter(ctx, lane.concurrent, outlasted); err != nil {
		owner.releaseReference(lane)
		return nil, nil, err
	}
	if err := lane.enter(ctx, lane.schedule, outlasted); err != nil {
		<-lane.concurrent
		owner.releaseReference(lane)
		return nil, nil, err
	}
	releaseSchedule := func() { <-lane.schedule }
	for {
		interval := owner.laneInterval(connectionID)
		now := owner.clock.now()
		lane.mu.Lock()
		admitAt := now
		if lane.next.After(admitAt) {
			admitAt = lane.next
		}
		if lane.retryAfter.After(admitAt) {
			admitAt = lane.retryAfter
		}
		held := lane.retryAfter
		lane.mu.Unlock()
		if outlasted(held) {
			releaseSchedule()
			<-lane.concurrent
			owner.releaseReference(lane)
			return nil, nil, &notionProviderRateLimitError{retryAt: held}
		}

		if wait := admitAt.Sub(owner.clock.now()); wait > 0 {
			timer := owner.clock.newTimer(wait)
			select {
			case <-ctx.Done():
				timer.stop()
				releaseSchedule()
				<-lane.concurrent
				owner.releaseReference(lane)
				return nil, nil, ctx.Err()
			case <-timer.channelValue():
			}
			timer.stop()
		}

		lane.mu.Lock()
		if err := ctx.Err(); err != nil {
			lane.mu.Unlock()
			releaseSchedule()
			<-lane.concurrent
			owner.releaseReference(lane)
			return nil, nil, err
		}
		now = owner.clock.now()
		if lane.next.After(now) || lane.retryAfter.After(now) {
			lane.mu.Unlock()
			continue
		}
		lane.next = now.Add(interval)
		lane.mu.Unlock()
		releaseSchedule()
		return lane, func() {
			<-lane.concurrent
			owner.releaseReference(lane)
		}, nil
	}
}

func (owner *notionProviderAdmissionOwner) retainLane(connectionID string) *notionProviderAdmissionLane {
	now := owner.clock.now()
	owner.mu.Lock()
	defer owner.mu.Unlock()
	for key, lane := range owner.lanes {
		lane.mu.Lock()
		expired := lane.references == 0 && !lane.next.After(now) && !lane.retryAfter.After(now) &&
			now.Sub(lane.lastUsed) >= notionProviderAdmissionRetention
		lane.mu.Unlock()
		if expired {
			delete(owner.lanes, key)
		}
	}
	lane := owner.lanes[connectionID]
	if lane == nil {
		lane = &notionProviderAdmissionLane{
			concurrent: make(chan struct{}, notionProviderMaximumConcurrentRequests),
			schedule:   make(chan struct{}, 1),
			asked:      make(chan struct{}),
			lastUsed:   now,
		}
		owner.lanes[connectionID] = lane
	}
	lane.mu.Lock()
	lane.references++
	lane.lastUsed = now
	lane.mu.Unlock()
	return lane
}

func (owner *notionProviderAdmissionOwner) releaseReference(lane *notionProviderAdmissionLane) {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	lane.mu.Lock()
	lane.references--
	lane.lastUsed = owner.clock.now()
	lane.mu.Unlock()
}

func (owner *notionProviderAdmissionOwner) noteRetryAfter(
	lane *notionProviderAdmissionLane,
	retryAt time.Time,
) {
	lane.mu.Lock()
	defer lane.mu.Unlock()
	lane.limitedAt = owner.clock.now()
	if !retryAt.After(lane.retryAfter) {
		return
	}
	lane.retryAfter = retryAt
	if retryAt.After(lane.next) {
		lane.next = retryAt
	}
	close(lane.asked)
	lane.asked = make(chan struct{})
}

func (r *durableJobRunner) scheduleNotionProviderRateLimit(
	jobID, reference string,
	cause error,
) (bool, error) {
	// Notion asking to wait names when and costs the job nothing, however
	// often it asks, and fails nothing: the job keeps no error while it waits,
	// its progress saying until when (notion_import_wait.go). Another failure
	// that may pass is tried again a little later, within the job's attempts.
	retryAt := r.clock.now().Add(notionProviderOutageWait)
	spent, code := 1, errorCodeNotionImportProviderFailed
	var rateLimit *notionProviderRateLimitError
	if errors.As(cause, &rateLimit) {
		retryAt, spent, code, reference = rateLimit.retryAt, 0, "", ""
	} else if !notionProviderMayPass(cause) {
		return false, nil
	}
	handled := false
	err := r.app.RunInTransaction(func(txApp core.App) error {
		job, err := loadStoredJob(txApp, jobID, "")
		if err != nil || job.Kind != notionImportJobKind || job.Status != durableJobStatusQueued {
			return err
		}
		if spent > 0 && job.MaxAttempts > 0 && job.Attempt+1 >= job.MaxAttempts {
			return nil
		}
		handled = true
		now := r.clock.now().UnixMilli()
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}}
			SET [[error_code]] = {:errorCode}, [[diagnostic_reference]] = {:reference},
				[[attempt]] = [[attempt]] + {:spent}, [[not_before]] = {:notBefore}, [[updated]] = {:updated}
			WHERE [[id]] = {:id} AND [[kind]] = {:kind} AND [[status]] = 'queued'
		`).Bind(dbx.Params{
			"id": job.ID, "kind": notionImportJobKind, "errorCode": code, "reference": reference,
			"spent": spent, "notBefore": max(retryAt.UnixMilli(), now), "updated": now,
		}).Execute()
		return err
	})
	return handled, err
}

// settleNotionImportTurn forgets the failures before a turn that went
// through: a job's attempts are for failures in a row, not for the whole of a
// run of hours.
func (r *durableJobRunner) settleNotionImportTurn(jobID string) error {
	_, err := r.app.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[attempt]] = 0, [[error_code]] = '', [[diagnostic_reference]] = ''
		WHERE [[id]] = {:id} AND [[kind]] = {:kind} AND [[status]] = 'queued' AND ([[attempt]] > 0 OR [[error_code]] != '')
	`).Bind(dbx.Params{"id": jobID, "kind": notionImportJobKind}).Execute()
	return err
}
