package websocket_test

// A join on its way into a room — the room looked up, the peer not yet
// registered — while the room's last peer leaves or the room is closed.
// (Leafen fork, LEAFEN_UPSTREAM.md.)

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reearth/ygo/crdt"
	ygws "github.com/reearth/ygo/provider/websocket"
	ygsync "github.com/reearth/ygo/sync"
)

// joinHold holds one request inside its WebSocket upgrade, which the server
// starts after it looked the room up and finishes before it registers the
// peer: entered closes once the request is there, release lets it go on (or
// fails its upgrade with the error sent), and served closes once the
// server's handler returned.
type joinHold struct {
	entered chan struct{}
	release chan error
	served  chan struct{}
}

func newJoinHold(t *testing.T) *joinHold {
	hold := &joinHold{entered: make(chan struct{}), release: make(chan error, 1), served: make(chan struct{})}
	t.Cleanup(func() {
		select {
		case hold.release <- nil:
		default:
		}
	})
	return hold
}

type heldWriter struct {
	http.ResponseWriter
	hold *joinHold
}

func (w heldWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	close(w.hold.entered)
	if err := <-w.hold.release; err != nil {
		return nil, nil, err
	}
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

// joinHoldServe serves srv; the next request after a hold is sent on the
// returned channel is held by it.
func joinHoldServe(t *testing.T, srv *ygws.Server) (*httptest.Server, chan<- *joinHold) {
	t.Helper()
	holds := make(chan *joinHold, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case hold := <-holds:
			defer close(hold.served)
			srv.ServeHTTP(heldWriter{ResponseWriter: w, hold: hold}, r)
		default:
			srv.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	return ts, holds
}

type dialed struct {
	conn *gws.Conn
	err  error
}

func dialInBackground(t *testing.T, ts *httptest.Server, room string) <-chan dialed {
	t.Helper()
	out := make(chan dialed, 1)
	go func() {
		conn, resp, err := gws.DefaultDialer.Dial(wsURL(ts, room), nil)
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		out <- dialed{conn: conn, err: err}
	}()
	return out
}

// waitOn bounds a wait for something the test itself sets going; the order of
// events comes from the channels, not from the bound.
func waitOn[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timed out waiting: "+what)
	}
	var zero T
	return zero
}

func joinedPeer(t *testing.T, joined <-chan dialed) *gws.Conn {
	t.Helper()
	got := waitOn(t, joined, "the join's handshake")
	require.NoError(t, got.err)
	t.Cleanup(func() { _ = got.conn.Close() })
	return got.conn
}

// writtenPeer opens the room's first peer and has the room take "kept" from it.
func writtenPeer(t *testing.T, ts *httptest.Server) *gws.Conn {
	t.Helper()
	conn := dial(t, ts, "room")
	drainHandshake(t, conn, crdt.New())
	sendSync(t, conn, ygsync.EncodeUpdate(makeUpdate(t, "kept")))
	settle(t, conn)
	return conn
}

func TestLeafenJoinWhileRoomEmpties(t *testing.T) {
	// The room's last peer leaves while a join is on its way in: the room
	// stays for the join, which is let in, and finds what the room held.
	t.Run("last peer leaves", func(t *testing.T) {
		left := make(chan struct{}, 1)
		srv := ygws.NewServer()
		srv.OnLastPeer = func(context.Context, string) { left <- struct{}{} }
		ts, holds := joinHoldServe(t, srv)
		first := writtenPeer(t, ts)

		hold := newJoinHold(t)
		holds <- hold
		joined := dialInBackground(t, ts, "room")
		waitOn(t, hold.entered, "the join looked the room up")
		require.NoError(t, first.Close())
		waitOn(t, left, "the room's last peer left")
		hold.release <- nil

		doc := crdt.New()
		drainHandshake(t, joinedPeer(t, joined), doc)
		assert.Equal(t, "kept", doc.GetText("t").ToString(), "the join is in the room its last peer left")
	})

	// The room is closed while a join is on its way in: the join, let in under
	// what its person could do before the close, is closed, not let into the
	// room there is next. It comes back and is asked again.
	t.Run("room closes", func(t *testing.T) {
		srv := ygws.NewServerWithPersistence(ygws.NewMemoryPersistence())
		ts, holds := joinHoldServe(t, srv)
		writtenPeer(t, ts)

		hold := newJoinHold(t)
		holds <- hold
		joined := dialInBackground(t, ts, "room")
		waitOn(t, hold.entered, "the join looked the room up")
		require.NoError(t, srv.CloseRoom("room", true))
		hold.release <- nil

		conn := joinedPeer(t, joined)
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, _, err := conn.ReadMessage()
		require.Error(t, err, "the join is closed")
		var slow interface{ Timeout() bool }
		require.False(t, errors.As(err, &slow) && slow.Timeout(), "closed, not left waiting")
		waitOn(t, hold.served, "the join ended")
		assert.Nil(t, srv.GetDoc("room"), "the join made no room of its own")

		doc := crdt.New()
		drainHandshake(t, dial(t, ts, "room"), doc)
		assert.Equal(t, "kept", doc.GetText("t").ToString(), "coming back, it finds what the closed room stored")
	})

	// The join gives up before its peer registers, after the room's last peer
	// left it the room: the room goes, as when its last peer leaves.
	t.Run("join gives up", func(t *testing.T) {
		left := make(chan struct{}, 1)
		unloaded := make(chan struct{}, 1)
		srv := ygws.NewServer()
		srv.OnLastPeer = func(context.Context, string) { left <- struct{}{} }
		srv.OnUnloadDocument = func(context.Context, string) { unloaded <- struct{}{} }
		ts, holds := joinHoldServe(t, srv)
		first := writtenPeer(t, ts)

		hold := newJoinHold(t)
		holds <- hold
		joined := dialInBackground(t, ts, "room")
		waitOn(t, hold.entered, "the join looked the room up")
		require.NoError(t, first.Close())
		waitOn(t, left, "the room's last peer left")
		hold.release <- errors.New("upgrade given up")
		waitOn(t, hold.served, "the join ended")

		require.Error(t, waitOn(t, joined, "the join's answer").err)
		waitOn(t, unloaded, "the room unloaded")
		assert.Nil(t, srv.GetDoc("room"), "no room stays with no one in it")
	})
}
