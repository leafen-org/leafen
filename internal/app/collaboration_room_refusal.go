package app

import (
	"bufio"
	"context"
	"net"
	"net/http"

	"github.com/gorilla/websocket"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"
)

// A page's room that refuses someone as they open it is opened and closed at
// once, with a close the screen reads (refuseOpenedSocket), as the sockets
// that follow a sign-in are (socket_sign_in.go). Refused by a status before
// it opened, the browser told the screen only that the connection was lost,
// and the screen opened it again every 2.5 seconds for as long as the page
// stayed in view — a page an operation held for days among them — each try a
// line in the browser's console. Who may join is decided as before
// (Authorize); only how a refusal is told changed. Nothing of the room goes
// out on such a socket: it never reaches the room's server.
const (
	// The person may not open the room now: the page isn't theirs to read,
	// or an operation holds it. The screen doesn't open it again until
	// something says that may have changed (web/src/lib/roomRefusal.ts).
	collaborationRoomRefusedClose = 4403
	// The person holds as many live page connections as one may
	// (collaborationSocketsPerPerson): asked again a while later.
	collaborationRoomCrowdedClose = 4429
	// The room couldn't be opened for anyone — its document couldn't be read:
	// asked again after a pause that grows, as it may stay so.
	collaborationRoomUnavailableClose = 4503
)

// collaborationRoomRefusal is how a room's opening is refused: the close a
// socket is given, and the status any other request is answered with.
type collaborationRoomRefusal struct {
	code   int
	reason string
	status int
}

var (
	// A sign-in that ended, or none, said as every socket says it.
	collaborationRoomLoggedOut = &collaborationRoomRefusal{websocket.ClosePolicyViolation, socketLoggedOutReason, http.StatusUnauthorized}
	collaborationRoomRefused   = &collaborationRoomRefusal{collaborationRoomRefusedClose, "room refused", http.StatusUnauthorized}
	// What couldn't be read, or a room closing for its workspace: asked
	// again soon, as a connection lost is.
	collaborationRoomTryAgain = &collaborationRoomRefusal{websocket.CloseTryAgainLater, "try again", http.StatusUnauthorized}
	collaborationRoomCrowded  = &collaborationRoomRefusal{collaborationRoomCrowdedClose, "too many live page connections", http.StatusTooManyRequests}
	// What the room server itself refuses before it opens a socket it let in.
	collaborationRoomUnavailable = &collaborationRoomRefusal{collaborationRoomUnavailableClose, "room unavailable", http.StatusServiceUnavailable}
)

// Where a room's socket may come from is asked before it is refused
// (socketOriginAllowed).
var collaborationRoomRefusalUpgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }, Subprotocols: socketSubprotocols}

// refuse answers a room's opening refused: a socket's opened and closed so,
// any other request with the refusal's status.
func (refusal *collaborationRoomRefusal) refuse(response http.ResponseWriter, request *http.Request) {
	if !websocket.IsWebSocketUpgrade(request) {
		http.Error(response, http.StatusText(refusal.status), refusal.status)
		return
	}
	refuseOpenedSocket(response, request, &collaborationRoomRefusalUpgrader, refusal.code, refusal.reason)
}

// serveAdmitted hands a socket Leafen let in to the room's server, and tells
// a refusal of that server's own, which it answers by a status, as Leafen
// tells its own.
func (a *ygoRoomAuthorization) serveAdmitted(response http.ResponseWriter, request *http.Request) {
	if !websocket.IsWebSocketUpgrade(request) {
		a.server.ServeHTTP(response, request)
		return
	}
	answer := &roomServerAnswer{ResponseWriter: response}
	a.server.ServeHTTP(answer, request)
	if answer.refused {
		collaborationRoomUnavailable.refuse(response, request)
	}
}

// roomServerAnswer is the response a room's server answers a socket on: the
// connection goes to it, and a status in place of one is kept from the socket
// and noted.
type roomServerAnswer struct {
	http.ResponseWriter
	refused bool
}

func (answer *roomServerAnswer) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(answer.ResponseWriter).Hijack()
}

func (answer *roomServerAnswer) WriteHeader(int) { answer.refused = true }

func (answer *roomServerAnswer) Write(body []byte) (int, error) {
	answer.refused = true
	return len(body), nil
}

type ygoRoomAdmittedKey struct{}

// admittedRoom is the request a room's server serves, carrying what the
// room's own ServeHTTP admitted it with, which Authorize answers then.
func admittedRoom(request *http.Request, config ygowebsocket.ConnectionConfig) *http.Request {
	return request.WithContext(context.WithValue(request.Context(), ygoRoomAdmittedKey{}, config))
}

// Authorize is the room server's own question, answered by what ServeHTTP
// admitted the request with; a request that didn't come through it is
// decided here.
func (a *ygoRoomAuthorization) Authorize(request *http.Request) (ygowebsocket.ConnectionConfig, bool) {
	if config, admitted := request.Context().Value(ygoRoomAdmittedKey{}).(ygowebsocket.ConnectionConfig); admitted {
		return config, true
	}
	config, refusal := a.admit(request)
	return config, refusal == nil
}
