package app

import (
	"strings"
	"time"

	ygowebsocket "github.com/reearth/ygo/provider/websocket"
	"golang.org/x/time/rate"
)

const (
	collaborationMaxAwarenessBytesPerRoom   int64 = 100 << 20
	collaborationMaxAwarenessClientsPerRoom       = 10_000
	collaborationAwarenessExpiry                  = 30 * time.Second
	collaborationPersistBatchUpdates              = 64
	collaborationPersistBatchBytes                = 8 << 20

	// What one connection may send (2026-10-18; Ygo leaves each unlimited
	// or at 64 MiB). The largest message a person's editor sends is a sync
	// carrying an offline device's whole page or a very large paste, a few
	// MiB; the editor sends one update a transaction and presence at most a
	// frame, well under 100 a second; a reconnect's catch-up fits the
	// bursts. Over a limit the connection is closed and the editor
	// reconnects and syncs again, so no change is lost.
	collaborationMaxMessageBytes   int64 = 32 << 20
	collaborationMessagesPerSecond       = 100
	collaborationMessageBurst            = 500
	collaborationBytesPerSecond          = 8 << 20
	collaborationByteBurst               = 64 << 20

	// What waits in memory for one connection that reads slower than the room
	// sends. A frame that crosses it still goes, so a page of any size opens;
	// past it the connection is closed, and the editor reconnects and is sent
	// the page once, less than what waited. Without a bound a connection that
	// asks for the page again and again and reads nothing held a copy of it
	// for each of the 512 frames its queue takes.
	collaborationWaitingBytes int64 = 32 << 20
	// What waits for all of one person's connections together, the frame each
	// is being written included: a person holds up to a hundred, and each that
	// asks for a large page and reads nothing pinned its own copy, more than
	// the memory of a small server. Their own frame being written doesn't
	// count against a connection, so a page larger than this still opens;
	// past it the connection a frame comes for is closed and reconnects.
	collaborationWaitingBytesPerPerson int64 = 2 * collaborationWaitingBytes
)

// newCollaborationServer is the sole native Ygo construction boundary.
// What one connection may send, and what waits for one connection and for
// one person's, is bounded here; how many connections one person holds is
// bounded where sockets open (ygo_authorization.go), and
// the cgroup working-set controller guards the rest. Provider-documented
// awareness safety bounds remain owned and enforced by Ygo rather than a
// parallel Leafen counter or expiry loop.
func newCollaborationServer(persistence ygowebsocket.PersistenceAdapter) *ygowebsocket.Server {
	server := ygowebsocket.NewServerWithPersistence(persistence)
	server.MaxAwarenessBytesPerRoom = collaborationMaxAwarenessBytesPerRoom
	server.MaxAwarenessClientsPerRoom = collaborationMaxAwarenessClientsPerRoom
	server.AwarenessExpiry = collaborationAwarenessExpiry
	server.PersistCoalesceMaxUpdates = collaborationPersistBatchUpdates
	server.PersistCoalesceMaxBytes = collaborationPersistBatchBytes
	server.MaxMessageBytes = collaborationMaxMessageBytes
	server.MessageRateLimit = rate.Limit(collaborationMessagesPerSecond)
	server.MessageRateBurst = collaborationMessageBurst
	server.MessageByteRateLimit = rate.Limit(collaborationBytesPerSecond)
	server.MessageByteBurst = collaborationByteBurst
	server.PeerWriteQueueBytes = collaborationWaitingBytes
	server.KeyWriteQueueBytes = collaborationWaitingBytesPerPerson
	// Block text is text from the start, so what people type reaches page
	// history as text changes.
	server.TextRoots = func(name string) bool { return strings.HasPrefix(name, ygoBlockTextRootPrefix) }
	// Where a page's socket may come from is asked as it comes in
	// (ygoRoomAuthorization.ServeHTTP): the server's own page, or the
	// packaged client's.
	server.AllowedOrigins = []string{"*"}
	// The screens' sign-in comes in a subprotocol, out of the address (socket_sign_in.go).
	server.Subprotocols = socketSubprotocols
	if nativePersistence, ok := persistence.(*pocketBaseYgoPersistence); ok {
		nativePersistence.settlement.bindCollaborationServer(server)
	}
	return server
}
