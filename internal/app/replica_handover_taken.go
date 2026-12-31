package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a server took before it hands over to its standby. The answer that
// says up to where the replica holds its changes is true only once all of
// them are in its databases, and two kinds aren't as it stops taking more: a
// request that began before, and what a document open for many holds in memory
// to write a moment later. Pages' rooms wait two seconds for the next key; the
// answer was given a second after the stop, so the last words typed went into
// the old server's database just after the standby had been told where it ends,
// and nobody heard of them again. Everything a service keeps the same way — a
// canvas, an app's kept room, the drive's record of what happened — was lost
// so too. So the answer waits for both here, in one place: the changes under
// way, then what every part of the server holds (storeTaken).

// handoverChangesWait is how long the changes under way have to end by
// themselves; one that takes longer — a large file on a slow line — is ended,
// its sender told that it failed, not that it is kept.
const handoverChangesWait = 8 * time.Second

var errHandingOver = errors.New("this server switches to its standby")

// changesUnderWay are the changes the server is taking now.
type changesUnderWay struct {
	mu    sync.Mutex
	going map[*changeUnderWay]struct{}
}

type changeUnderWay struct {
	end context.CancelCauseFunc
	// unread has a change that still reads what is sent stop reading.
	unread func()
}

// begin counts a change until over is called. It counts before the change
// asks whether the server takes any: one let through is always waited for.
func (changes *changesUnderWay) begin(event *core.RequestEvent) (over func()) {
	ctx, end := context.WithCancelCause(event.Request.Context())
	event.Request = event.Request.WithContext(ctx)
	response := event.Response
	change := &changeUnderWay{end: end, unread: func() {
		_ = http.NewResponseController(response).SetReadDeadline(time.Now())
	}}
	changes.mu.Lock()
	if changes.going == nil {
		changes.going = map[*changeUnderWay]struct{}{}
	}
	changes.going[change] = struct{}{}
	changes.mu.Unlock()
	return func() {
		changes.mu.Lock()
		delete(changes.going, change)
		changes.mu.Unlock()
		end(nil)
	}
}

// left is how many still go; with ended, each of them is told to end.
func (changes *changesUnderWay) left(ended bool) int {
	changes.mu.Lock()
	defer changes.mu.Unlock()
	if ended {
		for change := range changes.going {
			change.end(errHandingOver)
			change.unread()
		}
	}
	return len(changes.going)
}

// changesUnderWayOf is where the server's changes are counted, nil in one with
// no replication of its own to hand over.
func changesUnderWayOf(app core.App) *changesUnderWay {
	if runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner); ok {
		return &runner.changes
	}
	return nil
}

// takenStored is whether all this server took is in its databases, since the
// pause that began at session.handingOver: asked again each turn until it is.
// What can't be stored leaves the standby without an answer, and this server
// goes on once the asking ends.
func (session *replicationSession) takenStored(ctx context.Context, now time.Time) bool {
	if !session.takenAt.IsZero() {
		return true
	}
	logger := session.runner.app.Logger()
	if left := session.runner.changes.left(now.Sub(session.handingOver) >= handoverChangesWait); left > 0 {
		logger.Info("replica: the switch waits for changes under way", "changes", left)
		return false
	}
	storing, end := context.WithTimeout(ctx, replicaSendingSaid)
	defer end()
	if err := storeTaken(storing, session.runner.app); err != nil {
		if ctx.Err() == nil {
			logger.Warn("replica: what this server took isn't all stored; it doesn’t let the standby go on without it", "error", err)
		}
		return false
	}
	session.takenAt = time.Now()
	return true
}

// settleTaken is takenStored for a server whose data goes to another at once,
// not at a standby's asking (server_move_out.go): it waits for the changes
// under way, and has all this server took in its databases as it answers.
func settleTaken(ctx context.Context, app core.App) error {
	waiting, end := context.WithTimeout(ctx, 4*handoverChangesWait)
	defer end()
	if changes := changesUnderWayOf(app); changes != nil {
		for began := time.Now(); changes.left(time.Since(began) >= handoverChangesWait) > 0; {
			if !waited(waiting, 100*time.Millisecond) {
				return fmt.Errorf("changes still under way: %w", waiting.Err())
			}
		}
	}
	return storeTaken(waiting, app)
}

// storeTaken writes to the server's databases what it took and holds in memory
// to write in a moment: the pages' open rooms', and each service's own
// (Service.StoreTaken).
func storeTaken(ctx context.Context, app core.App) error {
	var failed error
	if rooms, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization); ok && rooms.server != nil {
		if left := rooms.server.FlushRooms(ctx); len(left) > 0 {
			failed = fmt.Errorf("%d pages' rooms weren't stored", len(left))
		}
	}
	seen := map[string]bool{}
	for _, service := range servicesOn() {
		if service.StoreTaken == nil || seen[service.Name] {
			continue
		}
		seen[service.Name] = true
		if err := guardedError(app, "storing what "+service.Name+" took", func() error { return service.StoreTaken(ctx) }); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", service.Name, err))
		}
	}
	return failed
}
