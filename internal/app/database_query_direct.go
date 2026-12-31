package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A query in the source's own order whose conditions SQL decides alone — a
// view without sorts or search, unfiltered or filtered by options, people,
// rows or a checked checkbox (database_query_prefilter.go) — is answered at
// once from the source's rows, in a read snapshot, each page after the last
// row of the one before (2026-10-14 load measurement: every query built a
// job of its own, a hundred rows a call, and built it again after any change
// to the database — on 100,000 rows a first page took 1,001 calls and 20 s,
// for each person and after every write). A sorted query, one with a search
// or conditions only its rows' values decide, and one that only counts are
// evaluated whole in the snapshot when their source has no formulas or
// rollups (database_query_evaluated.go). One that has is worked out whole
// there when its rows are a turn's at most (database_query_worked_out.go),
// and builds its job otherwise; so does a query in order reaching a row
// whose formulas or rollups read more related rows than are read at once,
// going on after the last row it gave.

const databaseQueryDirectPhase = "direct"

// errDatabaseQueryNeedsJob: the query can't be answered directly.
var errDatabaseQueryNeedsJob = errors.New("database query needs its job")

type databaseQueryTurnMode int

const (
	// databaseQueryJobTurn advances the query's job; a direct query's
	// cursor goes on in one.
	databaseQueryJobTurn databaseQueryTurnMode = iota
	// databaseQueryDirectTurn answers directly, writing nothing, or gives
	// errDatabaseQueryNeedsJob.
	databaseQueryDirectTurn
	// databaseQueryEitherTurn answers directly when it can and advances the
	// job otherwise.
	databaseQueryEitherTurn
)

// databaseQueryJobTurnBudget is how long one request goes on with a query's
// job while it is pending. A row with computed values takes a few steps; one
// step a request made a 236-row source 670 requests through the write lane,
// and with others writing it waited its turn each time (2026-11-05: alone
// 3.5-5.9s to 2.6s, four at once 17-21s to 8-12s, on a copy of an import).
const databaseQueryJobTurnBudget = 40 * time.Millisecond

// advanceDatabaseQueryTurn answers a query directly in a read snapshot when
// it can, and otherwise advances its job in a transaction.
func advanceDatabaseQueryTurn(
	app core.App,
	principalID string,
	pageID string,
	canonical databaseQueryRequest,
	rawCursor string,
	queryHash string,
) (databaseQueryTurn, error) {
	return advanceDatabaseQueryTurnAs(context.Background(), app, principalID, pageID, canonical, rawCursor, queryHash, databaseQueryMentions{})
}

// advanceDatabaseQueryTurnContext is advanceDatabaseQueryTurn for the app's
// view of a database, its snapshot waiting for a connection no longer than
// the request: its cells' mentions read as the person's screen reads them
// (database_query_reader_mentions.go).
func advanceDatabaseQueryTurnContext(
	ctx context.Context,
	app core.App,
	principalID string,
	pageID string,
	canonical databaseQueryRequest,
	rawCursor string,
	queryHash string,
) (databaseQueryTurn, error) {
	reading := screenQueryMentions
	reading.request = ctx
	// Its search reads dates in its reader's language, kept apart in the hash:
	// another language's rows are not kept for it.
	// dropped read: keeps a read apart by language only; unread, it is kept without one
	if language, err := serverTextLanguageIn(ctx, app, principalID); err == nil {
		reading.key += ":" + language
	}
	return advanceDatabaseQueryTurnAs(ctx, app, principalID, pageID, canonical, rawCursor, queryHash, reading)
}

// advanceDatabaseQueryTurnAs is advanceDatabaseQueryTurn for a request,
// whose cells' mentions are read by the reading given: a person's screen,
// a connection's or an agent's (database_query_reader_mentions.go).
func advanceDatabaseQueryTurnAs(
	ctx context.Context,
	app core.App,
	principalID string,
	pageID string,
	canonical databaseQueryRequest,
	rawCursor string,
	queryHash string,
	mentions databaseQueryMentions,
) (databaseQueryTurn, error) {
	turn := databaseQueryTurn{}
	err := runReadSnapshot(ctx, app, func(readApp core.App) error {
		var err error
		turn, err = advanceDatabaseQueryTurnWith(
			readApp, principalID, pageID, canonical, rawCursor, queryHash, databaseQueryDirectTurn, mentions,
		)
		return err
	})
	if !errors.Is(err, errDatabaseQueryNeedsJob) {
		return turn, err
	}
	return advanceDatabaseQueryJobRequest(ctx, app, principalID, pageID, canonical, rawCursor, queryHash, mentions)
}

