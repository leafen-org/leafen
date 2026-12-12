package app

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A two-way relation's other side, and the rollups reading it, are written
// by the relation pair runner (database_relation_pair_runner.go) a moment
// after the change that set them off. A page's content graph mutation — the
// one write every row value, relation and property change goes through: the
// Notion-compatible API's page writes, Leafen's own API, the screen's
// changes, an agent's calls, a CSV import's or merge's turns — answers once
// the runner has applied the work it made, so the next read sees what it
// did.
// Answered at once, 28 of 30 reads of the other side right after a write
// through the Notion-compatible API read it as it was, and an agent that
// changed 34 rows' relation and read their rollup back counted 27 of the 40.
//
// The work a mutation's transaction records (admitDatabaseRelationPairWork)
// is noted once it commits, and the mutation waits for it after it has let
// go of the page and its turn among big writes, for the runner takes both
// to apply it; a few seconds at most, past which the answer goes as it is.
// The runner's own mutations, made in its turn, wait for nothing: they only
// mirror a change, and the runner would wait for itself.

const databaseRelationPairSettleWait = 5 * time.Second

// databaseRelationPairTurnsStoreKey keeps the runner's turn signal.
const databaseRelationPairTurnsStoreKey = "leafenDatabaseRelationPairTurns"

// databaseRelationPairSettlement is the pair work one mutation committed.
type databaseRelationPairSettlement struct {
	mu  sync.Mutex
	ids []string
}

type databaseRelationPairSettlementKey struct{}

// databaseRelationPairRunnerTurnKey marks the runner's turn's context.
type databaseRelationPairRunnerTurnKey struct{}

// databaseRelationPairSettlements are the settlements of the transactions
// under way, by transaction, for the work recorded in them to find.
var databaseRelationPairSettlements sync.Map

func (settlement *databaseRelationPairSettlement) add(ids []string) {
	settlement.mu.Lock()
	settlement.ids = append(settlement.ids, ids...)
	settlement.mu.Unlock()
}

func (settlement *databaseRelationPairSettlement) committed() []string {
	settlement.mu.Lock()
	defer settlement.mu.Unlock()
	return append([]string(nil), settlement.ids...)
}

// databaseRelationPairsSettled gives a content graph mutation's context a
// settlement for the pair work its transactions record and returns what
// waits for that work, deferred at the mutation's start so it runs once the
// mutation has let go of the page and its turn among big writes. The
// runner's own mutations, in its turn's context, get none: the runner would
// wait for itself.
func (p *pocketBaseYgoPersistence) databaseRelationPairsSettled(ctx *context.Context) func() {
	asked := *ctx
	if asked == nil {
		return func() {}
	}
	if _, mirroring := asked.Value(databaseRelationPairRunnerTurnKey{}).(bool); mirroring {
		return func() {}
	}
	settlement := &databaseRelationPairSettlement{}
	*ctx = context.WithValue(asked, databaseRelationPairSettlementKey{}, settlement)
	return func() { awaitDatabaseRelationPairWork(asked, p.app, settlement.committed()) }
}

// holdDatabaseRelationPairSettlement lets the pair work a transaction of the
// mutation whose context asked is records be noted in its settlement.
func holdDatabaseRelationPairSettlement(txApp core.App, asked context.Context) func() {
	transaction := txApp.TxInfo()
	if asked == nil || transaction == nil {
		return func() {}
	}
	settlement, ok := asked.Value(databaseRelationPairSettlementKey{}).(*databaseRelationPairSettlement)
	if !ok {
		return func() {}
	}
	databaseRelationPairSettlements.Store(transaction, settlement)
	return func() { databaseRelationPairSettlements.Delete(transaction) }
}

// noteDatabaseRelationPairWorkMade notes work recorded in app's transaction
// in its mutation's settlement once the transaction commits.
func noteDatabaseRelationPairWorkMade(app core.App, ids []string) {
	transaction := app.TxInfo()
	if transaction == nil || len(ids) == 0 {
		return
	}
	held, ok := databaseRelationPairSettlements.Load(transaction)
	if !ok {
		return
	}
	settlement := held.(*databaseRelationPairSettlement)
	transaction.OnComplete(func(err error) error {
		if err == nil {
			settlement.add(ids)
		}
		return nil
	})
}

// databaseRelationPairTurns tells those waiting that the runner ended a turn.
type databaseRelationPairTurns struct {
	mu   sync.Mutex
	done chan struct{}
}

func databaseRelationPairTurnsOf(app core.App) *databaseRelationPairTurns {
	turns, _ := app.Store().GetOrSet(databaseRelationPairTurnsStoreKey, func() any {
		return &databaseRelationPairTurns{}
	}).(*databaseRelationPairTurns)
	return turns
}

// next is closed once the runner ends its next turn.
func (turns *databaseRelationPairTurns) next() <-chan struct{} {
	turns.mu.Lock()
	defer turns.mu.Unlock()
	if turns.done == nil {
		turns.done = make(chan struct{})
	}
	return turns.done
}

func (turns *databaseRelationPairTurns) ended() {
	turns.mu.Lock()
	defer turns.mu.Unlock()
	if turns.done != nil {
		close(turns.done)
		turns.done = nil
	}
}

// turn runs one of the runner's turns and tells those waiting it ended.
func (runner *databaseRelationPairRunner) turn(ctx context.Context) (time.Duration, error) {
	wait, err := runner.runTurn(context.WithValue(ctx, databaseRelationPairRunnerTurnKey{}, true))
	databaseRelationPairTurnsOf(runner.app).ended()
	return wait, err
}

// stopping is closed once the runner at work stops; nil while it isn't at work.
func (runner *databaseRelationPairRunner) stopping() <-chan struct{} {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel == nil {
		return nil
	}
	return runner.done
}

// awaitDatabaseRelationPairWork waits until the runner has applied the work
// ids, up to databaseRelationPairSettleWait, waking it as it waits. Without
// a runner at work (a command run without the server, a server stopping)
// nothing applies it now, and it waits for nothing.
func awaitDatabaseRelationPairWork(ctx context.Context, app core.App, ids []string) {
	if len(ids) == 0 {
		return
	}
	runner, ok := app.Store().Get(databaseRelationPairRunnerStoreKey).(*databaseRelationPairRunner)
	if !ok {
		return
	}
	stopping := runner.stopping()
	if stopping == nil {
		return
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return
	}
	turns := databaseRelationPairTurnsOf(app)
	deadline := time.NewTimer(databaseRelationPairSettleWait)
	defer deadline.Stop()
	// Woken once: work held back after a failure waits for its retry, not
	// for a runner woken again at every turn.
	runner.notify()
	for {
		next := turns.next()
		pending := 0
		// dropped read: unread, the answer goes as it is, as past the wait
		if app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_relation_pair_work}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[status]]='pending'`).
			Bind(dbx.Params{"ids": string(encoded)}).Row(&pending) != nil || pending == 0 {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-deadline.C:
			return
		case <-stopping:
			return
		case <-next:
		}
	}
}
