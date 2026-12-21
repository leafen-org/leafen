package websocket_test

// How what Leafen's fork adds (LEAFEN_UPSTREAM.md) keeps the rules of a room:
// who may close it, what its persistence must store, and what a peer whose
// presence is rewritten is sent back.

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ygws "github.com/reearth/ygo/provider/websocket"
	ygsync "github.com/reearth/ygo/sync"
)

// typedInOrder is the updates of a document whose words were typed one after
// another, each building on the one before.
func typedInOrder(words ...string) [][]byte {
	doc := crdt.New()
	updates := collectWrites(doc)
	for _, word := range words {
		doc.Transact(func(txn *crdt.Transaction) {
			text := txn.GetText("t")
			text.Insert(txn, text.Len(), word, nil)
		})
	}
	return *updates
}

// A peer's write that builds on a change the application stored can reach the
// room before that change: the room parks it, and as ApplyStored brings the
// change the write goes in with it. No store holds that write yet.
func TestLeafenApplyStored_StoresThePeerWriteItLetsIn(t *testing.T) {
	store := &leafenStore{}
	srv := ygws.NewServerWithPersistence(store)
	srv.PersistCoalesceWindow = -1
	ts := leafenServe(t, srv)
	conn := dial(t, ts, "room")
	drainHandshake(t, conn, crdt.New())

	updates := typedInOrder("stored ", "typed")
	sendSync(t, conn, ygsync.EncodeUpdate(updates[1]))
	settle(t, conn)
	require.Equal(t, "", roomText(srv, "room"), "the write waits for what it builds on")
	require.Equal(t, 0, store.count())

	require.NoError(t, srv.ApplyStored(context.Background(), "room", updates[0]))
	assert.Equal(t, "stored typed", roomText(srv, "room"))
	require.Eventually(t, func() bool { return store.count() > 0 }, 2*time.Second, 5*time.Millisecond,
		"the write ApplyStored let in is stored")
	assert.Equal(t, "stored typed", store.text(t))
}

// A room still loading may have read the store before the stored change was in
// it, so the change comes in once the room has loaded; ApplyStored doesn't
// wait for it.
func TestLeafenApplyStored_ReachesARoomStillLoading(t *testing.T) {
	loading, loaded := make(chan struct{}), make(chan struct{})
	srv := ygws.NewServer()
	srv.OnLoadDocument = func(context.Context, string, *crdt.Doc) error {
		close(loading)
		<-loaded
		return nil
	}
	ts := leafenServe(t, srv)
	joined := dialInBackground(t, ts, "room")
	waitOn(t, loading, "the room loads")
	require.NoError(t, srv.ApplyStored(context.Background(), "room", makeUpdate(t, "stored")))
	close(loaded)
	joinedPeer(t, joined)
	require.Eventually(t, func() bool { return roomText(srv, "room") == "stored" }, 2*time.Second, 5*time.Millisecond)
}

// While a stored change goes into a room the room is in use: it can't be
// closed under the change, and can right after.
func TestLeafenApplyStored_KeepsTheRoomWhileItGoesIn(t *testing.T) {
	srv := ygws.NewServer()
	ts := leafenServe(t, srv)
	conn := dial(t, ts, "room")
	drainHandshake(t, conn, crdt.New())

	var during error
	off := srv.GetDoc("room").OnUpdate(func([]byte, any) { during = srv.CloseRoom("room", true) })
	require.NoError(t, srv.ApplyStored(context.Background(), "room", makeUpdate(t, "stored")))
	off()
	require.ErrorIs(t, during, ygws.ErrRoomInUse)
	require.NoError(t, srv.CloseRoom("room", true))
	assert.Nil(t, srv.GetDoc("room"))
}

// failingStore fails its first write and holds its second until let go.
type failingStore struct {
	leafenStore
	once    sync.Once
	holding chan struct{}
	letGo   chan struct{}
}

func (s *failingStore) StoreUpdateBatchContext(ctx context.Context, room string, updates []ygws.PersistenceUpdate) error {
	failed := false
	s.once.Do(func() { failed = true })
	if failed {
		return errors.New("the store is away")
	}
	close(s.holding)
	<-s.letGo
	return s.leafenStore.StoreUpdateBatchContext(ctx, room, updates)
}

