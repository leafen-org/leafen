package app

import (
	"net/http"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page a held way back holds (undo_holds.go) stays open to read. The hold
// lasts as long as the way back keeps failing — a day and more — and closed
// so long, whoever needed the page couldn't even see what is on it. Changes
// stay refused: the way back takes back what its list names, so a row or a
// block made meanwhile would be left on the other side, its data split.
//
// The one rule is here, asked by each decision on a page (a person's,
// decidePageAccessRole; several pages', authorizePageSet; a database's own
// shares', authorizeInlineDatabase; a database item's, authorizeRowPageRecord):
//
//   - It is held so only where every move holding it is a held way back
//     (blockMoveHoldOn, pageWorkspaceMoveHoldOn). Any other move under way
//     closes it as before, for the moment it lasts, but to who opens it to
//     show its blocks on their way (block_move_reading.go). A database's items
//     are held with the page above them, by either (heldAbove).
//   - A decision for reading gives the page, as one for viewing alone: its
//     role is no wider than that (readUnderHold), so what goes by the role a
//     read gave — a database item's change through the page above it, a
//     database's own shares — writes nothing by it. What a person has apart
//     from the hold is still told to what asks that (apartFromHold).
//   - In a write's transaction it is refused as held, for reading too: a
//     change made on a read — a favorite, a visit, a copy taken of it, a move
//     asked for — is a write, and none opens with the reading. What only
//     reads though its request is kept in one says so (pageAccessToRead): an
//     export being asked for. So does what reads a step at a time and keeps
//     in one how far it came (readInTransaction): a query of many rows. The few
//     changes that decide on reading outside one ask answerChangeUnderHold.
//   - A decision for commenting, editing or managing is refused as held
//     everywhere, with the operation, which each road says in full
//     (pageBusyMessage; the app, lib/pageBusy.ts and PageHeldBackBand.tsx) —
//     but where a database alone is still away, and the road is one that
//     changes what stands beside it (undo_hold_database_lock.go).

const (
	// The page's blocks are being taken back from the page they went to, or
	// back to the page they came from, and that is stuck.
	pageBusyMovingBack = "movingBack"
	// The page is being taken back from another workspace, and that is stuck.
	pageBusyWorkspaceMovingBack = "workspaceMovingBack"
)

// pageHoldLeavesReading says a hold leaves its page open to read.
func pageHoldLeavesReading(busy string) bool {
	return busy == pageBusyMovingBack || busy == pageBusyDatabaseMovingBack || busy == pageBusyWorkspaceMovingBack
}

// undoHeldSQL says the job named has its way back held.
func undoHeldSQL(jobID string) string {
	return `EXISTS(SELECT 1 FROM {{leafen_undo_holds}} [[held]] WHERE [[held]].[[job_id]]=` + jobID + ` AND [[held]].[[let_go_at]]=0)`
}

// blockMoveHoldOn is how the block moves holding a page hold it, asked of one
// they hold: movingBack where each is a held way back, or databaseMovingBack
// where all their blocks are back too, moving otherwise.
func blockMoveHoldOn(app core.App, pageID string) (string, error) {
	moves := `SELECT 1 FROM {{leafen_block_move_jobs}} [[move]] WHERE ` + blockMoveActiveFenceSQL("[[move]]") + `
		AND ([[move]].[[source_page_id]]={:pageId} OR [[move]].[[destination_page_id]]={:pageId})`
	var others, blocksAway int
	err := app.DB().NewQuery(`
		SELECT EXISTS(`+moves+` AND NOT ([[move]].[[phase]]='rolling_back' AND `+undoHeldSQL("[[move]].[[job_id]]")+`)),
			EXISTS(`+moves+` AND `+blockMoveBlocksAwaySQL("[[move]].[[job_id]]")+`)
	`).Bind(dbx.Params{"pageId": pageID}).Row(&others, &blocksAway)
	switch {
	case err != nil || others != 0:
		return pageBusyMoving, err
	case blocksAway != 0:
		return pageBusyMovingBack, nil
	}
	return pageBusyDatabaseMovingBack, nil
}

// pageWorkspaceMoveHoldOn is the same for the workspace moves holding a page.
func pageWorkspaceMoveHoldOn(app core.App, pageID string) (string, error) {
	var others int
	err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_page_workspace_move_items}} [[item]]
			JOIN {{leafen_page_workspace_moves}} [[move]] ON [[move]].[[job_id]]=[[item]].[[job_id]]
			WHERE [[item]].[[item_id]]={:pageId} AND [[item]].[[kind]]='page' AND [[move]].[[phase]] IN ('moving','rolling_back')
				AND NOT ([[move]].[[phase]]='rolling_back' AND ` + undoHeldSQL("[[move]].[[job_id]]") + `))
	`).Bind(dbx.Params{"pageId": pageID}).Row(&others)
	if err != nil || others != 0 {
		return pageBusyWorkspaceMoving, err
	}
	return pageBusyWorkspaceMovingBack, nil
}

// heldBackFromWorkspace says a held way back from another workspace holds a page.
func heldBackFromWorkspace(app core.App, pageID string) (bool, error) {
	if held, err := pageWorkspaceMoveHeldPage(app, pageID); err != nil || !held {
		return false, err
	}
	busy, err := pageWorkspaceMoveHoldOn(app, pageID)
	return pageHoldLeavesReading(busy), err
}

// heldAbove is the move — of blocks, or of a page to another workspace —
// holding the page a database's item has its database on, which holds the item
// with it as it does that page: the item's values are among what the move
// carries, whoever gives the person their role there. One written by the
// item's own shares while its database moved stayed on the page it left, and
// was gone from the item. "" for any other page, and for one no move holds: a
// wiki's change, or the page being copied, leaves its items open. Where the
// hold is a database's alone, its own items are held as with the page whole,
// and another database's aren't: none of theirs is on its way.
func heldAbove(app core.App, page *core.Record) (string, error) {
	if !isDatabaseRowPageRecord(page) {
		return "", nil
	}
	busy, aboveID, err := heldAboveItems(app, page)
	if err != nil {
		return "", err
	}
	busy, err = databaseHoldOf(app, busy, aboveID, page.GetString("data_source_id"))
	if busy == pageBusyDatabaseMovingBack {
		busy = ""
	}
	return busy, err
}

// heldAboveItems is how the page above a database's item is held, and which it is.
func heldAboveItems(app core.App, page *core.Record) (string, string, error) {
	fences, err := workspacePageFences(app, page.GetString("workspace"))
	if err != nil || !fences.Moving && !fences.WorkspaceMoving {
		return "", "", err
	}
	aboveID, err := databaseRowPageAbove(app, page)
	if err != nil {
		return "", "", refusedUnlessStorage(nil, err)
	}
	// A database's items share the page above: asked once a read scope.
	busy, err := remembered(app, heldAboveMemoKey{aboveID}, func() (string, error) {
		if busy, err := pageMovesHoldOn(app, "", aboveID, "", fences); err != nil || busy != "" {
			return busy, err
		}
		above, err := findRecordRemembered(app, pagesCollection, aboveID)
		if err != nil {
			return "", refusedUnlessStorage(nil, err)
		}
		return heldAbove(app, above)
	})
	return busy, aboveID, err
}

type heldAboveMemoKey struct{ pageID string }

// heldApart says a move of blocks under way, or a held way back of one, has
// parts of one database stand apart on these two pages: the database's block,
// whose shares give its items theirs, on one, and its data source on the
// other. Whoever has the items by those shares hears them held (heldAbove),
// not gone.
func heldApart(app core.App, pageID, otherID string) (bool, error) {
	var apart int
	err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_block_move_jobs}} [[move]]
			WHERE ` + blockMoveActiveFenceSQL("[[move]]") + `
				AND (([[move]].[[source_page_id]]={:pageId} AND [[move]].[[destination_page_id]]={:otherId})
					OR ([[move]].[[source_page_id]]={:otherId} AND [[move]].[[destination_page_id]]={:pageId})))
	`).Bind(dbx.Params{"pageId": pageID, "otherId": otherID}).Row(&apart)
	return apart != 0, err
}

