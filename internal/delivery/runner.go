package delivery

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// runnerMaintenanceWait is the longest a runner sleeps with nothing due.
	runnerMaintenanceWait = time.Hour
	// runnerFailureDelay is how soon a runner comes back after a turn failed.
	runnerFailureDelay = time.Minute
	runnerTurnDelay    = time.Millisecond
	// runnerHeldLook is how often a runner whose server holds its work looks
	// whether it may go on.
	runnerHeldLook = 2 * time.Second
)

// runner takes an outbox's turns: again at once while a turn left more due,
// when the next item falls due, when woken, and an hour on at most. A turn
// that found the store busy comes back soon and records only that it waited.
type runner struct {
	operation, stage string
	turn             func(ctx context.Context, now time.Time) (Turn, error)
	log              Log
	held             func() bool
	wake             chan struct{}
	// back has what the outbox holds go on by a clock put back, once putBack says one was (clock_back.go).
	back    func(ctx context.Context, now time.Time) error
	putBack atomic.Bool
	// life is when it may send (RunWhile), nil for as long as the server runs.
	life Life

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// Start starts the runner, once.
func (runner *runner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel = cancel
	runner.done = make(chan struct{})
	go runner.run(ctx, runner.done)
}

// Shutdown stops the runner, waiting for its turn under way until ctx ends.
func (runner *runner) Shutdown(ctx context.Context) error {
	runner.mu.Lock()
	cancel, done := runner.cancel, runner.done
	runner.cancel, runner.done = nil, nil
	runner.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%s runner shutdown: %w", runner.operation, ctx.Err())
	}
}

// Wake has the runner take a turn now.
func (runner *runner) Wake() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

// ended says whether a runner's life is over and its last turn done, and it
// has no more to do.
func ended(runner *runner) bool {
	if runner.life == nil {
		return false
	}
	select {
	case <-runner.life.Stopping():
	default:
		return false
	}
	runner.mu.Lock()
	done := runner.done
	runner.mu.Unlock()
	if done == nil {
		return true
	}
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func (runner *runner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	var stopping <-chan struct{}
	if runner.life != nil {
		stopping = runner.life.Stopping()
		select {
		case <-runner.life.Begun():
		case <-stopping:
			return
		case <-ctx.Done():
			return
		}
	}
	for {
		select {
		case <-stopping:
			return
		default:
		}
		// What is due waits while the server holds its work (Config.Held).
		if runner.held != nil && runner.held() {
			timer := time.NewTimer(runnerHeldLook)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-stopping:
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		now := time.Now().UTC()
		turn, err := runner.guardedTurn(ctx, now)
		wait := runnerMaintenanceWait
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			wait = runnerFailureDelay
			if runner.log.Waited(runner.operation, err) {
				wait = runner.log.BusyWait
			} else {
				runner.log.Failed(runner.operation, runner.stage, err)
			}
		} else if turn.More {
			wait = runnerTurnDelay
		} else if turn.Next >= 0 {
			wait = min(wait, max(time.Duration(turn.Next-now.UnixMilli())*time.Millisecond, runnerTurnDelay))
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-stopping:
			timer.Stop()
			return
		case <-runner.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// guardedTurn takes a turn under the log's guard: a defect in it is the
// turn's error, and the runner comes back as after any failed turn.
func (runner *runner) guardedTurn(ctx context.Context, now time.Time) (turn Turn, err error) {
	taken := func() (err error) {
		if err = runner.goOnBack(ctx, now); err == nil {
			turn, err = runner.turn(ctx, now)
		}
		return err
	}
	if runner.log.Guard == nil {
		err = taken()
		return turn, err
	}
	err = runner.log.Guard(runner.operation+" turn", taken)
	return turn, err
}
