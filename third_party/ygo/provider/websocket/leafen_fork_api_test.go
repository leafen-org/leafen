package websocket_test

// Tests of what Leafen's fork adds to the WebSocket server
// (LEAFEN_UPSTREAM.md), through its public API and the wire a peer sees.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reearth/ygo/awareness"
	"github.com/reearth/ygo/cluster"
	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ygws "github.com/reearth/ygo/provider/websocket"
	ygsync "github.com/reearth/ygo/sync"
)

// leafenStore keeps what the room's persistence stores, one-by-one or in
// attributed batches.
type leafenStore struct {
	mu      sync.Mutex
	stored  [][]byte
	changes []crdt.TextChange
}

func (s *leafenStore) LoadDoc(string) ([]byte, error) { return nil, nil }

func (s *leafenStore) StoreUpdate(_ string, update []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stored = append(s.stored, append([]byte(nil), update...))
	return nil
}

func (s *leafenStore) StoreUpdateBatchContext(_ context.Context, _ string, updates []ygws.PersistenceUpdate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, update := range updates {
		s.stored = append(s.stored, append([]byte(nil), update.Update...))
		s.changes = append(s.changes, update.TextChanges...)
	}
	return nil
}

func (s *leafenStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.stored)
}

// text reads the text "t" of everything the store holds.
func (s *leafenStore) text(t *testing.T) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc := crdt.New()
	for _, update := range s.stored {
		require.NoError(t, crdt.ApplyUpdateV1(doc, update, nil))
	}
	return doc.GetText("t").ToString()
}

func (s *leafenStore) textChanges() []crdt.TextChange {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]crdt.TextChange(nil), s.changes...)
}

// leafenServe serves srv for the test and shuts it down after.
func leafenServe(t *testing.T, srv *ygws.Server) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	return ts
}

// leafenDial opens a peer with the given request headers.
func leafenDial(t *testing.T, ts *httptest.Server, room string, header http.Header) *gws.Conn {
	t.Helper()
	conn, _, err := gws.DefaultDialer.Dial(wsURL(ts, room), header)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// roomText reads the room document's text "t".
func roomText(srv *ygws.Server, room string) string {
	doc := srv.GetDoc(room)
	if doc == nil {
		return ""
	}
	return doc.GetText("t").ToString()
}

// settle has the server answer a ping, which it does only after every frame
// conn sent before, and passes over what comes ahead of the answer.
func settle(t *testing.T, conn *gws.Conn) {
	t.Helper()
	require.NoError(t, conn.WriteMessage(gws.BinaryMessage, encoding.EncodeBytes(func(enc *encoding.Encoder) {
		enc.WriteVarUint(tagPing)
	})))
	for {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, data, err := conn.ReadMessage()
		_ = conn.SetReadDeadline(time.Time{})
		require.NoError(t, err)
		if tag, err := encoding.NewDecoder(data).ReadVarUint(); err == nil && tag == tagPong {
			return
		}
	}
}

// readFrame reads one raw frame: its tag and the VarString after it.
func readFrame(t *testing.T, conn *gws.Conn) (uint64, string) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := conn.ReadMessage()
	_ = conn.SetReadDeadline(time.Time{})
	require.NoError(t, err)
	dec := encoding.NewDecoder(data)
	tag, err := dec.ReadVarUint()
	require.NoError(t, err)
	payload, err := dec.ReadVarString()
	require.NoError(t, err)
	return tag, payload
}

// awarenessStates decodes an awareness update into each client's state.
func awarenessStates(t *testing.T, payload []byte) map[uint64]string {
	t.Helper()
	dec := encoding.NewDecoder(payload)
	n, err := dec.ReadVarUint()
	require.NoError(t, err)
	states := map[uint64]string{}
	for i := uint64(0); i < n; i++ {
		client, err := dec.ReadVarUint()
		require.NoError(t, err)
		_, err = dec.ReadVarUint() // clock
		require.NoError(t, err)
		state, err := dec.ReadVarString()
		require.NoError(t, err)
		states[client] = state
	}
	return states
}

