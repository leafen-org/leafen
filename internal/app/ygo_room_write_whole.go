package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Several changes of one page kept together or not at all: a page's content
// replaced from Markdown (workspace_import_replace_swap.go) is more than one
// content graph mutation holds, and no one is to read, copy or be left with
// the page part way between them. The page's writes are held and one
// transaction opened as one change's are (mutateRoomDocumentContext); each
// change is then made inside it by a persistence of the transaction's own,
// which waits for nothing outside it: the page is held already, and so is the
// turn among big writes. What a change leaves to do once it is kept is done
// when the transaction is.
//
// The one write connection is held until all of them are made, so only what
// has to stand together belongs in one; other writes wait behind it
// (tellLongWrite).
func (p *pocketBaseYgoPersistence) writeRoomWhole(
	parent context.Context, room string, write func(context.Context, *pocketBaseYgoPersistence, core.App) error,
) error {
	ctx, cancel, startedBeforeShutdown, err := p.operationContext(madeWhole(parent), room)
	if err != nil {
		return err
	}
	defer cancel()
	ctx, done := holdBulkWrite(ctx)
	defer done()
	stripe := p.stripe(room)
	stripe.Lock()
	defer stripe.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	awaitYgoDocumentReaders(room)
	err = p.runOperationTransaction(parent, p.operationStop(startedBeforeShutdown), func(txApp core.App) error {
		if transaction := txApp.TxInfo(); transaction != nil {
			wholeRoomWrites.keep(transaction, struct{}{})
		}
		tellLongWrite(p.app)
		return write(ctx, p.within(txApp), txApp)
	})
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		p.notifyJobsAfterCommit()
	}
	return err
}

// wholeRoomWrites are the transactions writing a page's changes kept together.
var wholeRoomWrites transactionKept[struct{}]

// inWholeRoomWrite says app's transaction is one of them: its changes hand
// the page's documents on from each to the next (ygoDocumentCache.putAtCommit,
// ygoServerWriter.handed), rather than each reading them again as stored.
func inWholeRoomWrite(app core.App) bool {
	transaction := app.TxInfo()
	if transaction == nil {
		return false
	}
	_, whole := wholeRoomWrites.find(transaction)
	return whole
}

// within is the persistence writing a page's changes inside txApp's
// transaction, whose page the caller holds.
func (p *pocketBaseYgoPersistence) within(txApp core.App) *pocketBaseYgoPersistence {
	idle := make(chan struct{})
	close(idle)
	p.shutdownMu.Lock()
	defer p.shutdownMu.Unlock()
	return &pocketBaseYgoPersistence{
		app: txApp, compactionNotify: p.compactionNotify, settlement: p.settlement,
		shutdownContext: p.shutdownContext, shutdownCancel: func() {}, closingStop: p.closingStop,
		shutdownAborted: map[string]struct{}{}, preShutdownIdle: idle,
	}
}