// advanceDatabaseQueryJobTurns advances a pending query's job in the
// caller's transaction for up to the turn budget, every step reading the
// context the first one loaded: the steps write no property, person or order
// it holds (2026-11-06: a 236-row source's 673 steps loaded it each time; kept,
// its first answer took 2.0-3.3s against 2.9-4.1s, the same rows, on copies of
// an import). The API's and the MCP tool's queries take their turns here.
// The steps keep their access decisions as a read scope does (access_memo.go):
// they write the job's own progress alone, nothing a decision reads, and the
// transaction holds the database's one writer meanwhile (2026-11-12: some ten
// steps a request each read a database's access, its workspace's fences and
// the records the checks read again, 7,000 of the 31,000 statements a query
// of 97 rows ran).
func advanceDatabaseQueryJobTurns(
	transaction core.App,
	principalID string,
	pageID string,
	canonical databaseQueryRequest,
	rawCursor string,
	queryHash string,
	mentions databaseQueryMentions,
	offLane *databaseQueryOffLane,
) (databaseQueryTurn, error) {
	started := time.Now()
	txApp := withAccessMemo(transaction)
	contexts := &databaseQueryContextMemo{offLane: offLane, until: started.Add(databaseQueryJobTurnBudget)}
	cursor := rawCursor
	for {
		turn, err := advanceDatabaseQueryTurnMemo(
			txApp, principalID, pageID, canonical, cursor, queryHash, databaseQueryJobTurn, contexts, mentions,
		)
		if err != nil || turn.Response.State != databaseQueryStatePending || turn.Response.NextCursor == nil ||
			offLane.isAsked() || time.Since(started) >= databaseQueryJobTurnBudget {
			return turn, err
		}
		cursor = *turn.Response.NextCursor
	}
}

// databaseQueryContextMemo keeps a query's context for the steps of one
// turn; a nil memo loads it for each. It keeps too what the steps' checks
// read that the request's transaction cannot change meanwhile, as its steps
// write the job's own progress alone (advanceDatabaseQueryJobTurns): the
// query's scope, the job's revision, and expired jobs swept once
// (2026-11-12: some ten steps a request each read them again, 6,000 of the
// 12,000 statements a query of 97 rows ran).
type databaseQueryContextMemo struct {
	key      string
	context  databaseQueryContext
	scopeKey string
	scope    databaseQueryScope
	jobID    string
	revision int
	swept    bool
	offLane  *databaseQueryOffLane
	// until is when the turn's steps stop working rows out.
	until time.Time
}

func (memo *databaseQueryContextMemo) loadScope(
	app core.App,
	principalID, pageID string,
	canonical databaseQueryRequest,
	queryHash string,
	mentions databaseQueryMentions,
) (databaseQueryScope, error) {
	if memo == nil {
		return loadDatabaseQueryScope(app, principalID, pageID, canonical, queryHash, mentions.inWeekOf(app, principalID))
	}
	key := strings.Join([]string{principalID, pageID, canonical.DataSourceID, queryHash, mentions.key}, "\x00")
	if memo.scopeKey != key {
		scope, err := loadDatabaseQueryScope(app, principalID, pageID, canonical, queryHash, mentions.inWeekOf(app, principalID))
		if err != nil {
			return databaseQueryScope{}, err
		}
		memo.scopeKey, memo.scope = key, scope
	}
	return memo.scope, nil
}

func (memo *databaseQueryContextMemo) jobRevision(app core.App, job storedDatabaseQueryJob) (int, error) {
	if memo == nil {
		return databaseQueryJobRevision(app, job)
	}
	if memo.jobID != job.ID {
		revision, err := databaseQueryJobRevision(app, job)
		if err != nil {
			return 0, err
		}
		memo.jobID, memo.revision = job.ID, revision
	}
	return memo.revision, nil
}

func (memo *databaseQueryContextMemo) sweepExpired(app core.App) error {
	if memo != nil && memo.swept {
		return nil
	}
	if err := deleteExpiredDatabaseQueryJobs(app); err != nil {
		return err
	}
	if memo != nil {
		memo.swept = true
	}
	return nil
}

func (memo *databaseQueryContextMemo) load(app core.App, job storedDatabaseQueryJob) (databaseQueryContext, error) {
	if memo == nil {
		return loadDatabaseQueryContext(app, job)
	}
	// What the context is read for (loadDatabaseQueryContext).
	key := strings.Join([]string{job.ContentOwnerID, job.PageID, job.DataSourceID, job.ViewID, job.PrincipalID, job.mentions.key}, "\x00")
	if memo.key != key {
		context, err := loadDatabaseQueryContext(app, job)
		if err != nil {
			return databaseQueryContext{}, err
		}
		// The related values its steps work out are kept for the steps after
		// them in this request (database_query_target_window.go).
		context.TargetValues, context.OffLane = newDatabaseQueryTargetValues(), memo.offLane
		context.Stop = databaseQueryStop{at: memo.until, least: databaseQueryTurnRows(context), bytes: databaseQueryTurnComputedBytes}
		memo.key, memo.context = key, context
	}
	return memo.context, nil
}

