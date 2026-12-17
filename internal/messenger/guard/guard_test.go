package guard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// A panic ends the work, not the test's process; a loop that panics starts
// again after its rest and ends once it returns.
func TestGuard(t *testing.T) {
	if Run("synthetic", func() { panic("synthetic defect") }) {
		t.Fatal("a panic said as an ending without one")
	}
	if !Run("synthetic", func() {}) {
		t.Fatal("work ending well said as panicking")
	}
	firstRest, mostRest = time.Millisecond, 4*time.Millisecond
	runs := 0
	done := make(chan struct{})
	go func() {
		Loop("synthetic loop", func() {
			runs++
			if runs < 3 {
				panic("synthetic defect")
			}
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the loop didn't start again")
	}
	if runs != 3 {
		t.Fatalf("runs: %d", runs)
	}
}

// What failed is told once a minute a place, with how many weren't; someone
// leaving before their answer is no failure.
func TestFailed(t *testing.T) {
	var log bytes.Buffer
	before := Logged
	Logged = func() *slog.Logger { return slog.New(slog.NewTextHandler(&log, nil)) }
	t.Cleanup(func() { Logged = before })
	Failed("synthetic left", fmt.Errorf("reading: %w", context.Canceled))
	Failed("synthetic none", nil)
	if log.Len() != 0 {
		t.Fatalf("told: %s", log.String())
	}
	for range 3 {
		Failed("synthetic place", errors.New("the disk is full"))
	}
	Failed("another place", errors.New("the disk is full"))
	if said := log.String(); strings.Count(said, "the disk is full") != 2 || !strings.Contains(said, "synthetic place") {
		t.Fatalf("told: %s", said)
	}
	told.Lock()
	told.at["synthetic place"] = time.Now().Add(-2 * quiet)
	told.Unlock()
	log.Reset()
	Failed("synthetic place", errors.New("the disk is full"))
	if said := log.String(); !strings.Contains(said, "untold=2") {
		t.Fatalf("told after a minute: %s", said)
	}
}
