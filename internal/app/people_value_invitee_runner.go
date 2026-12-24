package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone invited becomes the person they are once their account proves the
// address (people_value_invitees.go), the invited person being the one who
// joins: the runner turns all of the workspace that names the invitee into
// the account — person values and filters, mentions, to-dos, buttons and
// automations, formulas, boards' orders, templates and comments
// (people_named_here.go) — a page at a time. It is no one's act: the invitee
// reads as the account from the moment it proves the address, in the app and
// to a token (people_value_invitees.go, notion_database_row_page_people.go),
// so turning them changes nothing anyone reads, and no one edited the pages.
// It is Leafen's own upkeep under the workspace owner's authority, as
// People's is (contentGraphMutationHooks.LeafenOwn): no notice, no
// automation, the rows', blocks' and views' edit stamps kept, its version
// Leafen's, no line in the workspace's updates, no page interaction and no
// event for a webhook or an app (2026-11-17: each page it turned was kept as
// the owner's edit — a page interaction, versions by the owner, and a
// page.properties_updated by the owner delivered to the workspace's
// webhook). An account that proves an address wakes the runner
// (admitVerifiedEmailInvitations); it also looks once a minute while any
// invitee waits, for an address proven in a way that didn't.
//
// Everyone of a workspace who can be turned is turned in one going over of
// it (people_value_invitee_turning.go).

const (
	peopleValueInviteeRunnerStoreKey = "leafenPeopleValueInviteeRunner"
	peopleValueInviteeWaitingPoll    = time.Minute
	peopleValueInviteeFailureDelay   = 5 * time.Second
)

type peopleValueInviteeRunner struct {
	app  core.App
	ygo  *pocketBaseYgoPersistence
	wake chan struct{}
	// turning is the workspace gone over now, which only the runner's own
	// turns read and write.
	turning *peopleValueInviteeTurning
	// rests are the invitees waiting for a page that failed, pageRests those
	// pages (runner_item_rests.go).
	rests, pageRests *itemRests

	// lookedAtWaits says the waits standing as the server started are in
	// settling (people_rule_wait_settling.go).
	lookedAtWaits bool

	mu       sync.Mutex
	cancel   context.CancelFunc
	done     chan struct{}
	settling map[string]bool
	// nameMoved says a workspace moved here has people to name again.
	nameMoved bool
}

func newPeopleValueInviteeRunner(app core.App, ygo *pocketBaseYgoPersistence) *peopleValueInviteeRunner {
	return &peopleValueInviteeRunner{
		app: app, ygo: ygo, wake: make(chan struct{}, 1),
		rests:     runnerItemRests(app, "people value invitees", peopleValueInviteeFailureDelay),
		pageRests: runnerItemRests(app, "people value invitee pages", peopleValueInviteeFailureDelay),
	}
}

func (runner *peopleValueInviteeRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel, runner.done = cancel, make(chan struct{})
	go runGuardedLoop(ctx, runner.app, "people value invitee runner", runner.done, runner.run)
}

func (runner *peopleValueInviteeRunner) Shutdown(ctx context.Context) error {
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
		return fmt.Errorf("people value invitee shutdown: %w", ctx.Err())
	}
}

func (runner *peopleValueInviteeRunner) notify() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

// notifyPeopleValueInviteeRunner wakes the runner, after the transaction
// commits when there is one.
func notifyPeopleValueInviteeRunner(app core.App) {
	tellPeopleValueInviteeRunner(app, (*peopleValueInviteeRunner).notify)
}

func tellPeopleValueInviteeRunner(app core.App, say func(*peopleValueInviteeRunner)) {
	tell := func() {
		if runner, ok := app.Store().Get(peopleValueInviteeRunnerStoreKey).(*peopleValueInviteeRunner); ok {
			say(runner)
		}
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				tell()
			}
			return nil
		})
		return
	}
	tell()
}

func (runner *peopleValueInviteeRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	failures := 0
	for {
		wait, err := runner.runTurn(ctx)
		if err == nil {
			failures = 0
		} else {
			if ctx.Err() != nil {
				return
			}
			logRunnerTurnError(runner.app, errorCodeJobRunnerFailed, "people-value-invitee", err)
			wait = min(peopleValueInviteeFailureDelay<<min(failures, 6), 5*time.Minute)
			failures++
		}
		if wait == 0 {
			continue
		}
		var timer <-chan time.Time
		if wait > 0 {
			timer = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-runner.wake:
		case <-timer:
		}
	}
}
