package app

import (
	"context"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a change of a page's details leaves to do once it is kept: the
// editors open on it reconnect under a lock set or taken off for everyone,
// so none writes on in a page locked against it; a page moved, or taken out
// of the trash, under a wiki's page or under a page of a wiki becomes the
// wiki's page with the live pages under it (wiki_page_adoption.go); a
// full-page database's one source follows its page's title and icon, and
// its page's name again as it comes back from the trash
// (nameFullPageDatabase); and the jobs the change let in — the body move of
// an undone page conversion brought back — start.
//
// The change's one writer (applyPageMetadataTransactionWithLock) leaves them
// to the end of the transaction it runs in, so every way a page's details
// change does them alike: the app's page details, the public API's update,
// move and lock, an agent's move and restore, an administrator's restore,
// a restore of the page's history and Leafen's own work. Done by the app's
// own route alone, a page an agent moved into a wiki stayed an ordinary page
// beside the wiki's, and an editor open on a page a connection locked kept
// writing until its access was next looked at.
//
// They are done once the transaction is kept, before its writer answers,
// for the call it writes for (holdTransactionCall): an agent's or a
// connection's change of the wiki's page is named so. A room's write holds
// its room until its transaction ends (runOperationTransaction), and the
// wiki's page or the database's may be that room: then they are done once
// it lets go, after the write answers. A change made again does what its
// first making may have left undone, as its settling failed after it was
// kept and its writer was told so.

// pageMetadataSettlement is what a kept change of a page leaves to do.
type pageMetadataSettlement struct {
	actorID, pageID string
	// reopen: its lock for everyone changed.
	reopen bool
	// place: it moved or came back from the trash, and may be a wiki's now.
	place bool
	// name: a full-page database whose page's title or icon was written, or
	// which came back from the trash.
	name              bool
	titled, iconGiven bool
	// wake: the change may have let jobs in.
	wake bool
}

// pageChangeSettlement is what a change leaves to do of page as it reads
// after the change, from its lock, trash and title before and whether its
// place changed.
func pageChangeSettlement(
	actorID string, page *core.Record, input pageMetadataInput, wasLocked, wasTrashed, moved bool, titleBefore string,
) pageMetadataSettlement {
	inTrash := page.GetBool("in_trash")
	restored := wasTrashed && !inTrash
	titled := input.TitleEdited || input.TitleSpans != nil || page.GetString("title") != titleBefore
	iconGiven := input.Icon != nil
	return pageMetadataSettlement{
		actorID: actorID, pageID: page.Id,
		reopen: page.GetBool("is_locked") != wasLocked,
		place:  !inTrash && (moved || restored),
		name:   !inTrash && isFullPageDatabase(page) && (titled || iconGiven || restored),
		titled: titled, iconGiven: iconGiven,
		wake: !inTrash,
	}
}

// pageChangeSettlementAgain is what a change made again leaves to do of
// page: what its first making may have left undone.
func pageChangeSettlementAgain(actorID string, page *core.Record, input pageMetadataInput) pageMetadataSettlement {
	if page.GetBool("in_trash") {
		return pageMetadataSettlement{}
	}
	return pageMetadataSettlement{
		actorID: actorID, pageID: page.Id, place: true, name: isFullPageDatabase(page),
		titled: input.TitleEdited || input.TitleSpans != nil, iconGiven: input.Icon != nil,
	}
}

// pageLockSettlement is what a page's lock for everyone set or taken off
// leaves to do, wherever it was changed.
func pageLockSettlement(pageID string) pageMetadataSettlement {
	return pageMetadataSettlement{pageID: pageID, reopen: true}
}

// pageMetadataSettleFailure is a kept change whose settling failed, by the
// step that did.
type pageMetadataSettleFailure struct {
	step string
	err  error
}

func (failure *pageMetadataSettleFailure) Error() string {
	return "page change kept, its " + failure.step + " not settled: " + failure.err.Error()
}

func (failure *pageMetadataSettleFailure) Unwrap() error { return failure.err }

// settlePageMetadataChange leaves what a kept change of a page still asks to
// the end of app's transaction, or does it now outside one.
func settlePageMetadataChange(app core.App, settlement pageMetadataSettlement) error {
	if !settlement.reopen && !settlement.place && !settlement.name && !settlement.wake {
		return nil
	}
	ctx := context.WithoutCancel(transactionCall(app))
	transaction := app.TxInfo()
	if transaction == nil {
		return settlement.run(app, ctx)
	}
	inRoom := roomTransactionHeld(app)
	transaction.OnComplete(func(txErr error) error {
		if txErr != nil {
			return nil
		}
		if !inRoom {
			return settlement.run(app, ctx)
		}
		later := settlement
		later.wake = false
		if settlement.wake {
			wakeJobsAfterPageChange(app)
		}
		if later.reopen || later.place || later.name {
			go func() {
				// A defect in it is its error (panic_guard.go).
				if err := guardedError(app, "page change settle", func() error { return later.run(app, ctx) }); err != nil {
					app.Logger().Warn("leafen page change not settled", "page", later.pageID, "error", err)
				}
			}()
		}
		return nil
	})
	return nil
}

func (settlement pageMetadataSettlement) run(app core.App, ctx context.Context) error {
	if settlement.reopen {
		if rooms, ok := app.Store().Get(workspaceRoomsStoreKey).(workspaceRoomInvalidator); ok {
			invalidateLockedPageRoom(rooms, settlement.pageID)
		}
	}
	ygo, _ := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if ygo == nil {
		return nil
	}
	if settlement.name {
		if err := ygo.nameFullPageDatabase(ctx, settlement.actorID, settlement.pageID, settlement.titled, settlement.iconGiven); err != nil {
			return &pageMetadataSettleFailure{step: "database_name", err: err}
		}
	}
	if settlement.place {
		if _, err := ygo.adoptPageTreeIntoWiki(ctx, settlement.actorID, settlement.pageID); err != nil {
			return &pageMetadataSettleFailure{step: "wiki", err: err}
		}
	}
	if settlement.wake {
		ygo.notifyJobsAfterCommit()
	}
	return nil
}

// pageAnsweredAfterSettling is a page a change answered as its settling left
// it: a wiki that took it in answers it as the wiki's page.
func pageAnsweredAfterSettling(app core.App, answered pageResponse) (pageResponse, error) {
	page, err := app.FindRecordById(pagesCollection, answered.ID)
	if err != nil {
		return answered, err
	}
	asRow := answered.DatabaseRow || answered.WikiDataSourceID != ""
	if page.GetString("updated") == answered.UpdatedAt && isDatabaseRowPageRecord(page) == asRow {
		return answered, nil
	}
	return pageRecordResponseWithWiki(app, page)
}

func wakeJobsAfterPageChange(app core.App) {
	if ygo, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence); ok && ygo != nil {
		ygo.notifyJobsAfterCommit()
	}
}