// heldBackToldTo says a held way back is told to someone the page isn't open
// to, but a database on it is, by its own shares alone: their changes of that
// database are held too. Where the hold is a database's alone, that database.
func heldBackToldTo(app core.App, principalID, pageID, busy string) bool {
	if !pageHoldLeavesReading(busy) {
		return false
	}
	// dropped read: words only; unread, the hold isn't told
	_, only, err := authorizePageDatabasesAlone(app, principalID, pageID)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(only, func(id string) bool {
		held, err := databaseHoldOfContainer(app, busy, pageID, id)
		// dropped read: words only; unread, the hold isn't told
		return err == nil && held != pageBusyDatabaseMovingBack
	})
}

// readingTransactions are the transactions that keep how far a reading came
// and nothing else.
var readingTransactions transactionKept[struct{}]

// readInTransaction runs fn, which reads and at most keeps how far it came,
// in a transaction open to the pages a held way back leaves open to read. In
// a caller's transaction fn is part of what that one does.
func readInTransaction(app core.App, fn func(core.App) error) error {
	return app.RunInTransaction(func(txApp core.App) error {
		if transaction := txApp.TxInfo(); transaction != nil && app.TxInfo() == nil {
			readingTransactions.keep(transaction, struct{}{})
		}
		return fn(txApp)
	})
}

// writesNothing says app is in no change's transaction.
func writesNothing(app core.App) bool {
	transaction := app.TxInfo()
	if transaction == nil {
		return true
	}
	_, reading := readingTransactions.find(transaction)
	return reading
}

