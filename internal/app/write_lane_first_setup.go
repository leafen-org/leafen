package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// The first setup comes first. Its claim makes the first administrator,
// their first workspace and their sign-in, and its one answer is the only
// copy of that sign-in; while it is under way, work in the background waits
// before its next write until it is answered — the server has no one else to
// serve yet. People's edits otherwise hold the work behind them back a
// moment at most (writeLaneYieldMax), so that it keeps its share of the
// write connection; for the claim that moment was not enough: on a slow
// computer the start's own work, woken by the setup screen's calls and by
// the claim's first writes — a share graph's upkeep, the visibility
// projection, reminders, the new workspace's People — took the one write
// connection between the claim's writes, turn after turn, and the claim was
// answered after 34 s, its first workspace's page refused as busy
// (2026-12-14, Windows without a graphics card).
//
// Only a claim the server let in counts — the first administrator being
// made on a server not set up yet (claimAdministrator), from once its body is
// read and its setup code taken — and one at a time: any request to the
// claim's address, on a server set up long ago too, its body sent a byte at
// a time for the five minutes the server reads one, or one claim after
// another, would otherwise keep the server's work behind waiting without end.
// The wait ends at writeLaneFirstSetupYieldMax, as long as the setup screen
// waits for the claim's answer (apiTransport.ts), so a claim that hangs
// keeps nothing waiting past the screen's own patience.

const writeLaneFirstSetupYieldMax = 2 * time.Minute

// firstSetupLane says whether the first setup's claim is under way.
type firstSetupLane struct {
	underWay atomic.Bool
	mu       sync.Mutex
	answered chan struct{} // closed while none is under way
}

var firstSetup = newFirstSetupLane()

func newFirstSetupLane() *firstSetupLane {
	answered := make(chan struct{})
	close(answered)
	return &firstSetupLane{answered: answered}
}

// begin counts a claim let in as under way until end is called; one begun
// while another is under way isn't counted (its end does nothing).
func (lane *firstSetupLane) begin() (end func()) {
	lane.mu.Lock()
	defer lane.mu.Unlock()
	if lane.underWay.Load() {
		return func() {}
	}
	lane.underWay.Store(true)
	answered := make(chan struct{})
	lane.answered = answered
	var once sync.Once
	return func() {
		once.Do(func() {
			lane.mu.Lock()
			lane.underWay.Store(false)
			close(answered)
			lane.mu.Unlock()
		})
	}
}

// wait waits while a claim is under way: until none is, ctx ends, or
// writeLaneFirstSetupYieldMax.
func (lane *firstSetupLane) wait(ctx context.Context) {
	if !lane.underWay.Load() {
		return
	}
	lane.mu.Lock()
	answered := lane.answered
	lane.mu.Unlock()
	timer := time.NewTimer(writeLaneFirstSetupYieldMax)
	defer timer.Stop()
	select {
	case <-answered:
	case <-timer.C:
	case <-ctx.Done():
	}
}

// waitForFirstSetup has work in the background that doesn't wait for every
// edit of people's — the sharing changes' effects, the work a request leaves
// to do after it — wait for the first setup's claim before its next write:
// held back by each edit, it would fall behind on a busy server, but the
// claim has the server to itself. The built-in apps a new server installs
// wait for it as they step aside for people's requests (requests_first.go).
func waitForFirstSetup(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	firstSetup.wait(ctx)
}
