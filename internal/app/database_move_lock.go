package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A lock keeps nothing from moving into a database: a locked database takes
// pages, blocks and database items as it takes new items — one locked
// itself, or on a locked page — and "옮기기" lists it and moves them there.
// What the database's own lock holds (databaseLockedFor) stays as it is: a
// move makes no property and no select option there (a locked database
// takes a row without the text, select and new property values it has
// nowhere to hold, and a checked to-do without a checkbox for its check). A
// move by access alone (pageLockIgnored: the API, MCP and the server's own
// work) makes them as before.

// databaseMover is whom a move into a database is for. addsNone keeps a
// move of a database's item from making a property in the database it goes
// into for a value it has none for: that value is left behind, as the
// MCP move with missing_properties omit leaves it.
type databaseMover struct {
	principalID string
	lock        pageLockMode
	addsNone    bool
	// made is the move as its person's device kept it (page_state_changes.go),
	// or nothing for one made as it comes.
	made pageStateChange
	// position is where the row goes among the target's, as undoing a move
	// puts it back where it stood; none is after the last.
	position string
	// undoes is the mutation of the move this one takes back, which made what
	// goes with it (database_row_page_move_made.go).
	undoes string
}

// databaseRowActionMade is a row's move, trash or restore as it was asked: kept on a device, or made as it comes.
func databaseRowActionMade(input databaseRowPageActionInput) pageStateChange {
	made, _ := pageStateChangeAsked(input.RequestID, input.MadeMsAgo, input.After)
	return made
}

// rowMoveRefusal is why a move of a row's page the mover's device kept is
// refused where the page is no row any more: moved out of its database since,
// to one who may change the page it is now; any other refusal as it is.
func rowMoveRefusal(app core.App, principalID, rowID string, input databaseRowPageActionInput, refusal error) error {
	made := databaseRowActionMade(input)
	if !made.Kept || !errors.Is(refusal, errDatabaseRowPageNotFound) {
		return refusal
	}
	// dropped read: chooses the refusal's words only; unread, the row's own is told
	if _, err := authorizePage(app, principalID, rowID, permissionWorkspaceWrite); err != nil {
		return refusal
	}
	if err := admitPageMove(app, rowID, made); err != nil {
		return err
	}
	return refusal
}

// heldFrom reports whether the lock of the database the move goes into, on
// containerPageID, keeps the move from making properties and options in it.
func (mover databaseMover) heldFrom(app core.App, containerPageID, dataSourceID string) (bool, error) {
	if mover.lock == pageLockIgnored {
		return false, nil
	}
	container, err := app.FindRecordById(pagesCollection, containerPageID)
	if err != nil {
		return false, err
	}
	return databaseLockedFor(app, mover.principalID, container.GetString("owner"), container, dataSourceID)
}

// databaseRowMover is whom a database item's move is for: an operation an
// agent's call runs inside the server edits by access alone, as MCP does.
func databaseRowMover(event *core.RequestEvent, principalID string) databaseMover {
	mover := databaseMover{principalID: principalID}
	if _, inner := event.Request.Context().Value(userKeyInternalContextKey{}).(userKeyAuthority); inner {
		mover.lock = pageLockIgnored
	}
	return mover
}

// keepsForLock keeps for the row's return a value the database's lock keeps
// it from taking — one it has no property for, or a select whose options it
// lacks — so the mover isn't asked to let it go. A files value is kept as
// the others: the kept value holds its files until the row returns
// (database_row_kept_files.go).
func (result *databaseRowPageMoveValues) keepsForLock(
	held, found bool, rowID string, source databaseRowPageProperty, cell storedGraphRowValue,
) bool {
	if !held || source.Type == graphValueTypeRelation ||
		found && source.Type != graphValueTypeSelect && source.Type != graphValueTypeMultiSelect {
		return false
	}
	result.keepForReturn(rowID, cell)
	return true
}
