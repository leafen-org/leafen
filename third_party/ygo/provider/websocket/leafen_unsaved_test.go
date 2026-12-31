package websocket_test

// Tests of what the server does with what a room's persistence refuses
// (unsaved.go): it is kept, told and stored once it can be.

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ygws "github.com/reearth/ygo/provider/websocket"
)

// fullStore is a leafenStore that refuses while it is full.
type fullStore struct {
	leafenStore
	full    atomic.Bool
	refused atomic.Int64
}

func (s *fullStore) StoreUpdateBatchContext(ctx context.Context, room string, updates []ygws.PersistenceUpdate) error {
	if s.full.Load() {
		s.refused.Add(1)
		return errors.New("full")
	}
	return s.leafenStore.StoreUpdateBatchContext(ctx, room, updates)
}

const unsavedTag = ygws.ServerFrameTagMin + 3

func fullServer(store *fullStore, idle time.Duration) *ygws.Server {
	srv := ygws.NewServerWithPersistence(store)
	srv.PersistCoalesceWindow = 10 * time.Millisecond
	srv.PersistCoalesceMaxUpdates = 8
	srv.RoomIdleTimeout = idle
	srv.UnsavedTag = unsavedTag
	return srv
}

// types writes n letters into the text "t", an update each.
func types(t *testing.T, conn *gws.Conn, n int) {
	t.Helper()
	doc := crdt.New()
	doc.OnUpdate(func(update []byte, _ any) { sendUpdate(t, conn, update) })
	text := doc.GetText("t")
	for range n {
		doc.Transact(func(txn *crdt.Transaction) { text.Insert(txn, 0, "x", nil) })
	}
}

// heardUnsaved is the next word a peer hears of how its edits are stored.
func heardUnsaved(t *testing.T, conn *gws.Conn) string {
	t.Helper()
	for {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, data, err := conn.ReadMessage()
		require.NoError(t, err)
		dec := encoding.NewDecoder(data)
		if tag, err := dec.ReadVarUint(); err == nil && tag == unsavedTag {
			said, err := dec.ReadVarString()
			require.NoError(t, err)
			return said
		}
	}
}

func TestWhatWasRefusedIsStoredWithNobodyLeft(t *testing.T) {
	for name, idle := range map[string]time.Duration{"a room that stays a while": 50 * time.Millisecond, "a room that goes at once": 0} {
		t.Run(name, func(t *testing.T) {
			store := &fullStore{}
			store.full.Store(true)
			srv := fullServer(store, idle)
			ts := leafenServe(t, srv)
			conn := leafenDial(t, ts, "r", nil)
			types(t, conn, 5)
			settle(t, conn)
			require.Eventually(t, func() bool { return store.refused.Load() > 0 }, 5*time.Second, time.Millisecond)
			require.NoError(t, conn.Close())

			tried := store.refused.Load()
			require.Eventually(t, func() bool { return store.refused.Load() > tried+1 }, 5*time.Second, time.Millisecond, "it is tried again with nobody in the room")
			assert.Equal(t, "xxxxx", roomText(srv, "r"), "the room stays while what it took isn't stored")

			store.full.Store(false)
			require.Eventually(t, func() bool { return store.count() > 0 }, 5*time.Second, time.Millisecond, "stored once it can be")
			assert.Equal(t, "xxxxx", store.text(t))
			require.Eventually(t, func() bool { return srv.GetDoc("r") == nil }, 5*time.Second, time.Millisecond, "and the room goes")
		})
	}
}

func TestARoomWhoseStoreIsRefusedGoesOnTakingEdits(t *testing.T) {
	const letters = 700 // more than the batch and the queue before it hold
	store := &fullStore{}
	store.full.Store(true)
	srv := fullServer(store, time.Minute)
	ts := leafenServe(t, srv)
	conn := leafenDial(t, ts, "r", nil)
	types(t, conn, letters)
	require.Eventually(t, func() bool { return len(roomText(srv, "r")) == letters }, 5*time.Second, time.Millisecond, "the room takes them all")
	settle(t, conn)

	store.full.Store(false)
	require.True(t, srv.FlushRoom(context.Background(), "r"))
	assert.Equal(t, strings.Repeat("x", letters), store.text(t))
	assert.Less(t, store.count(), letters/2, "what one writer had waiting is made one, but for the last to come")
}

func TestARoomSaysWhatIsNotStored(t *testing.T) {
	store := &fullStore{}
	srv := fullServer(store, time.Minute)
	ts := leafenServe(t, srv)
	first := leafenDial(t, ts, "r", nil)
	types(t, first, 1)
	require.Eventually(t, func() bool { return store.count() == 1 }, 5*time.Second, time.Millisecond)

	store.full.Store(true)
	types(t, first, 1)
	assert.Equal(t, "unsaved", heardUnsaved(t, first), "whoever is there hears it")
	second := leafenDial(t, ts, "r", nil)
	assert.Equal(t, "unsaved", heardUnsaved(t, second), "and whoever comes")

	store.full.Store(false)
	assert.Equal(t, "saved", heardUnsaved(t, first))
	assert.Equal(t, "saved", heardUnsaved(t, second))
}