// advanceDatabaseQueryTurnTransaction advances the query's job, as the
// automations that act on a frozen selection need.
func advanceDatabaseQueryTurnTransaction(
	app core.App,
	principalID string,
	pageID string,
	canonical databaseQueryRequest,
	rawCursor string,
	queryHash string,
) (databaseQueryTurn, error) {
	return advanceDatabaseQueryTurnWith(app, principalID, pageID, canonical, rawCursor, queryHash, databaseQueryJobTurn, databaseQueryMentions{})
}

func advanceDatabaseQueryTurnWith(
	app core.App,
	principalID string,
	pageID string,
	canonical databaseQueryRequest,
	rawCursor string,
	queryHash string,
	mode databaseQueryTurnMode,
	mentions databaseQueryMentions,
) (databaseQueryTurn, error) {
	return advanceDatabaseQueryTurnMemo(app, principalID, pageID, canonical, rawCursor, queryHash, mode, nil, mentions)
}

func advanceDatabaseQueryTurnMemo(
	app core.App,
	principalID string,
	pageID string,
	canonical databaseQueryRequest,
	rawCursor string,
	queryHash string,
	mode databaseQueryTurnMode,
	contexts *databaseQueryContextMemo,
	mentions databaseQueryMentions,
) (databaseQueryTurn, error) {
	scope, err := contexts.loadScope(app, principalID, pageID, canonical, queryHash, mentions)
	if err != nil {
		return databaseQueryTurn{}, err
	}
	cursor := databaseQueryCursorState{}
	if rawCursor != "" {
		cursor, err = decodeDatabaseQueryCursor(rawCursor)
		if err != nil || cursor.PrincipalID != principalID || cursor.PageID != pageID || cursor.QueryHash != scope.queryHash {
			return databaseQueryTurn{}, errors.New(errorCodeDatabaseQueryCursorInvalid)
		}
	}
	if mode != databaseQueryJobTurn && (rawCursor == "" || cursor.JobID == "") {
		turn, answered, err := answerDatabaseQueryDirectly(app, scope, principalID, pageID, canonical, cursor)
		if err == nil && answered {
			// What the source's property access rules keep from this reader.
			err = redactDatabaseQueryRows(app, principalID, turn.Response.DataSourceID, turn.Response.Rows)
		}
		if err != nil || answered {
			return turn, err
		}
	}
	if mode == databaseQueryDirectTurn {
		return databaseQueryTurn{}, errDatabaseQueryNeedsJob
	}
	return advanceDatabaseQueryJobTurn(app, scope, principalID, pageID, canonical, rawCursor, cursor, contexts)
}

