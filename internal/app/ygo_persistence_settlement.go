package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"

	"leafen.org/leafen/internal/roomclosing"
)

const (
	ygoSettlementRetryDelay       = 100 * time.Millisecond
	ygoSettlementFailureRest      = time.Second
	ygoSettlementFailureRestMost  = 5 * time.Minute
	ygoSettlementMaxPendingBytes  = maxYgoUpdateBytes
	ygoSettlementMaxPendingRooms  = 1024
	ygoSettlementCauseBusy        = "SQLITE_DATABASE_BUSY"
	ygoSettlementCauseUnavailable = "SQLITE_STORAGE_UNAVAILABLE"
)

type ygoPersistenceSettlement struct {
	// updates is the text waiting to be saved. The turn saving it takes it
	// into saving, and what comes into the room meanwhile waits in updates
	// for a turn of its own: a save answers for the text it took alone.
	updates []attributedYgoUpdate
	saving  []attributedYgoUpdate
	// files are the files of the data folder that hold text of the room
	// waiting to be saved, the first written first; filing is while one more
	// is written, and lost is whether one couldn't be read
	// (ygo_persistence_settlement_files.go).
	files               []string
	filing              bool
	lost                bool
	diagnosticReference string
	state               string
	generation          uint64
	sequence            uint64
	isolationInFlight   bool
	// turn is its place among the rooms waiting to be saved, the smallest
	// first. One whose save failed on more than a busy store has failed
	// failures times in a row and rests until restsUntil
	// (ygo_persistence_settlement_turns.go).
	turn       uint64
	failures   int
	restsUntil time.Time
}

type ygoPersistenceSettlementOwner struct {
	app         core.App
	persistence *pocketBaseYgoPersistence
	clock       durableJobClock
	wake        chan struct{}

	// fileMu is held while waiting text is written to the data folder.
	fileMu       sync.Mutex
	filesWritten uint64

	mu           sync.Mutex
	pendingRooms map[string]*ygoPersistenceSettlement
	// pendingBytes is how much text waits in memory, past maxPendingBytes
	// only while it can't be written to the data folder.
	pendingBytes      int
	maxPendingBytes   int
	inFlight          bool
	nextSequence      uint64
	peakPendingBytes  int
	peakPendingRooms  int
	closeRoom         func(string) error
	cancel            context.CancelFunc
	done              chan struct{}
	workerStarts      atomic.Uint64
	retryTurns        atomic.Uint64
	wakeups           atomic.Uint64
	isolationAttempts atomic.Uint64
}

type ygoPersistenceSettlementMetrics struct {
	WorkerStarts      uint64
	RetryTurns        uint64
	Wakeups           uint64
	IsolationAttempts uint64
	PeakPendingBytes  int
	PeakPendingRooms  int
	PendingBytes      int
	FailedRooms       int
}

func newYgoPersistenceSettlementOwner(
	app core.App,
	persistence *pocketBaseYgoPersistence,
) *ygoPersistenceSettlementOwner {
	return &ygoPersistenceSettlementOwner{
		app: app, persistence: persistence, clock: realDurableJobClock{},
		wake: make(chan struct{}, 1), pendingRooms: map[string]*ygoPersistenceSettlement{},
		maxPendingBytes: ygoSettlementMaxPendingBytes,
	}
}

func (owner *ygoPersistenceSettlementOwner) bindCollaborationServer(server *ygowebsocket.Server) {
	if owner == nil || server == nil {
		return
	}
	owner.mu.Lock()
	owner.closeRoom = func(room string) error { return roomclosing.Close(server, room) }
	owner.mu.Unlock()
}

