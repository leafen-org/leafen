package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"leafen.org/leafen/internal/keptroom"
)

// The rooms whose text a busy or unavailable store kept from being saved
// take turns to be saved again, one room a turn. A room whose save fails goes
// behind the others waiting, and one that fails on more than the store being
// busy or unavailable — its page gone meanwhile, a defect that panics — rests
// longer each time: the first in line tried again and again, or its panic
// ending the turns, kept every other room's text, which only this server's
// memory holds, from ever being saved. It stays in error itself, under the
// reference its defect was logged with, and goes on being tried.
//
// A save runs for as long as the store takes, and the room's last words, or
// another person's, come in meanwhile. They wait beside what is being saved
// and the room stays in error until they are saved too: joined to it, they
// were dropped with it once it was saved.
//
// A server that stops tries each room's text once more (saveLast): the store
// may answer again by then. What it doesn't take is left in the data folder
// for the next start (ygo_persistence_settlement_files.go): it went with the
// server's memory otherwise, whoever wrote it gone.

// ygoSettlementTurn is what a room's turn saves: the first of its files in
// the data folder, or else the text waiting in memory.
type ygoSettlementTurn struct {
	room    string
	file    string
	updates []attributedYgoUpdate
}

// waits is whether text of the room waits, besides what its turn is saving.
func (settlement *ygoPersistenceSettlement) waits() bool {
	return len(settlement.updates) > 0 || len(settlement.files) > 0 || settlement.filing
}

// runTurn saves the room whose turn it is, the one waiting longest that
// doesn't rest.
func (owner *ygoPersistenceSettlementOwner) runTurn(ctx context.Context) {
	// The room a full disk has just now is lent to what makes more of it: the text
	// is held already, and took all of it as the server started.
	if keptroom.Lent() {
		return
	}
	now := owner.clock.now()
	if turn, found := owner.takeTurn(func(_ string, settlement *ygoPersistenceSettlement) bool {
		return !now.Before(settlement.restsUntil)
	}); found {
		// dropped error: the room stays in error and has its turn again (saveFailed)
		_ = owner.saveTurn(ctx, turn)
	}
}

// saveLast saves the text still waiting in memory as the server stops, each
// room's once, its rest over or not, by the closing writes' stop
// (beginShutdown), and leaves what the store didn't take in the data folder,
// which the next start saves (Resume). Text that can't be kept there either
// fails the stop, as any of the collaboration's last writes does.
func (owner *ygoPersistenceSettlementOwner) saveLast(ctx context.Context) error {
	stop, cancel, _, err := owner.persistence.operationContext(ctx, "")
	if err != nil {
		return err
	}
	defer cancel()
	tried := map[string]bool{}
	for {
		turn, found := owner.takeTurn(func(room string, settlement *ygoPersistenceSettlement) bool {
			return !tried[room] && len(settlement.updates) > 0
		})
		if !found {
			break
		}
		tried[turn.room] = true
		// dropped error: what isn't saved is kept in the data folder below
		_ = owner.saveTurn(stop, turn)
	}
	if lost, err := owner.fileLast(); err != nil {
		return fmt.Errorf("%s: text waiting to be saved, on %d page(s), was not saved as the server stopped, nor could it be kept in the data folder: %w",
			errorCodeYgoShutdown, lost, err)
	}
	return nil
}

// saveTurn saves what a room's turn took.
func (owner *ygoPersistenceSettlementOwner) saveTurn(ctx context.Context, turn ygoSettlementTurn) error {
	// Let go however the turn ends: held, no room had a turn again. What it
	// gives back unsaved counts among what waits in memory again, with what came
	// in meanwhile: past the limit together, the oldest goes to the data folder.
	defer func() {
		owner.endTurn(turn.room)
		owner.fileOver()
	}()
	owner.retryTurns.Add(1)
	err := guardedError(owner.app, "collaboration save", func() error {
		if turn.file != "" {
			return owner.saveFile(ctx, turn.room, turn.file)
		}
		return owner.persistence.storeAttributedUpdateBatchDurably(ctx, turn.room, turn.updates)
	})
	switch {
	case err == nil:
		owner.saved(turn, false)
	case ctx.Err() != nil:
	case errors.Is(err, errYgoUnsavedTextUnreadable):
		// Its page opens again, but isn't said to have been saved.
		owner.setUnsavedTextAside(turn.room, turn.file, err)
		owner.saved(turn, true)
	case !storePassing(err) && owner.pageGone(ctx, turn.room):
		owner.forget(turn.room)
	default:
		owner.saveFailed(turn.room, err)
	}
	return err
}

