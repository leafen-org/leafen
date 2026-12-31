package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A button's run and a database automation's chunk work their steps out in a
// transaction on the database's one write connection, which every person's
// change waits for. What they read whole there — a formula of theirs every
// page the row's relations hold, a view's conditions the rows its rollups
// read, a step's filter a row's rollups in its query's job
// (database_row_dependency_closure.go) — held the connection, over a relation
// of 25,000 pages, 1.7 to 5.4 s on a NAS-class server, and another person's
// edit waited as long. Such related rows are now read outside it, in a read
// snapshot, which holds up no one: the run stops before them, its transaction
// rolled back with nothing of it kept, they are read, and the run begins
// again, taking them in place of reading them when the pages they come from
// are as they were read (databaseClosureRevision). When a change in between
// undoes that databaseQueryOffLaneMisses times, the run reads them itself, as
// before, so a database written to all the time still runs its automations.
//
// A run takes what was read ahead only before it writes rows of its own in
// the transaction, which the snapshot can't have seen: a chunk whose earlier
// automation wrote ends before the next that reads so many, which begins the
// chunk after, at once (applyDatabaseAutomationEventChunk).

// errDatabaseClosureAhead stops a run's transaction for related rows read
// ahead of it.
var errDatabaseClosureAhead = errors.New("the related rows the run reads are read outside the write connection first")

// databaseClosureAheadAsks is how many reads ahead one run asks for at most.
const databaseClosureAheadAsks = 8

type databaseClosureAheadKey struct{}

// databaseClosureAheads are the runs reading ahead, by the transaction they
// run in (holdDatabaseClosureAhead).
var databaseClosureAheads sync.Map

// databaseClosureAhead is a run's reading of related rows outside its
// transaction, kept from one try of the run to the next.
type databaseClosureAhead struct {
	reads  map[string]*databaseClosureRead
	ask    *databaseClosureAsk
	asks   int
	misses int
	// open is while the run may stop for a read: it has written nothing a
	// stop would undo. written is once its transaction wrote rows.
	open    bool
	written bool
}

type databaseClosureAsk struct {
	key, owner, pageID string
	closure            *databaseRowDependencyClosure
}

type databaseClosureRead struct {
	rows map[string]storedDatabaseQueryRow
	// sources are the data sources the rows reached are in, which the run's
	// reading of the row's relations reads past those away by
	// (relationCellsAsRead).
	sources  map[string]string
	revision string
	taken    bool
}

func newDatabaseClosureAhead() *databaseClosureAhead {
	return &databaseClosureAhead{reads: map[string]*databaseClosureRead{}}
}

// withDatabaseClosureAhead has the transactions ctx runs in read ahead for
// ahead (runOperationTransaction).
func withDatabaseClosureAhead(ctx context.Context, ahead *databaseClosureAhead) context.Context {
	return context.WithValue(ctx, databaseClosureAheadKey{}, ahead)
}

// holdDatabaseClosureAhead names the run asked reads ahead for as its
// transaction's, until it ends.
func holdDatabaseClosureAhead(txApp core.App, asked context.Context) func() {
	transaction := txApp.TxInfo()
	if asked == nil || transaction == nil {
		return func() {}
	}
	ahead, ok := asked.Value(databaseClosureAheadKey{}).(*databaseClosureAhead)
	if !ok {
		return func() {}
	}
	// Each try begins with nothing written and no stop allowed until the run opens it.
	ahead.open, ahead.written = false, false
	databaseClosureAheads.Store(transaction, ahead)
	return func() { databaseClosureAheads.Delete(transaction) }
}

// databaseClosureAheadOf is the run app's transaction reads ahead for, nil
// for none.
func databaseClosureAheadOf(app core.App) *databaseClosureAhead {
	transaction := app.TxInfo()
	if transaction == nil {
		return nil
	}
	held, ok := databaseClosureAheads.Load(transaction)
	if !ok {
		return nil
	}
	return held.(*databaseClosureAhead)
}

// opening lets the run stop for a read until the returned func.
func (ahead *databaseClosureAhead) opening() func() {
	if ahead == nil {
		return func() {}
	}
	ahead.open = true
	return func() { ahead.open = false }
}

// goesOn is a run's next transaction after one it kept: what was read for
// that one is gone with what it wrote, and the next counts its own.
func (ahead *databaseClosureAhead) goesOn() {
	clear(ahead.reads)
	ahead.asks, ahead.misses = 0, 0
}

// asked reports a read the run stopped for.
func (ahead *databaseClosureAhead) asked() bool { return ahead != nil && ahead.ask != nil }

// writing is before the run writes rows: one that stopped for a read writes
// none, and from then on what it reads is read in its transaction.
func (ahead *databaseClosureAhead) writing() error {
	if ahead == nil {
		return nil
	}
	if ahead.ask != nil {
		return errDatabaseClosureAhead
	}
	ahead.open, ahead.written = false, true
	return nil
}

