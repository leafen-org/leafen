package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	notificationEmailRunnerStoreKey  = "leafenNotificationEmailRunner"
	notificationEmailTurnDelay       = time.Millisecond
	notificationEmailFailureDelay    = time.Minute
	notificationEmailMaintenanceWait = time.Hour
)

type notificationEmailTurn struct {
	HasMore bool
	NextDue int64
}

// notificationEmailRunner sends due notification emails, one batch per
// person (internal/delivery's mail outbox), page invitations to addresses
// without an account and managed users' notices, and forgets settled ones
// after the retention period.
type notificationEmailRunner struct {
	app  core.App
	wake chan struct{}

	runMu  sync.Mutex
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func newNotificationEmailRunner(app core.App) *notificationEmailRunner {
	return &notificationEmailRunner{app: app, wake: make(chan struct{}, 1)}
}

func (runner *notificationEmailRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel = cancel
	runner.done = make(chan struct{})
	go runGuardedLoop(ctx, runner.app, "notification email runner", runner.done, runner.run)
}

func (runner *notificationEmailRunner) Shutdown(ctx context.Context) error {
	runner.mu.Lock()
	cancel := runner.cancel
	done := runner.done
	runner.cancel = nil
	runner.done = nil
	runner.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%s: %w", errorCodeEmailDeliveryFailed, ctx.Err())
	}
}

func (runner *notificationEmailRunner) notify() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

func (runner *notificationEmailRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		// Its work waits while the server holds it (server_work_held.go).
		if !waitWhileServerWorkHeld(ctx, runner.app) {
			return
		}
		now := time.Now().UTC()
		turn, err := runner.runTurn(ctx, now)
		wait := notificationEmailMaintenanceWait
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			// The database busy, the turn left its mail queued and comes back
			// soon (runner_turn_wait.go).
			wait = notificationEmailFailureDelay
			if logRunnerTurnWait(runner.app, "notification.email.send", err) {
				wait = runnerTurnBusyDelay
			} else {
				logNotificationEmailFailure(runner.app, "runner-turn", err)
			}
		} else if turn.HasMore {
			wait = notificationEmailTurnDelay
		} else if turn.NextDue >= 0 {
			wait = min(wait, max(time.Duration(turn.NextDue-now.UnixMilli())*time.Millisecond, notificationEmailTurnDelay))
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-runner.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// runTurn takes a turn of the documents' activity mail outbox, which sends
// their mail to addresses in the same turn (sendDueAddressEmails).
func (runner *notificationEmailRunner) runTurn(ctx context.Context, now time.Time) (notificationEmailTurn, error) {
	runner.runMu.Lock()
	defer runner.runMu.Unlock()
	turn, err := documentsDeliveryOf(runner.app).mail.Turn(ctx, now)
	return notificationEmailTurn{HasMore: turn.More, NextDue: turn.Next}, err
}

// sendDueAddressEmails sends the documents' due mail to addresses rather
// than people's inboxes — page invitations to addresses without an account,
// workspace invitations and adds, managed users' notices — and is when the
// next of it falls due, -1 for none.
func sendDueAddressEmails(ctx context.Context, app core.App, now time.Time) (int64, error) {
	if err := letGoOfTriedInvitations(ctx, app); err != nil {
		return -1, err
	}
	turnErrors := []error{}
	// Those whose turn it is leave the line first (invitation_mail_line.go).
	// A defect in one kind's holds back no other's (panic_guard.go).
	for _, send := range []func(context.Context, core.App, time.Time) error{
		keepInviteMailLine, sendDuePageInviteEmails, sendDueWorkspaceInvitationEmails,
		sendDueWorkspaceMemberAddedEmails, sendDueManagedUserNotices,
	} {
		if err := guardedError(app, "address mail", func() error { return send(ctx, app, now) }); err != nil {
			turnErrors = append(turnErrors, err)
		}
	}
	next := int64(-1)
	for _, due := range []func(context.Context, core.App) (int64, error){
		nextPageInviteEmailDue, nextWorkspaceInvitationEmailDue, nextWorkspaceMemberAddedEmailDue, nextManagedUserNoticeDue,
	} {
		at, err := due(ctx, app)
		if err != nil {
			turnErrors = append(turnErrors, err)
		}
		if at >= 0 && (next < 0 || at < next) {
			next = at
		}
	}
	return next, errors.Join(turnErrors...)
}

func notifyNotificationEmailRunnerAfterCommit(app core.App) {
	notify := func() {
		runner, ok := app.Store().Get(notificationEmailRunnerStoreKey).(*notificationEmailRunner)
		if ok {
			runner.notify()
		}
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				notify()
			}
			return nil
		})
		return
	}
	notify()
}
