package websocket_test

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reearth/ygo/crdt"
	ygws "github.com/reearth/ygo/provider/websocket"
)

// AwarenessView shows its peers the room's awareness as it says — as they come
// in, in answer to one that asks, and as a state changes —, every other peer
// the states as they are, and is asked once for a change however many see it.
func TestLeafenAwarenessView(t *testing.T) {
	asked := atomic.Int64{}
	view := &ygws.AwarenessView{State: func(room string, state []byte) []byte {
		asked.Add(1)
		if room != "room" || strings.Contains(string(state), "left out") {
			return []byte{}
		}
		return []byte(`{"seen":"by a guest"}`)
	}}
	srv := ygws.NewServer()
	srv.Authorize = func(r *http.Request) (ygws.ConnectionConfig, bool) {
		if r.Header.Get("X-Guest") == "" {
			return ygws.ConnectionConfig{AwarenessState: func([]byte) []byte { return []byte(`{"name":"Dana"}`) }}, true
		}
		return ygws.ConnectionConfig{AwarenessView: view}, true
	}
	ts, guest := leafenServe(t, srv), http.Header{"X-Guest": {"1"}}
	person := dial(t, ts, "room")
	drainHandshake(t, person, crdt.New())
	first := leafenDial(t, ts, "room", guest)
	drainHandshake(t, first, crdt.New())
	second := leafenDial(t, ts, "room", guest)
	drainHandshake(t, second, crdt.New())
	other := dial(t, ts, "room")
	drainHandshake(t, other, crdt.New())

	before := asked.Load()
	sendAwareness(t, person, makeAwareness(42))
	for conn, want := range map[*gws.Conn]string{first: `{"seen":"by a guest"}`, second: `{"seen":"by a guest"}`, other: `{"name":"Dana"}`} {
		outer, payload := readOne(t, conn, 2*time.Second)
		require.Equal(t, uint64(1), outer, "an awareness frame")
		assert.Equal(t, want, awarenessStates(t, payload)[42])
	}
	assert.Equal(t, before+1, asked.Load(), "one frame of a change for all the peers of a view")

	// One who comes later is shown who is there the same way: in what is sent as they come in.
	late := leafenDial(t, ts, "room", guest)
	require.NoError(t, late.SetReadDeadline(time.Now().Add(2*time.Second)))
	for {
		_, frame, err := late.ReadMessage()
		require.NoError(t, err)
		assert.NotContains(t, string(frame), "Dana")
		if strings.Contains(string(frame), "by a guest") {
			break
		}
	}
}