// readAhead gives a closure reading every row it reaches the rows read
// ahead for it, true; or stops the run for them, errDatabaseClosureAhead;
// or false, for it to read them in the transaction.
func (closure *databaseRowDependencyClosure) readAhead(
	app core.App, owner, pageID string,
) (map[string]storedDatabaseQueryRow, bool, error) {
	ahead := databaseClosureAheadOf(app)
	if ahead == nil || !ahead.open || closure.most != databaseRowDependencyEveryRow {
		return nil, false, nil
	}
	key := closure.aheadKey(owner, pageID)
	if read, found := ahead.reads[key]; found && !ahead.written {
		revision, err := databaseClosureRevision(app, owner, closure.context.readablePages(pageID))
		if err != nil {
			return nil, false, err
		}
		if revision == read.revision {
			read.taken = true
			if away := closure.context.Away; away != nil {
				for id, source := range read.sources {
					if _, known := away.sources[id]; !known {
						away.sources[id] = source
					}
				}
			}
			return maps.Clone(read.rows), true, nil
		}
		delete(ahead.reads, key)
		ahead.misses++
	}
	if ahead.misses >= databaseQueryOffLaneMisses || ahead.asks >= databaseClosureAheadAsks {
		return nil, false, nil
	}
	ahead.asks++
	ahead.ask = &databaseClosureAsk{key: key, owner: owner, pageID: pageID, closure: closure}
	return nil, false, errDatabaseClosureAhead
}

// read reads the rows the run stopped for in a read snapshot, for its next
// try. A read no try took counts as missed.
func (ahead *databaseClosureAhead) read(ctx context.Context, app core.App) error {
	ask := ahead.ask
	ahead.ask = nil
	for key, read := range ahead.reads {
		if !read.taken {
			ahead.misses++
			delete(ahead.reads, key)
		}
	}
	if ask == nil {
		return nil
	}
	// Its turn to run is waited for before a snapshot's connection is taken.
	select {
	case databaseQueryRunSlots() <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-databaseQueryRunSlots() }()
	return runReadSnapshot(ctx, app, func(readApp core.App) error {
		ask.closure.context.Closed = ask.closure.context.Closed.in(readApp)
		rows, _, err := ask.closure.load(readApp, ask.owner, ask.pageID)
		if err != nil {
			return err
		}
		away := newRelationRowsElsewhere(readApp)
		if err := away.prime(nil, slices.Collect(maps.Keys(ask.closure.reached))); err != nil {
			return err
		}
		revision, err := databaseClosureRevision(readApp, ask.owner, ask.closure.context.readablePages(ask.pageID))
		if err == nil {
			ahead.reads[ask.key] = &databaseClosureRead{rows: rows, sources: away.sources, revision: revision}
		}
		return err
	})
}

// databaseClosureRevision tells the pages a closure's rows come from as they
// are: each one's last change.
func databaseClosureRevision(app core.App, owner string, pages []string) (string, error) {
	cursors := []struct {
		PageID string `db:"page_id"`
		Cursor int    `db:"cursor"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]], COALESCE(MAX([[cursor]]), 0) AS [[cursor]] FROM {{leafen_graph_mutations}}
		WHERE [[owner]] = {:owner} AND [[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))
		GROUP BY [[page_id]] ORDER BY [[page_id]]
	`).Bind(dbx.Params{"owner": owner, "pages": databaseQueryPagesJSON(pages)}).All(&cursors); err != nil {
		return "", err
	}
	var revision strings.Builder
	for _, cursor := range cursors {
		fmt.Fprintf(&revision, "%s\x00%d\x00", cursor.PageID, cursor.Cursor)
	}
	return revision.String(), nil
}

// aheadKey tells what the closure reads from as it stands: the rows it
// works out, what it reached and works out on them yet, and what its context
// reads them by — the pages, the items hidden, the properties.
func (closure *databaseRowDependencyClosure) aheadKey(owner, pageID string) string {
	hash := sha256.New()
	write := func(parts ...string) {
		for _, part := range parts {
			hash.Write([]byte(part))
			hash.Write([]byte{0})
		}
	}
	sortedKeys := func(set map[string]bool) []string { return slices.Sorted(maps.Keys(set)) }
	context := closure.context
	write(owner, pageID)
	write(context.readablePages(pageID)...)
	write(sortedKeys(context.Hidden)...)
	write(context.Closed.marks()...)
	write(sortedKeys(context.UnavailableRelations)...)
	write(sortedKeys(context.UnreadRelations)...)
	for _, id := range slices.Sorted(maps.Keys(context.PropertiesByID)) {
		property := context.PropertiesByID[id]
		write(id, property.DataSourceID, property.Type, property.Name, property.Config)
	}
	for _, id := range slices.Sorted(maps.Keys(closure.own)) {
		values, _ := json.Marshal(closure.own[id].Values)
		write(id, string(values))
	}
	write(slices.Sorted(maps.Keys(closure.rows))...)
	write(slices.Sorted(slices.Values(closure.pending))...)
	steps := make([]string, 0, len(closure.steps)+len(closure.done))
	for _, step := range closure.steps {
		steps = append(steps, "step\x00"+step.key())
	}
	for step := range closure.done {
		steps = append(steps, "done\x00"+step.key())
	}
	slices.Sort(steps)
	write(steps...)
	return hex.EncodeToString(hash.Sum(nil))
}

// key tells the step by what it reads: its row, its property and, of a
// relation a formula goes on over, the names it goes on with.
func (step databaseRowDependencyStep) key() string {
	key := step.rowID + "\x00" + step.propertyID
	if step.naming != nil {
		key += "\x00" + strconv.Itoa(step.after) + "\x00" + step.naming.key
	}
	return key
}
