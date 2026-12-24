package app

import (
	"bytes"
	"slices"

	"github.com/reearth/ygo/crdt"
)

func attributedYgoUpdatesBytes(updates []attributedYgoUpdate) int {
	total := 0
	for _, update := range updates {
		total += len(update.update)
	}
	return total
}

func cloneAttributedYgoUpdates(updates []attributedYgoUpdate) []attributedYgoUpdate {
	cloned := make([]attributedYgoUpdate, len(updates))
	for index, update := range updates {
		cloned[index] = attributedYgoUpdate{
			update: bytes.Clone(update.update), actorID: update.actorID, connection: update.connection,
			textChanges: cloneYgoTextChanges(update.textChanges), at: update.at, whole: update.whole,
		}
	}
	return cloned
}

func cloneYgoTextChanges(changes []crdt.TextChange) []crdt.TextChange {
	return append([]crdt.TextChange(nil), changes...)
}

// mergeAttributedYgoUpdates adds incoming to prior as one update for each
// person and connection, in the order of who wrote last, so the last of them
// is the page's last editor. A page's text updates merge and replay in any
// order, and the page's history puts a person's typing of a minute together
// whoever typed between (extendPageHistoryCollaborationVersion): merged only
// while nobody did, several people typing at once had each keystroke stored,
// and their version read and written again, by itself, which held the write
// connection twice as long as one person's typing.
func mergeAttributedYgoUpdates(
	prior []attributedYgoUpdate,
	incoming []attributedYgoUpdate,
) []attributedYgoUpdate {
	merged := cloneAttributedYgoUpdates(prior)
	for _, update := range incoming {
		candidate := attributedYgoUpdate{
			update: bytes.Clone(update.update), actorID: update.actorID, connection: update.connection,
			textChanges: cloneYgoTextChanges(update.textChanges), at: update.at, whole: update.whole,
		}
		for index := len(merged) - 1; index >= 0; index-- {
			own := merged[index]
			if own.actorID != candidate.actorID || own.connection != candidate.connection {
				continue
			}
			// One that names no text it changed has the whole page read for
			// search: merged with one that does, that would be lost.
			if (len(own.textChanges) == 0) != (len(candidate.textChanges) == 0) {
				break
			}
			combined, err := crdt.MergeUpdatesV1(own.update, candidate.update)
			if err == nil && len(combined) <= maxYgoUpdateBytes {
				candidate.update = combined
				candidate.textChanges = append(own.textChanges, candidate.textChanges...)
				candidate.at = laterYgoEditTime(own.at, candidate.at)
				candidate.whole = own.whole && candidate.whole
				merged = slices.Delete(merged, index, index+1)
			}
			break
		}
		merged = append(merged, candidate)
	}
	return merged
}

func (owner *ygoPersistenceSettlementOwner) admit(
	room string,
	update []byte,
	cause error,
) bool {
	return owner.admitBatch(room, []attributedYgoUpdate{{update: update}}, cause)
}

func (owner *ygoPersistenceSettlementOwner) admitBatch(
	room string,
	updates []attributedYgoUpdate,
	cause error,
) bool {
	causeCode, supportedCause := ygoSettlementCauseCode(cause)
	bytes := attributedYgoUpdatesBytes(updates)
	if owner == nil || !supportedCause || room == "" || len(updates) == 0 ||
		bytes == 0 || bytes > maxYgoUpdateBytes {
		return false
	}
	owner.mu.Lock()
	if owner.closeRoom == nil {
		owner.mu.Unlock()
		return false
	}
	settlement, firstFailure := owner.failedRoomLocked(room)
	owner.addPendingUpdatesLocked(settlement, updates)
	if owner.pendingBytes > owner.peakPendingBytes {
		owner.peakPendingBytes = owner.pendingBytes
	}
	if len(owner.pendingRooms) > owner.peakPendingRooms {
		owner.peakPendingRooms = len(owner.pendingRooms)
	}
	requestIsolation := !settlement.isolationInFlight
	settlement.isolationInFlight = true
	reference, generation := settlement.diagnosticReference, settlement.generation
	owner.mu.Unlock()

	if firstFailure {
		logYgoSettlementDiagnostic(owner.app, reference, causeCode, cause)
	}
	owner.Start()
	owner.notify()
	if requestIsolation {
		go owner.isolate(room, generation)
	}
	owner.fileOver()
	return true
}

// failedRoomLocked is a room whose text waits to be saved, in error, and
// whether it became so just now. However many wait, each waits: only those
// recovered since make room for it (ensureRoomCapacityLocked).
func (owner *ygoPersistenceSettlementOwner) failedRoomLocked(room string) (*ygoPersistenceSettlement, bool) {
	prior := owner.pendingRooms[room]
	if prior != nil && prior.state != collaborationStorageStatusRecovered {
		return prior, false
	}
	owner.ensureRoomCapacityLocked(room)
	owner.nextSequence++
	settlement := &ygoPersistenceSettlement{
		diagnosticReference: newDiagnosticReference(),
		state:               collaborationStorageStatusError, generation: 1,
		sequence: owner.nextSequence, turn: owner.nextSequence,
	}
	if prior != nil {
		settlement.generation = prior.generation + 1
	}
	owner.pendingRooms[room] = settlement
	return settlement, true
}

// keepAtStop has the last text of a room whose write the stopping server cut
// wait with the rest, which the stop saves or leaves in the data folder for
// the next start (saveLast).
func (owner *ygoPersistenceSettlementOwner) keepAtStop(room string, updates []attributedYgoUpdate) {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	settlement, _ := owner.failedRoomLocked(room)
	owner.addPendingUpdatesLocked(settlement, updates)
}

func (owner *ygoPersistenceSettlementOwner) addPendingUpdatesLocked(
	settlement *ygoPersistenceSettlement,
	updates []attributedYgoUpdate,
) {
	merged := mergeAttributedYgoUpdates(settlement.updates, updates)
	owner.pendingBytes += attributedYgoUpdatesBytes(merged) - attributedYgoUpdatesBytes(settlement.updates)
	settlement.updates = merged
}