// ApplyStored brings a change the application stored itself into a resident
// room and its peers without the room storing it again, and leaves a room
// that isn't resident alone.
func TestLeafenApplyStored(t *testing.T) {
	store := &leafenStore{}
	srv := ygws.NewServerWithPersistence(store)
	srv.PersistCoalesceWindow = -1
	ts := leafenServe(t, srv)
	conn := dial(t, ts, "room")
	peerDoc := crdt.New()
	drainHandshake(t, conn, peerDoc)

	ctx := context.Background()
	require.NoError(t, srv.ApplyStored(ctx, "elsewhere", makeUpdate(t, "x")))
	assert.Nil(t, srv.GetDoc("elsewhere"), "a room that isn't resident is left alone")

	require.NoError(t, srv.ApplyStored(ctx, "room", makeUpdate(t, "stored")))
	update := nextRelayedUpdate(t, conn)
	require.NoError(t, crdt.ApplyUpdateV1(peerDoc, update, nil))
	assert.Equal(t, "stored", peerDoc.GetText("t").ToString(), "the peer gets the change")
	assert.Equal(t, "stored", roomText(srv, "room"))

	// The peer's own write is stored, and the stored change before it isn't
	// stored again: what the store holds reads as the peer's write alone.
	sendSync(t, conn, ygsync.EncodeUpdate(makeUpdate(t, "typed")))
	require.Eventually(t, func() bool { return store.text(t) == "typed" }, 2*time.Second, 10*time.Millisecond)
}

// TextRoots creates the matching roots as text, so the updates the room's
// persistence stores name their text changes.
func TestLeafenTextRoots(t *testing.T) {
	for _, named := range []bool{true, false} {
		store := &leafenStore{}
		srv := ygws.NewServerWithPersistence(store)
		srv.PersistCoalesceWindow = 10 * time.Millisecond
		if named {
			srv.TextRoots = func(name string) bool { return strings.HasPrefix(name, "block:") }
		}
		ts := leafenServe(t, srv)
		conn := dial(t, ts, "room")
		drainHandshake(t, conn, crdt.New())

		writer := crdt.New()
		writer.Transact(func(txn *crdt.Transaction) { txn.GetText("block:1").Insert(txn, 0, "hi", nil) })
		sendSync(t, conn, ygsync.EncodeUpdate(crdt.EncodeStateAsUpdateV1(writer, nil)))
		require.Eventually(t, func() bool { return store.count() >= 1 }, 2*time.Second, 10*time.Millisecond)
		if named {
			assert.Equal(t, []crdt.TextChange{{Name: "block:1"}}, store.textChanges())
		} else {
			assert.Empty(t, store.textChanges(), "without TextRoots a root no one read isn't text")
		}
	}
}

// WriteGate drops a writable peer's document writes while it answers false,
// and closes that peer with 4205 once it lets writes through again, so the
// client reconnects and sends them all.
func TestLeafenWriteGate(t *testing.T) {
	var open atomic.Bool
	srv := ygws.NewServer()
	srv.Authorize = func(*http.Request) (ygws.ConnectionConfig, bool) {
		return ygws.ConnectionConfig{WriteGate: open.Load}, true
	}
	ts := leafenServe(t, srv)
	conn := dial(t, ts, "room")
	drainHandshake(t, conn, crdt.New())

	sendSync(t, conn, ygsync.EncodeUpdate(makeUpdate(t, "dropped")))
	settle(t, conn)
	assert.Equal(t, "", roomText(srv, "room"), "a gated write isn't applied")

	open.Store(true)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, _, err := conn.ReadMessage()
		if err == nil {
			continue
		}
		var closed *gws.CloseError
		require.ErrorAs(t, err, &closed, "the peer is closed")
		assert.Equal(t, 4205, closed.Code)
		break
	}

	again := dial(t, ts, "room")
	drainHandshake(t, again, crdt.New())
	sendSync(t, again, ygsync.EncodeUpdate(makeUpdate(t, "applied")))
	require.Eventually(t, func() bool { return roomText(srv, "room") == "applied" }, 2*time.Second, 10*time.Millisecond)
}

// ReadOnlyPresence lets a read-only peer's awareness through, rewritten by
// AwarenessState, while its document writes stay dropped.
func TestLeafenReadOnlyPresenceAndAwarenessState(t *testing.T) {
	srv := ygws.NewServer()
	srv.Authorize = func(r *http.Request) (ygws.ConnectionConfig, bool) {
		if r.Header.Get("X-Reader") == "" {
			return ygws.ConnectionConfig{}, true
		}
		return ygws.ConnectionConfig{ReadOnly: true, ReadOnlyPresence: true,
			AwarenessState: func([]byte) []byte { return []byte(`{"reader":true}`) }}, true
	}
	ts := leafenServe(t, srv)
	writer := dial(t, ts, "room")
	drainHandshake(t, writer, crdt.New())
	reader := leafenDial(t, ts, "room", http.Header{"X-Reader": {"1"}})
	drainHandshake(t, reader, crdt.New())

	sendAwareness(t, reader, makeAwareness(42))
	outer, payload := readOne(t, writer, 2*time.Second)
	require.Equal(t, uint64(1), outer, "an awareness frame")
	assert.Equal(t, `{"reader":true}`, awarenessStates(t, payload)[42], "the reader shows, as AwarenessState has it")

	sendSync(t, reader, ygsync.EncodeUpdate(makeUpdate(t, "nope")))
	settle(t, reader)
	assert.Equal(t, "", roomText(srv, "room"), "the reader's write stays dropped")
}

