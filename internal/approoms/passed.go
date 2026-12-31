package approoms

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"time"

	"github.com/reearth/ygo/crdt"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"
	"golang.org/x/time/rate"

	"leafen.org/leafen/internal/roomclosing"
)

// Rooms only a pass opens: those whose name has a ":" ("board:42"), which the
// app's worker lets each person into, to write or only to read. They are on a
// ygo server of their own, as what holds in them is more than in the rooms
// anyone joins by a name, which stay as they were:
//
//   - who may only read changes nothing and says nothing; the others still see
//     who they are and where they point.
//   - who points at what is said by the server: each state a screen sends has
//     from put on it, as the server knows them, a screen speaks for itself
//     alone, and one's states are bounded in size and pace.
//   - its document may be kept (Keeper): read as the first person comes, told
//     of each change, and asked whether it takes more.

const (
	// PresenceBytes is the most one state of someone's presence holds, and
	// PresencePerSecond how many a second the others are told; past either a
	// state is left out, and theirs stays as it was.
	PresenceBytes     = 8 << 10
	PresencePerSecond = 25
	// StateTag is the frame the server tells how a kept document stands by (Say).
	StateTag = ygowebsocket.ServerFrameTagMin
	// LeftOutTag is the frame that tells one screen that something it sent the
	// room, which took no more, isn't in it.
	LeftOutTag = StateTag + 1
	// documentBytes is the most one message of a passed room's has, in however
	// many frames: a whole document, as a screen that has all of it sends it.
	documentBytes = 12 << 20
)

// Keeper keeps the documents of the rooms whose grants say they are kept.
type Keeper interface {
	// Opened reads a room's document into doc as its first person comes, and
	// hears what changes it from then on; an error lets no one in.
	Opened(name string, grant Grant, doc *crdt.Doc) error
	// Shut is told the last person left.
	Shut(name string)
	// Takes says whether the room takes what adds to its document now.
	Takes(name string) bool
	// Came is told that a screen that may write is there, and Edited that a
	// change was taken, before the next thing its screen sent is read.
	Came(name string)
	Edited(name string)
}

// Passed says a room's name, the app's own or the server's (Name), is one only a pass opens.
func Passed(name string) bool { return strings.Contains(name, ":") }

// serverOf is the ygo server a room is on.
func (hub *Hub) serverOf(name string) *ygowebsocket.Server {
	if Passed(name) {
		return hub.passed
	}
	return hub.server
}

// newPassedServer makes the server of the rooms only a pass opens.
func (hub *Hub) newPassedServer() *ygowebsocket.Server {
	server := ygowebsocket.NewServer()
	server.MaxRooms = 2000
	server.MaxPeersPerRoom = 200
	server.MaxMessageBytes = 256 << 10
	server.MaxPartsBytes = documentBytes
	server.MessageRateLimit = rate.Limit(100)
	server.MessageRateBurst = 300
	server.MessageByteRateLimit, server.MessageByteBurst = SocketBytesPerSecond, SocketByteBurst
	server.MaxPendingItems = 10_000
	server.MaxAwarenessClientsPerConn = 1
	server.MaxAwarenessClientsPerRoom = 1000
	server.MaxAwarenessBytesPerRoom = 4 << 20
	// A document is sent whole to a screen that opens it.
	server.PeerWriteQueueBytes = documentBytes
	server.KeyWriteQueueBytes = 2 * documentBytes
	server.AwarenessExpiry = 30 * time.Second
	server.AllowedOrigins = []string{"*"}
	server.OnStateless = hub.stateless
	server.OnLoadDocument = func(_ context.Context, name string, doc *crdt.Doc) error {
		hub.mu.Lock()
		grant := hub.ownerLocked(name)
		hub.mu.Unlock()
		if !grant.Kept || hub.Keeper == nil {
			return nil
		}
		return hub.Keeper.Opened(name, grant, doc)
	}
	server.OnUnloadDocument = func(_ context.Context, name string) {
		if hub.Keeper != nil {
			hub.Keeper.Shut(name)
		}
	}
	server.OnPeerUpdate = func(edit ygowebsocket.PeerUpdateInfo, apply func() error) error {
		if err := apply(); err != nil {
			return err
		}
		if hub.Keeper != nil {
			hub.Keeper.Edited(edit.Room)
		}
		return nil
	}
	return server
}

// lets is how a socket that was let in is held to what its ticket admits.
func (hub *Hub) lets(held *socket) ygowebsocket.ConnectionConfig {
	config := ygowebsocket.ConnectionConfig{Identity: held.grant.Sender, WriteQueueKey: held.grant.whose(), Ended: held.ended}
	if !Passed(held.name) {
		return config
	}
	config.ReadOnly, config.ReadOnlyPresence, config.ReadOnlySilent = held.grant.Reads, true, true
	config.OwnAwareness, config.AwarenessState = true, held.presence()
	config.WriteStopped = hub.Stopped
	if held.grant.Guest() {
		config.AwarenessView = hub.guestsView
	}
	if held.grant.Kept && !held.grant.Reads && hub.Keeper != nil {
		came := atomic.Bool{}
		config.WriteGateTag = LeftOutTag
		config.WriteGateDeletes, config.WriteGate = true, func() bool {
			if came.CompareAndSwap(false, true) {
				hub.Keeper.Came(held.name)
			}
			return hub.Keeper.Takes(held.name)
		}
	}
	return config
}

// presence puts who someone is on each state their screen sends of itself,
// whatever it wrote there; one too large, too soon after the last or that
// isn't an object is left out.
func (held *socket) presence() func([]byte) []byte {
	from, _ := json.Marshal(held.grant.Sender)
	pace := rate.NewLimiter(PresencePerSecond, 2*PresencePerSecond)
	return func(state []byte) []byte {
		said := map[string]json.RawMessage{}
		if len(state) > PresenceBytes || json.Unmarshal(state, &said) != nil || said == nil || !pace.Allow() {
			return []byte{}
		}
		said["from"] = from
		kept, err := json.Marshal(said)
		if err != nil {
			return []byte{}
		}
		return kept
	}
}

// Say tells everyone in a kept room how its document stands, in turn with what else the room says.
func (hub *Hub) Say(name, how string) {
	// A room no one is in is told nothing.
	_ = hub.serverOf(name).SendServerFrame(name, StateTag, how)
}

// Remove has someone leave a room: their connections to it end, their tickets
// and the place kept for them go, and they are no one who was there, to come
// back as (Returns).
func (hub *Hub) Remove(name string, who Sender) {
	whose := WaitingKey(who.Person, who.Guest)
	hub.Close(func(grant Grant) bool {
		return grant.whose() == whose && Name(grant.App, grant.Space, grant.Room) == name
	})
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if stands := hub.stands[name]; stands != nil {
		delete(stands.been, whose)
	}
}

// CloseRoom ends a room for everyone in it, and returns once what was open of
// it is let go of.
func (hub *Hub) CloseRoom(name string) error {
	hub.Close(func(grant Grant) bool { return Name(grant.App, grant.Space, grant.Room) == name })
	return roomclosing.Close(hub.serverOf(name), name)
}

// ClosePassed ends every room of an app's that only a pass opens, as CloseRoom does.
func (hub *Hub) ClosePassed(app string) {
	// The whole of what an app's names start with: another app's ID may start with this one's.
	prefix := Name(app, "", "")
	for _, name := range hub.passed.Rooms() {
		if strings.HasPrefix(name, prefix) {
			// One that stays open is said by its people being cut off: they come in anew.
			_ = hub.CloseRoom(name)
		}
	}
}
