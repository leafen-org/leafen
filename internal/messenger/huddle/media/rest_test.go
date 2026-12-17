package media

import (
	"context"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"github.com/livekit/protocol/livekit"

	"leafen.org/leafen/internal/mediadoor"
)

// TestRest has LiveKit's door close a little after its last room is gone and
// LiveKit stop a while after, not while there is one or someone was just given
// a place, and begin again for the next huddle; it logs what it holds meanwhile and how long one waits.
func TestRest(t *testing.T) {
	server := New()
	server.shut, server.rest, server.look = 300*time.Millisecond, 1200*time.Millisecond, 50*time.Millisecond
	held := func() (float64, int) {
		debug.FreeOSMemory()
		said := runtime.MemStats{}
		runtime.ReadMemStats(&said)
		return float64(said.HeapInuse+said.StackInuse) / (1 << 20), runtime.NumGoroutine()
	}
	join := func(room string) time.Duration {
		t.Helper()
		began := time.Now()
		if _, err := server.Join(room, "U1", "Ada", "http://127.0.0.1:1"); err != nil {
			t.Fatal(err)
		}
		return time.Since(began)
	}
	soon := func(what func() bool) bool {
		for until := time.Now().Add(6 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
			if what() {
				return true
			}
		}
		return false
	}
	memory, goroutines := held()
	t.Logf("before: %.0f MiB, %d goroutines", memory, goroutines)
	for turn := range 3 {
		waited := join("R1")
		run := server.now()
		ctx, err := run.asAdministrator(t.Context(), "R1")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := run.rooms.CreateRoom(ctx, &livekit.CreateRoomRequest{Name: "R1"}); err != nil {
			t.Fatal(err)
		}
		resting, going := held()
		time.Sleep(1500 * time.Millisecond)
		if !mediadoor.Kept() || server.now() != run {
			t.Fatal("it stopped with a room")
		}
		server.End(context.Background(), "R1")
		if !soon(func() bool { return !mediadoor.Kept() }) || server.now() != run {
			t.Fatal("its door stays open, or it stopped at once")
		}
		again := join("R1")
		if !mediadoor.Kept() || server.now() != run {
			t.Fatal("its door isn't opened again")
		}
		if !soon(func() bool { return server.now() == nil }) || !soon(func() bool { return !mediadoor.Kept() }) {
			t.Fatal("it never stops")
		}
		time.Sleep(700 * time.Millisecond)
		after, left := held()
		t.Logf("huddle %d: waited %v (%v while it goes), holds %.0f MiB and %d goroutines, after it %.0f MiB and %d", turn+1, waited, again, resting, going, after, left)
	}
}