// blockMoveHoldsClose says the block moves holding pages close them for the
// requirement: always for a change, and for reading too, unless each page
// held is so by a held way back alone and app writes nothing, or by a
// database's alone and app changes what stands beside it.
func blockMoveHoldsClose(app core.App, pageIDs []string, requirement permissionRequirement) (bool, error) {
	beside := changesBesideHeldDatabase(app)
	if !beside && (requirement != permissionWorkspaceRead || !writesNothing(app)) {
		return blockMoveSetFenceActive(app, pageIDs)
	}
	for _, pageID := range pageIDs {
		if held, err := blockMovePageFenceActive(app, pageID); err != nil {
			return false, err
		} else if !held {
			continue
		}
		busy, err := blockMoveHoldOn(app, pageID)
		if err != nil || !holdOpenToRead(app, busy) || beside && busy != pageBusyDatabaseMovingBack {
			return true, err
		}
	}
	return false, nil
}

// decisionUnderHold is a decision for minimum on a page the operation busy
// holds ("" for none): one that gave it is refused as held (heldDecision), or
// lets the page be read where the hold leaves that and app writes nothing, or
// edited where it holds a database alone and app changes what stands beside it.
func decisionUnderHold(
	app core.App, busy string, minimum pageAccessRole, authorization pageAuthorization, err error,
) (pageAuthorization, error) {
	if err == nil && busy == pageBusyDatabaseMovingBack && minimum <= pageAccessRoleEdit && changesBesideHeldDatabase(app) {
		return authorization, nil
	}
	if err != nil || minimum > pageAccessRoleView || !holdOpenToRead(app, busy) {
		return heldDecision(busy, authorization, err)
	}
	if writesNothing(app) {
		return authorization.readUnderHold(busy), nil
	}
	return pageAuthorization{}, &pageHoldDenial{
		permissionError: &permissionError{code: errorCodePermissionDenied}, busy: busy,
		authorization: authorization.apartFromHold(), reads: true,
	}
}

// readUnderHold is the authorization as reading a page the operation busy
// holds gives it: to view, whatever the role apart from it.
func (authorization pageAuthorization) readUnderHold(busy string) pageAuthorization {
	if authorization.HeldBy == "" {
		authorization.roleApart = authorization.AccessRole
	}
	authorization.HeldBy = busy
	authorization.AccessRole = min(authorization.AccessRole, pageAccessRoleView)
	return authorization
}

// apartFromHold is the authorization the page gives once its hold is over.
func (authorization pageAuthorization) apartFromHold() pageAuthorization {
	if authorization.HeldBy != "" {
		authorization.AccessRole = authorization.roleApart
		authorization.HeldBy, authorization.roleApart = "", pageAccessRoleNone
	}
	return authorization
}

// pageAccessToRead is a decision for reading made in a transaction that keeps
// a request and changes nothing of the page: a page its hold leaves open to
// read is given, as outside one.
func pageAccessToRead(authorization pageAuthorization, err error) (pageAuthorization, error) {
	if held := pageHoldDenialOf(err); held != nil && held.reads {
		return held.authorization.readUnderHold(held.busy), nil
	}
	return authorization, err
}

// sharingToRead is a decision for minimum on what a page shares, made for a
// road that reads it alone — its guest links, its automatic shares, its
// connections, how a sharing change went: on a page its hold leaves open to
// read, whoever has minimum apart from the hold reads it.
func sharingToRead(
	app core.App, actorID, pageID string, minimum pageAccessRole, authorization pageAuthorization, err error,
) (pageAuthorization, error) {
	if !pageHoldLeavesReading(pageAccessHeld(err)) {
		return authorization, err
	}
	reader, readErr := authorizePublicMutationReader(app, actorID, pageID)
	if readErr != nil {
		return pageAuthorization{}, refusedUnlessStorage(err, readErr)
	}
	if reader = reader.apartFromHold(); reader.AccessRole < minimum {
		return pageAuthorization{}, err
	}
	return reader, nil
}

// answerChangeUnderHold answers a change that takes only reading a page — the
// person's own notices of it, a view link to it, a copy of a file in it put
// on another page — as held, while a held way back leaves the page to be read
// alone, and not where it holds a database there alone: pageID is the page, or
// a database item on one. Asked once such a
// change's own reading decision, outside a transaction, let it through.
func answerChangeUnderHold(event *core.RequestEvent, principalID, pageID string) (bool, error) {
	if event.Request.Method == http.MethodGet || event.Request.Method == http.MethodHead {
		return false, nil
	}
	heldPage, busy := pageWriteHeld(event.App, principalID, pageID)
	if !pageHoldLeavesReading(busy) || busy == pageBusyDatabaseMovingBack {
		return false, nil
	}
	return true, answerPageHeld(event, heldPage, busy)
}

// refuseUnderHold refuses a change that reaches pages by themselves, asking
// no one's role there, one of which a held way back holds: a move or copy of
// blocks between them — behind any other move it takes its turn
// (block_move_turns.go), but behind this one it would wait for as long as the
// way back stays stuck, and say nothing — and the other side of a two-way
// relation that a change of this one takes along.
func refuseUnderHold(app core.App, pageIDs ...string) error {
	for _, pageID := range pageIDs {
		if busy, err := pageBusyReasonOf(app, pageID, false); err != nil {
			return refusedUnlessStorage(nil, err)
		} else if pageHoldLeavesReading(busy) {
			return refusalOnPage(pageBusyError(busy), pageID)
		}
	}
	return nil
}