// transactionCalls holds, by open transaction, the call it writes for.
var transactionCalls sync.Map

// holdTransactionCall makes what txApp's transaction leaves to do once kept
// be done for ctx's call — its connection's or its agent's, its person's
// request — until the returned release; a transaction already holding one
// keeps it.
func holdTransactionCall(txApp core.App, ctx context.Context) func() {
	transaction := txApp.TxInfo()
	if transaction == nil || ctx == nil {
		return func() {}
	}
	if _, held := transactionCalls.LoadOrStore(transaction, ctx); held {
		return func() {}
	}
	return func() { transactionCalls.Delete(transaction) }
}

// transactionCall is the call app's transaction writes for, or none.
func transactionCall(app core.App) context.Context {
	if keyed, ok := app.(userKeyApp); ok && keyed.ctx != nil {
		return keyed.ctx
	}
	if transaction := app.TxInfo(); transaction != nil {
		if held, ok := transactionCalls.Load(transaction); ok {
			return held.(context.Context)
		}
	}
	return context.Background()
}

// roomTransactions holds the transactions rooms' writes run in, each
// holding its room until it ends.
var roomTransactions sync.Map

// holdRoomTransaction marks txApp's transaction as a room's write until the
// returned release.
func holdRoomTransaction(txApp core.App) func() {
	transaction := txApp.TxInfo()
	if transaction == nil {
		return func() {}
	}
	if _, held := roomTransactions.LoadOrStore(transaction, struct{}{}); held {
		return func() {}
	}
	return func() { roomTransactions.Delete(transaction) }
}

func roomTransactionHeld(app core.App) bool {
	transaction := app.TxInfo()
	if transaction == nil {
		return false
	}
	_, held := roomTransactions.Load(transaction)
	return held
}
