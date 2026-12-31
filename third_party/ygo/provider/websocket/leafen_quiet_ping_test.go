package websocket_test

// Tests of the ping a peer sent nothing for a while gets (quiet_ping.go).

import (
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ygws "github.com/reearth/ygo/provider/websocket"
)

// pingsOf counts the pings a peer that says nothing gets in a while, and how
// often the room's frames came to it.
func pingsOf(t *testing.T, srv *ygws.Server, during time.Duration, meanwhile func()) int64 {
	t.Helper()
	ts := httptest.NewServer(srv)
	defer ts.Close()
	conn, _, err := gws.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/room", nil)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	var pings atomic.Int64
	conn.SetPingHandler(func(string) error { pings.Add(1); return nil })
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	end := time.After(during)
	for {
		select {
		case <-end:
			return pings.Load()
		case <-time.After(20 * time.Millisecond):
			if meanwhile != nil {
				meanwhile()
			}
		}
	}
}

func TestLeafen_PeerSentNothingForAWhileIsPinged(t *testing.T) {
	srv := ygws.NewServer()
	srv.QuietPing = 100 * time.Millisecond
	assert.GreaterOrEqual(t, pingsOf(t, srv, time.Second, nil), int64(5))
}

func TestLeafen_PeerSentFramesIsNotPinged(t *testing.T) {
	srv := ygws.NewServer()
	srv.QuietPing = 500 * time.Millisecond
	said := func() { srv.BroadcastStateless("room", "still here") }
	assert.Zero(t, pingsOf(t, srv, 1500*time.Millisecond, said))
}

func TestLeafen_NegativeQuietPingPingsNone(t *testing.T) {
	srv := ygws.NewServer()
	srv.QuietPing = -1
	assert.Zero(t, pingsOf(t, srv, 300*time.Millisecond, nil))
}