// OutboundUpdate rewrites every document update the server sends that peer —
// its handshake's step-2 and each update after — and no other peer's.
func TestLeafenOutboundUpdate(t *testing.T) {
	mask := func(doc *crdt.Doc, update []byte) []byte {
		out, err := crdt.RewriteTextRunsV1(doc, update, func(run crdt.TextRun) (string, bool) {
			return strings.Repeat("*", len(run.Text)), true
		})
		if err != nil {
			return update
		}
		return out
	}
	srv := ygws.NewServer()
	srv.Authorize = func(r *http.Request) (ygws.ConnectionConfig, bool) {
		if r.Header.Get("X-Masked") == "" {
			return ygws.ConnectionConfig{}, true
		}
		return ygws.ConnectionConfig{OutboundUpdate: mask}, true
	}
	ts := leafenServe(t, srv)
	writer := dial(t, ts, "room")
	writerDoc := crdt.New()
	drainHandshake(t, writer, writerDoc)
	updates := collectWrites(writerDoc)
	text := writerDoc.GetText("t")
	writerDoc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 0, "secret", nil) })
	sendSync(t, writer, ygsync.EncodeUpdate((*updates)[0]))
	require.Eventually(t, func() bool { return roomText(srv, "room") == "secret" }, 2*time.Second, 10*time.Millisecond)

	masked := leafenDial(t, ts, "room", http.Header{"X-Masked": {"1"}})
	maskedDoc := crdt.New()
	drainHandshake(t, masked, maskedDoc)
	assert.Equal(t, "******", maskedDoc.GetText("t").ToString(), "the step-2 is rewritten")

	writerDoc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 6, " plan", nil) })
	sendSync(t, writer, ygsync.EncodeUpdate((*updates)[1]))
	require.NoError(t, crdt.ApplyUpdateV1(maskedDoc, nextRelayedUpdate(t, masked), nil))
	assert.Equal(t, strings.Repeat("*", len("secret plan")), maskedDoc.GetText("t").ToString(), "each update after is rewritten")

	plain := dial(t, ts, "room")
	plainDoc := crdt.New()
	drainHandshake(t, plain, plainDoc)
	assert.Equal(t, "secret plan", plainDoc.GetText("t").ToString(), "another peer gets the text as it is")
}

// collectWrites keeps every update doc commits, in order.
func collectWrites(doc *crdt.Doc) *[][]byte {
	updates := &[][]byte{}
	doc.OnUpdate(func(update []byte, _ any) {
		*updates = append(*updates, append([]byte(nil), update...))
	})
	return updates
}

// SendServerFrame sends a room's peers a frame of the application's own tag;
// a peer's frame of such a tag reaches no other peer.
func TestLeafenSendServerFrame(t *testing.T) {
	srv := ygws.NewServer()
	ts := leafenServe(t, srv)
	a := dial(t, ts, "room")
	drainHandshake(t, a, crdt.New())
	b := dial(t, ts, "room")
	drainHandshake(t, b, crdt.New())

	require.Error(t, srv.SendServerFrame("room", ygws.ServerFrameTagMin-1, "x"), "a tag below the application's")
	require.ErrorIs(t, srv.SendServerFrame("nowhere", ygws.ServerFrameTagMin, "x"), ygws.ErrRoomNotFound)
	require.NoError(t, srv.SendServerFrame("room", ygws.ServerFrameTagMin, "hello"))
	for _, conn := range []*gws.Conn{a, b} {
		tag, payload := readFrame(t, conn)
		assert.Equal(t, ygws.ServerFrameTagMin, tag)
		assert.Equal(t, "hello", payload)
	}

	forged := encoding.NewEncoder()
	forged.WriteVarUint(ygws.ServerFrameTagMin)
	forged.WriteVarString("forged")
	require.NoError(t, a.WriteMessage(gws.BinaryMessage, forged.Bytes()))
	settle(t, a)
	require.NoError(t, srv.BroadcastStateless("room", "after"))
	tag, payload := readFrame(t, b)
	assert.Equal(t, uint64(5), tag, "the next frame b gets is the server's, not a's")
	assert.Equal(t, "after", payload)
}

