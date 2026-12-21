package app

import (
	"context"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A transaction answers its caller with one error, whether its writes were
// refused and rolled back, its commit failed, or it was kept and something
// done after the commit — a record's after-save hook, what the transaction
// left to its end (TxInfo.OnComplete) — failed. Taken for one that kept
// nothing, a write that was kept was answered as a failure, and a client that
// sent it again made what it makes twice. A request's transactions and the
// collaboration's (request_write_stop.go, runOperationTransaction) tell them
// apart here: kept, it succeeded, and what failed after it is logged; its
// commit failed, whether it was kept is asked of the database before anything
// is answered (transactionUnsureError).

// transactionOutcome is how a transaction ended: done once its writes all
// went through, kept once its commit did.
type transactionOutcome struct{ done, kept bool }

// runTransactionTelling runs write in a transaction of app's and tells how
// it ended beside its error. Inside one already open, whose end is its own
// caller's, it tells only whether the writes went through.
func runTransactionTelling(app core.App, write func(core.App) error) (transactionOutcome, error) {
	outcome := transactionOutcome{}
	err := app.RunInTransaction(func(txApp core.App) error {
		if transaction := txApp.TxInfo(); transaction != nil {
			transaction.OnComplete(func(txErr error) error {
				outcome.kept = txErr == nil
				return nil
			})
		}
		err := write(txApp)
		outcome.done = err == nil
		return err
	})
	return outcome, err
}

// failure is err, a transaction's, as its caller is told it: none for one
// that was kept, whose step after it is logged; an unsure one for a commit
// that failed. A page's change that failed to settle is said as itself: the
// same change sent again settles it (page_metadata_settle.go).
func (outcome transactionOutcome) failure(app core.App, err error) error {
	if err == nil || !outcome.done {
		return err
	}
	if !outcome.kept {
		return &transactionUnsureError{cause: err}
	}
	if settling := (*pageMetadataSettleFailure)(nil); errors.As(err, &settling) {
		return err
	}
	logKeptWriteStep(app, "after-commit", err, diagnosticSourcePosition(1))
	return nil
}

// transactionUnsureError is a transaction whose commit failed: what it wrote
// may be kept or not until the database is asked (told).
type transactionUnsureError struct {
	cause error
	told  bool // the database was asked: it wasn't kept
}

func (unsure *transactionUnsureError) Error() string { return unsure.cause.Error() }

func (unsure *transactionUnsureError) Unwrap() error { return unsure.cause }

// unsureTransaction is the commit failure err carries, not yet asked about.
func unsureTransaction(err error) *transactionUnsureError {
	unsure := (*transactionUnsureError)(nil)
	if errors.As(err, &unsure) && !unsure.told {
		return unsure
	}
	return nil
}

// keptAfterAll is err once the database was asked, by what the write left
// behind (found), whether a write whose commit failed was kept: nil for one
// that was, err as a write that kept nothing for one that wasn't, and err
// still unsure when it can't be asked. Any other error is as it was.
func keptAfterAll(ctx context.Context, app core.App, err error, found func() (bool, error)) error {
	unsure := unsureTransaction(err)
	if unsure == nil {
		return err
	}
	for wait := range 3 {
		if wait > 0 {
			time.Sleep(time.Duration(wait) * 100 * time.Millisecond)
		}
		kept, asked := found()
		if asked != nil {
			continue
		}
		if !kept {
			unsure.told = true
			noteRequestWriteUnsure(ctx, false)
			return err
		}
		logKeptWriteStep(app, "commit", err, diagnosticSourcePosition(1))
		noteRequestWriteKept(ctx)
		return nil
	}
	return err
}

// onceMoreWhenUnsure runs a write made under an ID of its own once more when
// its commit failed: kept, it is found by that ID and answered as it was
// made; not kept, it is made now.
func onceMoreWhenUnsure(write func() error) error {
	err := write()
	if unsureTransaction(err) == nil {
		return err
	}
	return write()
}

// graphMutationKeptAfterAll is a content change's failure once the database
// was asked whether it was kept (keptAfterAll), by the ID its receipt holds.
func (p *pocketBaseYgoPersistence) graphMutationKeptAfterAll(
	ctx context.Context, err error, ownerID, pageID, mutationID string,
) error {
	if mutationID == "" {
		return err
	}
	return keptAfterAll(ctx, p.app, err, func() (bool, error) {
		found := 0
		err := p.app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_graph_mutations}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[mutation_id]] = {:mutationId}
		`).Bind(dbx.Params{"owner": ownerID, "pageId": pageID, "mutationId": mutationID}).Row(&found)
		return found > 0, err
	})
}