// FlushRoom counts what a closed room's worker is still storing: CloseRoom
// removed the room with a write its flush couldn't store.
func TestLeafenFlushRoom_WaitsForAClosedRoomsLastWrite(t *testing.T) {
	store := &failingStore{holding: make(chan struct{}), letGo: make(chan struct{})}
	srv := ygws.NewServerWithPersistence(store)
	srv.RoomIdleTimeout = time.Hour // the room stays as its peer leaves
	srv.PersistCoalesceWindow = time.Hour
	srv.PersistCoalesceMaxWait = time.Hour
	require.NoError(t, srv.Apply(context.Background(), "room", func(doc *crdt.Doc, transact func(func(*crdt.Transaction))) {
		transact(func(txn *crdt.Transaction) { txn.GetText("t").Insert(txn, 0, "typed", nil) })
	}))
	closedRoom := make(chan error, 1)
	go func() { closedRoom <- srv.CloseRoom("room", true) }()
	waitOn(t, store.holding, "the closed room's worker stores the write again")

	soon, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	assert.False(t, srv.FlushRoom(soon, "room"), "the write isn't stored yet")
	close(store.letGo)
	require.True(t, srv.FlushRoom(context.Background(), "room"))
	assert.Equal(t, "typed", store.text(t))
	require.NoError(t, waitOn(t, closedRoom, "the room closed"))
}

// awarenessFrames reads the awareness frames a peer is sent up to the answer
// to a ping it sends now.
func awarenessFrames(t *testing.T, conn *gws.Conn) []map[uint64]string {
	t.Helper()
	ping := encoding.NewEncoder()
	ping.WriteVarUint(tagPing)
	require.NoError(t, conn.WriteMessage(gws.BinaryMessage, ping.Bytes()))
	frames := []map[uint64]string{}
	for {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, data, err := conn.ReadMessage()
		require.NoError(t, err)
		dec := encoding.NewDecoder(data)
		tag, err := dec.ReadVarUint()
		require.NoError(t, err)
		switch tag {
		case tagPong:
			return frames
		case 1:
			payload, err := dec.ReadVarBytes()
			require.NoError(t, err)
			frames = append(frames, awarenessStates(t, payload))
		}
	}
}

// A peer is sent its own awareness back as it sent it, but for one whose
// states are rewritten, which is sent an empty answer. A state rewritten to
// nothing would reach its client as another peer removing it; a client answers
// that with its state at the next clock, without end.
func TestLeafenRewrittenPresenceIsAnsweredEmpty(t *testing.T) {
	for name, rewritten := range map[string][]byte{"to nothing": nil, "to a part": []byte(`{"reader":true}`)} {
		t.Run(name, func(t *testing.T) {
			srv := ygws.NewServer()
			srv.Authorize = func(r *http.Request) (ygws.ConnectionConfig, bool) {
				if r.Header.Get("X-Reader") == "" {
					return ygws.ConnectionConfig{}, true
				}
				return ygws.ConnectionConfig{ReadOnly: true, ReadOnlyPresence: true,
					AwarenessState: func([]byte) []byte { return rewritten }}, true
			}
			ts := leafenServe(t, srv)
			writer := dial(t, ts, "room")
			drainHandshake(t, writer, crdt.New())
			reader := leafenDial(t, ts, "room", http.Header{"X-Reader": {"1"}})
			drainHandshake(t, reader, crdt.New())

			sendAwareness(t, reader, makeAwareness(42))
			assert.Equal(t, []map[uint64]string{{}}, awarenessFrames(t, reader), "the reader's answer names no one")
			seen := awarenessFrames(t, writer)
			if rewritten == nil {
				assert.Empty(t, seen, "a state rewritten to nothing shows no one")
			} else {
				assert.Equal(t, []map[uint64]string{{42: string(rewritten)}}, seen)
			}

			// What a client sends on of what it heard is no news, and answered too.
			sendAwareness(t, reader, makeAwareness(42))
			assert.Equal(t, []map[uint64]string{{}}, awarenessFrames(t, reader))
			assert.Empty(t, awarenessFrames(t, writer))

			sendAwareness(t, writer, makeAwareness(7))
			echoed := awarenessFrames(t, writer)
			require.Len(t, echoed, 1, "a writer hears its own state back")
			assert.Contains(t, echoed[0], uint64(7))
		})
	}
}
