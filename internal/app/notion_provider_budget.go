package app

import (
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How fast a connection's lane asks Notion. Notion's request limits give a
// connection a budget of requests for each minute, spent at any pace within
// it: 600 on its Business and Enterprise plans, 180 on the others. Past it,
// Notion answers 429 with the limit it met and how long until the minute
// ends. Nothing a connection reads says which plan its workspace is on, so a
// lane asks at the larger budget's pace, a little under it, until Notion says
// the connection or its workspace went past its limit; from then on the
// connection asks at the smaller budget's pace, three requests a second, for
// a day. The wait Notion names is kept as before (noteRetryAfter): asking
// faster costs that minute nothing, as the smaller budget is spent in it all
// the same. At three a second always, a move on a Business workspace asked
// its 12,700 pages and blocks for their comments for about 75 minutes, a
// third of what its budget allowed (2026-12-22).

const (
	// A connection's requests a minute on Notion's larger plans, and the
	// tenths of it a lane spends, so a minute Notion counts from another
	// moment than the lane does still stays within it.
	notionProviderLargeBudget       = 600
	notionProviderLargeBudgetTenths = 9
	// How long a connection found on the smaller budget keeps its pace.
	notionProviderSmallBudgetKept = 24 * time.Hour
)

// The reasons a 429 gives for a connection, or its workspace, past its budget
// of the minute; one that names none is taken as the connection's.
const (
	notionProviderConnectionLimit = "public_api_request_rate_limit"
	notionProviderWorkspaceLimit  = "public_api_space_request_rate_limit"
)

// laneInterval is the time between two of a connection's requests: at the
// smaller budget's pace once Notion said it went past its limit, within the
// day; at the larger's until then.
func (owner *notionProviderAdmissionOwner) laneInterval(connectionID string) time.Duration {
	owner.mu.Lock()
	since, small := owner.smallBudgets[connectionID]
	owner.mu.Unlock()
	if small && owner.clock.now().Sub(since) < notionProviderSmallBudgetKept {
		return time.Second / notionProviderRequestsPerSecond
	}
	return time.Minute / (notionProviderLargeBudget * notionProviderLargeBudgetTenths / 10)
}

// noteBudgetLimit keeps, from a 429 Notion answered the connection with,
// that its budget is the smaller one: the limit it names is the connection's
// or its workspace's. A limit of one endpoint of Notion's own (a data
// source's queries) says nothing of the plan; its wait is kept all the same.
func (owner *notionProviderAdmissionOwner) noteBudgetLimit(connectionID string, status int, answer []byte) {
	if owner == nil || connectionID == "" || status != http.StatusTooManyRequests {
		return
	}
	switch notionProviderAnswerDataOf(answer).RateLimitReason {
	case "", notionProviderConnectionLimit, notionProviderWorkspaceLimit:
	default:
		return
	}
	now := owner.clock.now()
	owner.mu.Lock()
	defer owner.mu.Unlock()
	for id, since := range owner.smallBudgets {
		if now.Sub(since) >= notionProviderSmallBudgetKept {
			delete(owner.smallBudgets, id)
		}
	}
	owner.smallBudgets[connectionID] = now
}

// notionConnectionAskPace is the requests a second a connection's lane asks
// at as this server knows it — the larger budget's pace until Notion said
// the connection went past its limit — for a move's estimate to reckon its
// comments' shorter end by: a connection on the larger budget asks them
// three times as fast, and one on the smaller learns it as its comments
// begin, its time left then going by its own pace.
func notionConnectionAskPace(app core.App, connectionID string) float64 {
	runner, ok := app.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner)
	if !ok || runner == nil || runner.notionProviderAdmission == nil {
		return notionProviderRequestsPerSecond
	}
	return float64(time.Second) / float64(runner.notionProviderAdmission.laneInterval(connectionID))
}