// takeTurn takes the turn of the first in line of the rooms ready says may
// have one, and its text to save.
func (owner *ygoPersistenceSettlementOwner) takeTurn(
	ready func(room string, settlement *ygoPersistenceSettlement) bool,
) (ygoSettlementTurn, bool) {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if owner.inFlight {
		return ygoSettlementTurn{}, false
	}
	room := ""
	turn := ^uint64(0)
	for candidateRoom, settlement := range owner.pendingRooms {
		if settlement.state == collaborationStorageStatusError && !settlement.filing && settlement.turn < turn && ready(candidateRoom, settlement) {
			room = candidateRoom
			turn = settlement.turn
		}
	}
	if room == "" {
		return ygoSettlementTurn{}, false
	}
	owner.inFlight = true
	settlement := owner.pendingRooms[room]
	if len(settlement.files) > 0 {
		return ygoSettlementTurn{room: room, file: settlement.files[0]}, true
	}
	owner.pendingBytes -= attributedYgoUpdatesBytes(settlement.updates)
	settlement.saving, settlement.updates = settlement.updates, nil
	return ygoSettlementTurn{room: room, updates: settlement.saving}, true
}

// endTurn lets go of the turn; text it took and didn't save waits again,
// before what came in meanwhile.
func (owner *ygoPersistenceSettlementOwner) endTurn(room string) {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	owner.inFlight = false
	settlement := owner.pendingRooms[room]
	if settlement == nil || len(settlement.saving) == 0 {
		return
	}
	arrived := settlement.updates
	settlement.updates, settlement.saving = settlement.saving, nil
	owner.pendingBytes += attributedYgoUpdatesBytes(settlement.updates) - attributedYgoUpdatesBytes(arrived)
	owner.addPendingUpdatesLocked(settlement, arrived)
}

// saved drops the text the turn saved, or lost. The room is recovered once
// none waits, or, some of it lost, has no word of its own again; what came in
// meanwhile has its turn behind the others.
func (owner *ygoPersistenceSettlementOwner) saved(turn ygoSettlementTurn, lost bool) {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	settlement := owner.pendingRooms[turn.room]
	if settlement == nil {
		return
	}
	settlement.saving = nil
	settlement.lost = settlement.lost || lost
	if turn.file != "" {
		settlement.files = settlement.files[1:]
	}
	if settlement.waits() {
		owner.nextSequence++
		settlement.turn = owner.nextSequence
		settlement.failures, settlement.restsUntil = 0, time.Time{}
		return
	}
	if settlement.lost {
		delete(owner.pendingRooms, turn.room)
		return
	}
	settlement.state = collaborationStorageStatusRecovered
}

// forget lets go of the text of a page deleted for good, which belongs
// nowhere.
func (owner *ygoPersistenceSettlementOwner) forget(room string) {
	owner.mu.Lock()
	settlement := owner.pendingRooms[room]
	delete(owner.pendingRooms, room)
	if settlement == nil {
		owner.mu.Unlock()
		return
	}
	owner.pendingBytes -= attributedYgoUpdatesBytes(settlement.updates)
	files := settlement.files
	owner.mu.Unlock()
	for _, name := range files {
		owner.removeUnsavedText(name)
	}
	owner.app.Logger().Warn("leafen page text waiting to be saved was let go: its page is deleted for good", "page", room)
}

func (owner *ygoPersistenceSettlementOwner) saveFailed(room string, cause error) {
	owner.mu.Lock()
	settlement := owner.pendingRooms[room]
	if settlement == nil {
		owner.mu.Unlock()
		return
	}
	owner.nextSequence++
	settlement.turn = owner.nextSequence
	if _, passing := ygoSettlementCauseCode(cause); passing {
		settlement.failures, settlement.restsUntil = 0, time.Time{}
		owner.mu.Unlock()
		return
	}
	settlement.failures++
	rest := min(ygoSettlementFailureRest<<min(settlement.failures-1, 16), ygoSettlementFailureRestMost)
	settlement.restsUntil = owner.clock.now().Add(rest)
	// A defect's own reference leads to its stack (panic_guard.go).
	defect := panicReference(cause)
	if defect != "" {
		settlement.diagnosticReference = defect
	}
	reference, first := settlement.diagnosticReference, settlement.failures == 1
	owner.mu.Unlock()
	if first && defect == "" {
		logYgoSettlementDiagnostic(owner.app, reference, diagnosticCauseCode(cause, errorCodeYgoPersistence), cause)
	}
}

// nextTurnWait is how long until a room waiting may have its turn, -1 when
// none waits.
func (owner *ygoPersistenceSettlementOwner) nextTurnWait() time.Duration {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	now, wait := owner.clock.now(), time.Duration(-1)
	for _, settlement := range owner.pendingRooms {
		if settlement.state != collaborationStorageStatusError {
			continue
		}
		rest := max(settlement.restsUntil.Sub(now), ygoSettlementRetryDelay)
		if wait < 0 || rest < wait {
			wait = rest
		}
	}
	return wait
}