// BroadcastStateless sends every peer of a resident room a Stateless frame.
func TestLeafenBroadcastStateless(t *testing.T) {
	srv := ygws.NewServer()
	ts := leafenServe(t, srv)
	a := dial(t, ts, "room")
	drainHandshake(t, a, crdt.New())
	b := dial(t, ts, "room")
	drainHandshake(t, b, crdt.New())

	require.ErrorIs(t, srv.BroadcastStateless("nowhere", "x"), ygws.ErrRoomNotFound)
	require.NoError(t, srv.BroadcastStateless("room", "answer"))
	for _, conn := range []*gws.Conn{a, b} {
		tag, payload := readFrame(t, conn)
		assert.Equal(t, uint64(5), tag)
		assert.Equal(t, "answer", payload)
	}
}

// StatelessInfo.Identity is the sending connection's Identity, for plain and
// broadcast stateless messages alike.
func TestLeafenStatelessIdentity(t *testing.T) {
	infos := make(chan ygws.StatelessInfo, 2)
	srv := ygws.NewServer()
	srv.Authorize = func(r *http.Request) (ygws.ConnectionConfig, bool) {
		return ygws.ConnectionConfig{Identity: r.Header.Get("X-Who")}, true
	}
	srv.OnStateless = func(info ygws.StatelessInfo) { infos <- info }
	ts := leafenServe(t, srv)
	conn := leafenDial(t, ts, "room", http.Header{"X-Who": {"person-1"}})
	drainHandshake(t, conn, crdt.New())

	sendStateless(t, conn, "to the server")
	sendBroadcastStateless(t, conn, "to everyone")
	for _, broadcast := range []bool{false, true} {
		select {
		case info := <-infos:
			assert.Equal(t, "person-1", info.Identity)
			assert.Equal(t, broadcast, info.IsBroadcast)
		case <-time.After(2 * time.Second):
			t.Fatal("OnStateless didn't fire")
		}
	}
}

// FlushRoom stores what a room took and hadn't stored yet, and returns once
// it is stored; a room that isn't resident has nothing to store.
func TestLeafenFlushRoom(t *testing.T) {
	store := &leafenStore{}
	srv := ygws.NewServerWithPersistence(store)
	srv.PersistCoalesceWindow = time.Hour
	srv.PersistCoalesceMaxWait = time.Hour
	ts := leafenServe(t, srv)
	conn := dial(t, ts, "room")
	drainHandshake(t, conn, crdt.New())

	sendSync(t, conn, ygsync.EncodeUpdate(makeUpdate(t, "typed")))
	require.Eventually(t, func() bool { return roomText(srv, "room") == "typed" }, 2*time.Second, 10*time.Millisecond)
	assert.Equal(t, 0, store.count(), "the coalescing window holds the write")

	ctx := context.Background()
	require.True(t, srv.FlushRoom(ctx, "room"))
	assert.Equal(t, 1, store.count(), "stored by the time FlushRoom returns")
	assert.True(t, srv.FlushRoom(ctx, "nowhere"))
}

// Injecting the room's own awareness state, which the application set with
// SetLocalState, announces it to the room's peers.
func TestLeafenInjectedOwnAwarenessReachesPeers(t *testing.T) {
	srv := ygws.NewServer()
	ts := leafenServe(t, srv)
	conn := dial(t, ts, "room")
	drainHandshake(t, conn, crdt.New())

	own, ok := srv.GetAwareness("room")
	require.True(t, ok)
	own.SetLocalState(map[string]any{"name": "server"})
	frame := own.EncodeUpdate([]uint64{own.ClientID()})
	require.NoError(t, srv.Inject(context.Background(), cluster.Inbound{Room: "room", Kind: cluster.KindAwareness, Data: frame}))

	outer, payload := readOne(t, conn, 2*time.Second)
	require.Equal(t, uint64(1), outer, "an awareness frame")
	assert.Equal(t, `{"name":"server"}`, awarenessStates(t, payload)[own.ClientID()])

	// Another client's state injected the same way goes on as before.
	other := awareness.New(77)
	other.SetLocalState(map[string]any{"name": "elsewhere"})
	require.NoError(t, srv.Inject(context.Background(), cluster.Inbound{
		Room: "room", Kind: cluster.KindAwareness, Data: other.EncodeUpdate([]uint64{77}),
	}))
	outer, payload = readOne(t, conn, 2*time.Second)
	require.Equal(t, uint64(1), outer)
	assert.Equal(t, `{"name":"elsewhere"}`, awarenessStates(t, payload)[77])
}