// answerDatabaseQueryDirectly answers a page of a query in the source's
// order, after the row a direct cursor names; false when the query takes
// its job.
func answerDatabaseQueryDirectly(
	app core.App,
	scope databaseQueryScope,
	principalID, pageID string,
	input databaseQueryRequest,
	cursor databaseQueryCursorState,
) (databaseQueryTurn, bool, error) {
	job := storedDatabaseQueryJob{
		PrincipalID: principalID, ContentOwnerID: scope.authorization.Workspace.OwnerID,
		WorkspaceID: scope.authorization.Workspace.WorkspaceID, PageID: pageID,
		DataSourceID: input.DataSourceID, QueryHash: scope.queryHash, State: databaseQueryStateReady,
	}
	job.readAs(scope)
	if input.ViewID != nil {
		job.ViewID = *input.ViewID
	}
	queryContext, err := loadDatabaseQueryContext(app, job)
	if err != nil {
		return databaseQueryTurn{}, false, err
	}
	if err := queryContext.People.showEmailsTo(app, principalID, job.WorkspaceID); err != nil {
		return databaseQueryTurn{}, false, err
	}
	plan, err := compileDatabaseQueryPlan(input, queryContext)
	if err != nil {
		return databaseQueryTurn{}, false, err
	}
	// What it goes by is what it was at the page before, or it is refused.
	if queryContext, err = cursor.goingOn(queryContext, plan); err != nil {
		return databaseQueryTurn{}, false, err
	}
	prefilter := planDatabaseQueryPrefilter(plan, queryContext, principalID, pageID)
	inOrder := len(plan.Sorts) == 0 && prefilter.exact && !input.CountOnly
	switch {
	case inOrder && cursor.Phase != databaseQueryEvaluatedPhase:
	case !inOrder && cursor.Phase == "" && databaseQueryComputes(queryContext):
		return answerDatabaseQueryWorkedOut(app, scope, job, input, queryContext, plan, prefilter)
	case !inOrder && cursor.Phase != databaseQueryDirectPhase && !databaseQueryComputes(queryContext):
		// database_query_evaluated.go
		return answerDatabaseQueryEvaluated(app, scope, job, input, queryContext, plan, prefilter, cursor)
	default:
		return databaseQueryTurn{}, false, nil
	}

	// The view's own order (database_query_linked.go), after the last row the
	// page before gave (database_query_natural_place.go).
	order := queryContext.NaturalOrder
	after, ok := databaseNaturalOrderPlaceKept(cursor)
	if !ok {
		return databaseQueryTurn{}, false, errors.New(errorCodeDatabaseQueryCursorInvalid)
	}
	if order.Mode == databaseNaturalOrderPosition {
		job.SourcePosition, job.SourceID = after.position, after.id
	}
	from, params, err := databaseQuerySourceScope(app, job, input)
	if err != nil {
		return databaseQueryTurn{}, false, err
	}
	for key, value := range prefilter.params {
		params[key] = value
	}
	matching := ""
	if len(prefilter.clauses) > 0 {
		matching = " AND " + strings.Join(prefilter.clauses, " AND ")
	}
	limit := scope.mentions.pageRows(input)
	rows, err := loadDatabaseQueryDirectRows(app, from+matching, params, order, after, limit+1)
	if err != nil {
		return databaseQueryTurn{}, false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	page, last := []databaseQueryRow{}, storedDatabaseQueryRow{}
	if scope.mentions.idsAtOnce > 0 {
		page = databaseQueryIDsAlone(databaseQueryRowIDs(rows))
		if len(rows) > 0 {
			last = rows[len(rows)-1]
		}
	} else {
		var answered bool
		if page, last, hasMore, answered, err = databaseQueryDirectPage(app, job, rows, hasMore, queryContext, plan); err != nil || !answered {
			return databaseQueryTurn{}, false, err
		}
	}
	found := len(page)

	// The rows are counted as the pages give them, the cursor carrying the
	// count: the last page says how many the query kept. Counting them all
	// at the first would read every row the person may see (2026-10-14:
	// 0.45 s for a member's 10,000 of 100,000 rows).
	found += cursor.Progress
	response := databaseQueryResponse{
		PageID: pageID, DataSourceID: job.DataSourceID, State: databaseQueryStateReady,
		Rows: page, HasMore: hasMore, Scanned: found,
	}
	if hasMore {
		next, err := encodeDatabaseQueryCursor(order.placeOf(last).keptIn(
			databaseQueryPageCursor(scope, job, queryContext, plan, databaseQueryDirectPhase, found),
		))
		if err != nil {
			return databaseQueryTurn{}, false, err
		}
		response.NextCursor = &next
	} else {
		response.Total = &found
	}
	return databaseQueryTurn{
		Response: response, Status: http.StatusOK, Authorization: scope.authorization, Job: job,
	}, true, nil
}

// databaseQueryDirectPage is the page a run of rows in the source's order
// makes, its values worked out, the last row it walked and whether more
// follow; not answered when its first row reads more related rows than are
// read at once.
func databaseQueryDirectPage(
	app core.App, job storedDatabaseQueryJob, rows []storedDatabaseQueryRow, hasMore bool,
	queryContext databaseQueryContext, plan databaseQueryPlan,
) (page []databaseQueryRow, last storedDatabaseQueryRow, more, answered bool, err error) {
	for index := range rows {
		rows[index].Values = map[string]graphRowValue{}
		rows[index].Computed = map[string]databaseComputedValue{}
	}
	walked, evaluated, err := workOutDatabaseQueryDirectRows(app, job, rows, queryContext, plan)
	if err != nil || len(walked) == 0 && len(rows) > 0 {
		return nil, last, false, false, err
	}
	if len(walked) < len(rows) {
		hasMore = true
	}

	// The page holds the rows walked, up to its bytes, always with a row.
	kept := make(map[string]databaseQueryRow, len(evaluated))
	for _, row := range evaluated {
		kept[row.Row.ID] = row.Row
	}
	page = make([]databaseQueryRow, 0, len(evaluated))
	held := 0
	for index, row := range walked {
		if index > 0 && held >= databaseQueryResultPageBytes {
			hasMore = true
			break
		}
		last = row
		if result, ok := kept[row.ID]; ok {
			page = append(page, result)
			held += databaseQueryRowBytes(result)
		}
	}
	return page, last, hasMore, true, nil
}

// databaseQueryRowBytes is about how much of a page a row takes.
func databaseQueryRowBytes(row databaseQueryRow) int {
	size := len(row.ID) + len(row.Position)
	for _, value := range row.Values {
		size += len(value.Value)
	}
	for _, value := range row.Computed {
		size += len(value.Value) + len(value.Text)
	}
	return size
}