func (owner *ygoPersistenceSettlementOwner) Start() {
	if owner == nil {
		return
	}
	owner.mu.Lock()
	if owner.cancel != nil || owner.closeRoom == nil {
		owner.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	owner.cancel = cancel
	owner.done = done
	owner.workerStarts.Add(1)
	owner.mu.Unlock()
	go runGuardedLoop(ctx, owner.app, "collaboration save runner", done, owner.run)
}

// Shutdown ends the turns and saves what still waits (saveLast); the rooms
// have stored their last by then.
func (owner *ygoPersistenceSettlementOwner) Shutdown(ctx context.Context) error {
	if owner == nil {
		return nil
	}
	owner.mu.Lock()
	cancel := owner.cancel
	done := owner.done
	owner.cancel = nil
	owner.done = nil
	owner.mu.Unlock()
	if cancel == nil {
		return owner.saveLast(ctx)
	}
	cancel()
	select {
	case <-done:
		return owner.saveLast(ctx)
	case <-ctx.Done():
		return fmt.Errorf("%s: %w", errorCodeYgoShutdown, ctx.Err())
	}
}

func ygoSettlementCauseCode(cause error) (string, bool) {
	if isSQLiteStorageUnavailableError(cause) {
		return ygoSettlementCauseUnavailable, true
	}
	if isSQLiteBusyError(cause) {
		return ygoSettlementCauseBusy, true
	}
	return "", false
}

func (owner *ygoPersistenceSettlementOwner) ensureRoomCapacityLocked(room string) bool {
	if _, exists := owner.pendingRooms[room]; exists || len(owner.pendingRooms) < ygoSettlementMaxPendingRooms {
		return true
	}
	oldestRoom := ""
	oldestSequence := ^uint64(0)
	for candidateRoom, candidate := range owner.pendingRooms {
		if candidate.state == collaborationStorageStatusRecovered && candidate.sequence < oldestSequence {
			oldestRoom = candidateRoom
			oldestSequence = candidate.sequence
		}
	}
	if oldestRoom != "" {
		owner.pendingBytes -= attributedYgoUpdatesBytes(owner.pendingRooms[oldestRoom].updates)
		delete(owner.pendingRooms, oldestRoom)
		return true
	}
	return false
}

func (owner *ygoPersistenceSettlementOwner) recordRecovered(room string, reference string) bool {
	if owner == nil || room == "" || !validDiagnosticReference(reference) {
		return false
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	prior := owner.pendingRooms[room]
	if prior != nil && prior.state == collaborationStorageStatusError {
		return false
	}
	if !owner.ensureRoomCapacityLocked(room) {
		return false
	}
	generation := uint64(1)
	if prior != nil {
		generation = prior.generation + 1
		owner.pendingBytes -= attributedYgoUpdatesBytes(prior.updates)
	}
	owner.nextSequence++
	owner.pendingRooms[room] = &ygoPersistenceSettlement{
		diagnosticReference: reference,
		state:               collaborationStorageStatusRecovered,
		generation:          generation,
		sequence:            owner.nextSequence,
	}
	return true
}

func (owner *ygoPersistenceSettlementOwner) oldestPendingRoomLocked() string {
	oldestRoom := ""
	oldestSequence := ^uint64(0)
	for room, settlement := range owner.pendingRooms {
		if len(settlement.updates) > 0 && settlement.sequence < oldestSequence {
			oldestRoom = room
			oldestSequence = settlement.sequence
		}
	}
	return oldestRoom
}

func (owner *ygoPersistenceSettlementOwner) isolate(room string, generation uint64) {
	owner.isolationAttempts.Add(1)
	owner.mu.Lock()
	closeRoom := owner.closeRoom
	owner.mu.Unlock()
	if closeRoom != nil {
		// A defect in closing the room is its failure; the room may be
		// isolated again (panic_guard.go).
		err := guardedError(owner.app, "collaboration room isolation", func() error { return closeRoom(room) })
		if err != nil && !errors.Is(err, ygowebsocket.ErrRoomNotFound) {
			owner.app.Logger().Warn("leafen collaboration room isolation failed",
				"code", errorCodeYgoRoomInvalidationFailed,
				"operation", "ygo.persistence.isolate",
				"causeClass", fmt.Sprintf("%T", err))
		}
	}
	owner.mu.Lock()
	if settlement := owner.pendingRooms[room]; settlement != nil && settlement.generation == generation {
		settlement.isolationInFlight = false
	}
	owner.mu.Unlock()
}

func (owner *ygoPersistenceSettlementOwner) notify() {
	select {
	case owner.wake <- struct{}{}:
		owner.wakeups.Add(1)
	default:
	}
}

func (owner *ygoPersistenceSettlementOwner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		owner.runTurn(ctx)
		if ctx.Err() != nil {
			return
		}
		wait := owner.nextTurnWait()
		var timer durableJobTimer
		var timerChannel <-chan time.Time
		if wait >= 0 {
			timer = owner.clock.newTimer(wait)
			timerChannel = timer.channelValue()
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.stop()
			}
			return
		case <-owner.wake:
		case <-timerChannel:
		}
		if timer != nil {
			timer.stop()
		}
	}
}

func (owner *ygoPersistenceSettlementOwner) allowsRoom(room string) bool {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	settlement := owner.pendingRooms[room]
	return settlement == nil || settlement.state != collaborationStorageStatusError
}

func (owner *ygoPersistenceSettlementOwner) status(room string) collaborationStorageStatusResponse {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	settlement := owner.pendingRooms[room]
	if settlement == nil {
		return collaborationStorageStatusResponse{
			Status: collaborationStorageStatusHealthy, AutomaticRetry: true,
		}
	}
	return collaborationStorageStatusResponse{
		Status: settlement.state, DiagnosticReference: settlement.diagnosticReference,
		Generation: settlement.generation, AutomaticRetry: true,
	}
}

func (owner *ygoPersistenceSettlementOwner) metrics() ygoPersistenceSettlementMetrics {
	owner.mu.Lock()
	defer owner.mu.Unlock()
	failedRooms := 0
	for _, settlement := range owner.pendingRooms {
		if settlement.state == collaborationStorageStatusError {
			failedRooms++
		}
	}
	return ygoPersistenceSettlementMetrics{
		WorkerStarts: owner.workerStarts.Load(), RetryTurns: owner.retryTurns.Load(),
		Wakeups: owner.wakeups.Load(), IsolationAttempts: owner.isolationAttempts.Load(),
		PeakPendingBytes: owner.peakPendingBytes, PeakPendingRooms: owner.peakPendingRooms,
		PendingBytes: owner.pendingBytes, FailedRooms: failedRooms,
	}
}

func logYgoSettlementDiagnostic(app core.App, reference string, causeCode string, cause error) {
	if app == nil {
		return
	}
	attributes := []any{
		"diagnosticReference", reference,
		"code", errorCodeYgoPersistence,
		"operation", "ygo.persistence.settle",
		"stage", "store-update",
		"status", http.StatusServiceUnavailable,
		"causeCode", causeCode,
		"sourcePosition", diagnosticSourcePosition(1),
		"causeClass", fmt.Sprintf("%T", cause),
	}
	app.Logger().Error("leafen realtime persistence failed", attributes...)
	productionDiagnosticLogger.Error("leafen realtime persistence failed", attributes...)
}
